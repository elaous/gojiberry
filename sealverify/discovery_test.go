package sealverify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const aliasURL = "https://alias.test/clip.mp4"

func headerSet(p Pointers) map[string]string {
	return map[string]string{
		"x-amz-meta-evidence-manifest": p.Manifest, "x-amz-meta-evidence-signature": p.Signature,
		"x-amz-meta-evidence-timestamp": p.Timestamp, "x-amz-meta-evidence-pubkey": p.Pubkey,
		"x-amz-meta-evidence-chunks": p.Chunks, "x-amz-meta-evidence-version": p.Version,
	}
}

func sidecarJSON(p Pointers) []byte {
	raw, _ := json.Marshal(map[string]string{
		"evidence-manifest": p.Manifest, "evidence-signature": p.Signature, "evidence-timestamp": p.Timestamp,
		"evidence-pubkey": p.Pubkey, "evidence-chunks": p.Chunks, "evidence-version": p.Version,
	})
	return raw
}

func TestDiscoverByMetadataHeaders(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	elsewhere := "https://cdn.test/bundle/"
	s.putBundle(f, elsewhere)
	video := "https://videos.test/clip.mp4"
	s.put(video, f.data)
	s.headers[video] = headerSet(f.pointers(elsewhere))
	d, err := Discover(context.Background(), s, video, Pointers{})
	if err != nil || d.Method != MethodHeaders || d.Pointers.Manifest != elsewhere+"manifest.json" {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestDiscoverBySiblingManifest(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	s.putBundle(f, f.dir())
	video := f.dir() + "clip.mp4"
	s.put(video, f.data)
	d, err := Discover(context.Background(), s, video, Pointers{})
	if err != nil || d.Method != MethodSibling || d.Pointers.Chunks != f.dir()+"chunks.bin" {
		t.Fatalf("%v %+v", err, d)
	}
	if len(d.Attempts) < 2 || d.Attempts[0].Method != MethodHeaders {
		t.Fatalf("attempts %+v", d.Attempts)
	}
}

func TestDiscoverBySidecarWithAbsoluteAndRelativeValues(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	s.putBundle(f, f.dir())
	s.put(aliasURL, f.data)
	s.put(aliasURL+".evidence.json", sidecarJSON(f.pointers(f.dir())))
	d, err := Discover(context.Background(), s, aliasURL, Pointers{})
	if err != nil || d.Method != MethodSidecar || d.Pointers.Manifest != f.dir()+"manifest.json" {
		t.Fatalf("%v %+v", err, d)
	}
	rel := Pointers{Manifest: "manifest.json", Signature: "manifest.sig", Timestamp: "manifest.tsr", Pubkey: "signer.pub.pem", Chunks: "chunks.bin", Version: "1"}
	s.put(aliasURL+".evidence.json", sidecarJSON(rel))
	d, err = Discover(context.Background(), s, aliasURL, Pointers{})
	if err != nil || d.Pointers.Manifest != "https://alias.test/manifest.json" {
		t.Fatalf("relative values resolve against the sidecar URL: %v %+v", err, d)
	}
}

func TestDiscoverManualOnlyAfterOthersFail(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	s.putBundle(f, "https://cdn.test/bundle/")
	s.put(aliasURL, f.data)
	manual := f.pointers("https://cdn.test/bundle/")
	d, err := Discover(context.Background(), s, aliasURL, manual)
	if err != nil || d.Method != MethodManual || d.Pointers != manual {
		t.Fatalf("%v %+v", err, d)
	}
	if len(d.Attempts) != 4 {
		t.Fatalf("attempts %+v", d.Attempts)
	}
}

func TestDiscoverOrderPrefersHeaders(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	other := newFixture(t, testData(300, 2), 100)
	s := newStore()
	s.putBundle(f, f.dir())
	s.putBundle(other, "https://cdn.test/other/")
	video := f.dir() + "clip.mp4"
	s.put(video, f.data)
	s.headers[video] = headerSet(other.pointers("https://cdn.test/other/"))
	d, err := Discover(context.Background(), s, video, Pointers{})
	if err != nil || d.Method != MethodHeaders {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestDiscoverResolvesRelativeHeaderValuesAgainstVideoURL(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	video := f.dir() + "clip.mp4"
	s.put(video, f.data)
	s.headers[video] = headerSet(Pointers{Manifest: "manifest.json", Signature: "manifest.sig", Timestamp: "manifest.tsr", Pubkey: "signer.pub.pem", Chunks: "chunks.bin", Version: "1"})
	d, err := Discover(context.Background(), s, video, Pointers{})
	if err != nil || d.Method != MethodHeaders || d.Pointers.Manifest != f.dir()+"manifest.json" {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestDiscoverRejectsUnsafePointers(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	for name, bad := range map[string]string{
		"javascript": "javascript:alert(1)", "data": "data:text/plain,x", "file": "file:///etc/passwd", "credentials": "https://u:p@evil.test/m.json",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore()
			video := "https://videos.test/clip.mp4"
			s.put(video, f.data)
			p := f.pointers("https://cdn.test/b/")
			p.Manifest = bad
			s.headers[video] = headerSet(p)
			if d, err := Discover(context.Background(), s, video, Pointers{}); err == nil {
				t.Fatalf("accepted: %+v", d)
			}
		})
	}
}

func TestDiscoverRejectsMalformedSidecar(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	good := f.pointers(f.dir())
	extra := strings.Replace(string(sidecarJSON(good)), `{`, `{"evidence-extra":"x",`, 1)
	for name, raw := range map[string]string{
		"not json": "<html>", "extra key": extra, "missing key": `{"evidence-manifest":"https://x.test/m"}`,
		"non-string": `{"evidence-manifest":1,"evidence-signature":"a","evidence-timestamp":"a","evidence-pubkey":"a","evidence-chunks":"a","evidence-version":"1"}`,
		"array":      "[]",
	} {
		t.Run(name, func(t *testing.T) {
			s := newStore()
			s.put(aliasURL, f.data)
			s.put(aliasURL+".evidence.json", []byte(raw))
			if _, err := Discover(context.Background(), s, aliasURL, Pointers{}); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestDiscoverFailsWithEveryAttemptListed(t *testing.T) {
	s := newStore()
	s.put(aliasURL, []byte("x"))
	d, err := Discover(context.Background(), s, aliasURL, Pointers{})
	if err == nil || d == nil || len(d.Attempts) != 3 {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestDiscoverBundleFolderURL(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	s.putBundle(f, f.dir())
	d, err := Discover(context.Background(), s, f.dir(), Pointers{})
	if err != nil || d.Method != MethodFolder || d.Pointers.Manifest != f.dir()+"manifest.json" {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestDiscoverRejectsBadVideoURL(t *testing.T) {
	for _, u := range []string{"", "ftp://x.test/a", "javascript:alert(1)", "not a url", "https://u:p@x.test/a"} {
		if _, err := Discover(context.Background(), newStore(), u, Pointers{}); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestDiscoverSiblingMustParseElseFallsThroughToSidecar(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	s.put("https://alias.test/manifest.json", []byte("<html>soft 404</html>"))
	s.put(aliasURL, f.data)
	s.put(aliasURL+".evidence.json", sidecarJSON(f.pointers(f.dir())))
	d, err := Discover(context.Background(), s, aliasURL, Pointers{})
	if err != nil || d.Method != MethodSidecar {
		t.Fatalf("%v %+v", err, d)
	}
	if d.Attempts[1].Method != MethodSibling || d.Attempts[1].Outcome != "invalid" {
		t.Fatalf("attempts %+v", d.Attempts)
	}
}

func TestDiscoverKeepsEncodedPaths(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	video := "https://alias.test/a%2Fb/clip%20one.mp4?sig=1"
	s.put("https://alias.test/a%2Fb/clip%20one.mp4.evidence.json", sidecarJSON(f.pointers(f.dir())))
	s.put(video, f.data)
	d, err := Discover(context.Background(), s, video, Pointers{})
	if err != nil || d.Method != MethodSidecar {
		t.Fatalf("%v %+v", err, d)
	}
	if got := s.requests[1].url; got != "https://alias.test/a%2Fb/manifest.json" {
		t.Fatalf("sibling probe went to %s", got)
	}
}

func TestDiscoverRejectsHTTPPointersForHTTPSVideo(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	s := newStore()
	video := "https://videos.test/clip.mp4"
	s.put(video, f.data)
	s.headers[video] = headerSet(f.pointers("http://cdn.test/b/"))
	if d, err := Discover(context.Background(), s, video, Pointers{}); err == nil {
		t.Fatalf("downgrade accepted: %+v", d)
	}
}
