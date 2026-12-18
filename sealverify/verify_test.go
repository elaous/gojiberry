package sealverify

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"runtime"
	"strings"
	"testing"
	"time"
)

func setupSibling(t *testing.T) (*fakeStore, *fixture, string) {
	t.Helper()
	f := newFixture(t, testData(1000, 3), 256)
	s := newStore()
	s.putBundle(f, f.dir())
	video := f.dir() + "clip.mp4"
	s.put(video, f.data)
	return s, f, video
}

func run(t *testing.T, s *fakeStore, video string, opts Options) *Report {
	t.Helper()
	if opts.Checker == nil {
		opts.Checker = StdlibChecker{}
	}
	return Verify(context.Background(), s, video, opts)
}

func byID(t *testing.T, r *Report, id string) Check {
	t.Helper()
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no %q check in %+v", id, r.Checks)
	return Check{}
}

func value(c Check, name string) string {
	for _, v := range c.Values {
		if v.Name == name {
			return v.Value
		}
	}
	return ""
}

func TestVerifyPassesThroughEveryDiscoveryMethod(t *testing.T) {
	f := newFixture(t, testData(1000, 3), 256)
	cases := map[string]func(s *fakeStore) (string, Options){
		MethodHeaders: func(s *fakeStore) (string, Options) {
			video := "https://videos.test/clip.mp4"
			s.putBundle(f, "https://cdn.test/b/")
			s.put(video, f.data)
			s.headers[video] = headerSet(f.pointers("https://cdn.test/b/"))
			return video, Options{}
		},
		MethodSibling: func(s *fakeStore) (string, Options) {
			s.putBundle(f, f.dir())
			s.put(f.dir()+"clip.mp4", f.data)
			return f.dir() + "clip.mp4", Options{}
		},
		MethodSidecar: func(s *fakeStore) (string, Options) {
			s.putBundle(f, f.dir())
			s.put(aliasURL, f.data)
			s.put(aliasURL+".evidence.json", sidecarJSON(f.pointers(f.dir())))
			return aliasURL, Options{}
		},
		MethodManual: func(s *fakeStore) (string, Options) {
			s.putBundle(f, "https://cdn.test/b/")
			s.put(aliasURL, f.data)
			return aliasURL, Options{Manual: f.pointers("https://cdn.test/b/")}
		},
		MethodFolder: func(s *fakeStore) (string, Options) {
			s.putBundle(f, f.dir())
			s.put(f.dir()+"clip.mp4", f.data)
			return f.dir(), Options{}
		},
	}
	for method, setup := range cases {
		t.Run(method, func(t *testing.T) {
			s := newStore()
			video, opts := setup(s)
			r := run(t, s, video, opts)
			if !r.OK || r.Discovery.Method != method {
				t.Fatalf("ok=%v method=%v checks=%+v", r.OK, r.Discovery, r.Checks)
			}
			for _, id := range []string{"discovery", "manifest", "signature", "signer", "chunks", "timestamp", "video"} {
				if c := byID(t, r, id); c.Status != StatusPass {
					t.Errorf("%s = %s %s", id, c.Status, c.Code)
				}
			}
		})
	}
}

func TestVerifyShowsRawValues(t *testing.T) {
	s, f, video := setupSibling(t)
	r := run(t, s, video, Options{})
	sig := byID(t, r, "signature")
	if value(sig, "signature") != hex.EncodeToString(f.sig) || value(sig, "implementation") != "stdlib" {
		t.Fatalf("signature values: %+v", sig.Values)
	}
	if value(byID(t, r, "signer"), "fingerprint") != Fingerprint(f.pub) {
		t.Fatal("fingerprint not shown")
	}
	ch := byID(t, r, "chunks")
	if value(ch, "merkle_root.computed") != f.m.MerkleRoot || value(ch, "chunks_sha256.computed") != f.m.ChunksSHA256 {
		t.Fatalf("chunk values: %+v", ch.Values)
	}
	ts := byID(t, r, "timestamp")
	if value(ts, "gen_time") != "2026-12-05T10:00:01Z" || value(ts, "created_at") != "2026-12-05T10:00:00Z" || value(ts, "skew_seconds") != "1" {
		t.Fatalf("timestamp values: %+v", ts.Values)
	}
	vid := byID(t, r, "video")
	if value(vid, "sha256.computed") != f.sha || value(vid, "chunks.verified") != "4/4" {
		t.Fatalf("video values: %+v", vid.Values)
	}
	files := byID(t, r, "discovery")
	if value(files, "manifest") != f.dir()+"manifest.json" || value(files, "method") != MethodSibling {
		t.Fatalf("discovery values: %+v", files.Values)
	}
}

func TestVerifyOnlyReadsAndRangesBoundedByChunkSize(t *testing.T) {
	s, f, video := setupSibling(t)
	r := run(t, s, video, Options{})
	if !r.OK {
		t.Fatalf("%+v", r.Checks)
	}
	ranges := 0
	for _, q := range s.requests {
		switch q.method {
		case "HEAD", "GET":
		case "RANGE":
			ranges++
		default:
			t.Fatalf("unexpected %s", q.method)
		}
	}
	if ranges != int(f.m.ChunkCount) || s.maxRange > f.chunkSize {
		t.Fatalf("ranges=%d (want %d) largest buffer=%d (chunk %d)", ranges, f.m.ChunkCount, s.maxRange, f.chunkSize)
	}
}

func TestVerifyReportsProgress(t *testing.T) {
	s, f, video := setupSibling(t)
	var last, calls int64
	r := run(t, s, video, Options{Progress: func(done, total int64) {
		if done < last || total != int64(len(f.data)) {
			t.Errorf("progress went %d -> %d of %d", last, done, total)
		}
		last = done
		calls++
	}})
	if !r.OK || last != int64(len(f.data)) || calls != f.m.ChunkCount {
		t.Fatalf("last=%d calls=%d", last, calls)
	}
}

func TestTamperMatrix(t *testing.T) {
	type tamper struct {
		name   string
		apply  func(s *fakeStore, f *fixture, video string)
		failID string
	}
	flip := func(s *fakeStore, url string, at int) {
		b := append([]byte(nil), s.objects[url]...)
		b[at] ^= 1
		s.objects[url] = b
	}
	other := newFixture(t, testData(1000, 9), 256)
	cases := []tamper{
		{"video byte flipped", func(s *fakeStore, f *fixture, v string) { flip(s, v, 500) }, "video"},
		{"video first byte flipped", func(s *fakeStore, f *fixture, v string) { flip(s, v, 0) }, "video"},
		{"video last byte flipped", func(s *fakeStore, f *fixture, v string) { flip(s, v, 999) }, "video"},
		{"video truncated", func(s *fakeStore, f *fixture, v string) { s.objects[v] = s.objects[v][:900] }, "video"},
		{"video extended", func(s *fakeStore, f *fixture, v string) { s.objects[v] = append(s.objects[v], 1, 2, 3) }, "video"},
		{"video size lies in Content-Range", func(s *fakeStore, f *fixture, v string) { s.total[v] = 5000 }, "video"},
		{"server ignores Range", func(s *fakeStore, f *fixture, v string) { s.ignoreRange = true }, "video"},
		{"video missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, v) }, "video"},
		{"manifest field changed", func(s *fakeStore, f *fixture, v string) {
			s.objects[f.dir()+"manifest.json"] = []byte(strings.Replace(string(f.manifest), `"42"`, `"43"`, 1))
		}, "signature"},
		{"manifest byte flipped", func(s *fakeStore, f *fixture, v string) { flip(s, f.dir()+"manifest.json", len(f.manifest)/2) }, ""},
		{"manifest garbage", func(s *fakeStore, f *fixture, v string) { s.objects[f.dir()+"manifest.json"] = []byte("<html>") }, "discovery"},
		{"manifest missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, f.dir()+"manifest.json") }, "discovery"},
		{"signature flipped", func(s *fakeStore, f *fixture, v string) { flip(s, f.dir()+"manifest.sig", 10) }, "signature"},
		{"signature truncated", func(s *fakeStore, f *fixture, v string) { s.objects[f.dir()+"manifest.sig"] = f.sig[:30] }, "signature"},
		{"signature missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, f.dir()+"manifest.sig") }, "signature"},
		{"chunks flipped", func(s *fakeStore, f *fixture, v string) { flip(s, f.dir()+"chunks.bin", 40) }, "chunks"},
		{"chunks truncated", func(s *fakeStore, f *fixture, v string) { s.objects[f.dir()+"chunks.bin"] = f.chunks[:64] }, "chunks"},
		{"chunks extended", func(s *fakeStore, f *fixture, v string) {
			s.objects[f.dir()+"chunks.bin"] = append(append([]byte{}, f.chunks...), 0)
		}, "chunks"},
		{"chunks missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, f.dir()+"chunks.bin") }, "chunks"},
		{"timestamp for another signature", func(s *fakeStore, f *fixture, v string) {
			s.objects[f.dir()+"manifest.tsr"] = buildTSR([]byte("other"), f.createdAt, 0)
		}, "timestamp"},
		{"timestamp imprint flipped", func(s *fakeStore, f *fixture, v string) {
			b := append([]byte(nil), f.tsr...)
			digest := sha256.Sum256(f.sig)
			i := strings.Index(string(b), string(digest[:]))
			b[i+3] ^= 1
			s.objects[f.dir()+"manifest.tsr"] = b
		}, "timestamp"},
		{"timestamp truncated", func(s *fakeStore, f *fixture, v string) { s.objects[f.dir()+"manifest.tsr"] = f.tsr[:len(f.tsr)/2] }, "timestamp"},
		{"timestamp rejected status", func(s *fakeStore, f *fixture, v string) {
			s.objects[f.dir()+"manifest.tsr"] = buildTSR(f.sig, f.createdAt, 2)
		}, "timestamp"},
		{"timestamp missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, f.dir()+"manifest.tsr") }, "timestamp"},
		{"public key replaced", func(s *fakeStore, f *fixture, v string) {
			pub, _, _ := ed25519.GenerateKey(rand.Reader)
			der, _ := x509.MarshalPKIXPublicKey(pub)
			s.objects[f.dir()+"signer.pub.pem"] = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
		}, "signature"},
		{"public key garbage", func(s *fakeStore, f *fixture, v string) { s.objects[f.dir()+"signer.pub.pem"] = []byte("nope") }, "signature"},
		{"public key missing", func(s *fakeStore, f *fixture, v string) { delete(s.objects, f.dir()+"signer.pub.pem") }, "signature"},
		{"manifest of another video", func(s *fakeStore, f *fixture, v string) {
			for name, b := range other.files() {
				s.objects[f.dir()+name] = b
			}
		}, "video"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, f, video := setupSibling(t)
			tc.apply(s, f, video)
			r := run(t, s, video, Options{})
			if r.OK {
				t.Fatalf("tampered bundle verified: %+v", r.Checks)
			}
			if tc.failID != "" {
				if c := byID(t, r, tc.failID); c.Status != StatusFail {
					t.Fatalf("%s = %s, want fail; checks %+v", tc.failID, c.Status, r.Checks)
				}
			}
			if r.Layer("sealed").Status == StatusPass {
				t.Fatal("sealed layer is green")
			}
		})
	}
}

func TestManifestOrSignatureFailureSkipsLaterChecks(t *testing.T) {
	s, f, video := setupSibling(t)
	s.objects[f.dir()+"manifest.json"] = []byte(strings.Replace(string(f.manifest), `"42"`, `"43"`, 1))
	r := run(t, s, video, Options{})
	for _, id := range []string{"chunks", "timestamp", "video"} {
		if c := byID(t, r, id); c.Status != StatusSkipped {
			t.Errorf("%s = %s, want skipped", id, c.Status)
		}
	}
	for _, q := range s.requests {
		if q.method == "RANGE" || strings.HasSuffix(q.url, "chunks.bin") {
			t.Fatalf("fetched %s %s from an unsigned manifest", q.method, q.url)
		}
	}
}

func TestWrongManifestPointerFailsEvenWhenItsSignatureIsValid(t *testing.T) {
	f := newFixture(t, testData(1000, 3), 256)
	other := newFixture(t, testData(700, 8), 256)
	s := newStore()
	s.putBundle(other, "https://cdn.test/other/")
	video := "https://videos.test/clip.mp4"
	s.put(video, f.data)
	s.headers[video] = headerSet(other.pointers("https://cdn.test/other/"))
	r := run(t, s, video, Options{})
	if r.OK || byID(t, r, "signature").Status != StatusPass || byID(t, r, "video").Status != StatusFail {
		t.Fatalf("ok=%v %+v", r.OK, r.Checks)
	}
	if r.Discovery.Method != MethodHeaders {
		t.Fatalf("method %v", r.Discovery)
	}
}

func TestAttackerResignedBundleNeedsExpectedFingerprint(t *testing.T) {
	genuine := newFixture(t, testData(1000, 3), 256)
	forged := newFixture(t, testData(1000, 3), 256)
	s := newStore()
	s.putBundle(forged, forged.dir())
	video := forged.dir() + "clip.mp4"
	s.put(video, forged.data)
	if r := run(t, s, video, Options{}); !r.OK {
		t.Fatalf("self-consistent bundle: %+v", r.Checks)
	}
	r := run(t, s, video, Options{ExpectedFingerprint: Fingerprint(genuine.pub)})
	if r.OK || byID(t, r, "signer").Status != StatusFail {
		t.Fatalf("expected fingerprint ignored: %+v", r.Checks)
	}
	if r := run(t, s, video, Options{ExpectedFingerprint: Fingerprint(forged.pub)}); !r.OK {
		t.Fatalf("matching fingerprint failed: %+v", r.Checks)
	}
	if r := run(t, s, video, Options{ExpectedFingerprint: "not hex"}); r.OK {
		t.Fatal("malformed expected fingerprint ignored")
	}
}

func TestManifestFingerprintMustMatchPublicKey(t *testing.T) {
	s, f, video := setupSibling(t)
	f.m.SignerFingerprint = strings.Repeat("ab", 32)
	f.resign(t)
	s.putBundle(f, f.dir())
	r := run(t, s, video, Options{})
	if r.OK || byID(t, r, "signer").Status != StatusFail {
		t.Fatalf("%+v", r.Checks)
	}
}

func TestVersion2ShowsTwoIndependentLayers(t *testing.T) {
	s, f, video := setupSibling(t)
	f.m.Version = Version2
	f.m.Capture = json.RawMessage(`{"session_id":"00112233445566778899aabbccddeeff","platform":"ios","attestation_type":"apple-app-attest","chain_root":"ab"}`)
	f.m.Meta = map[string]string{"attestation_verified": "true"}
	f.resign(t)
	s.putBundle(f, f.dir())
	r := run(t, s, video, Options{})
	if !r.OK || r.Layer("sealed").Status != StatusPass {
		t.Fatalf("%+v", r.Checks)
	}
	c := byID(t, r, "capture")
	if c.Status != StatusUnverified || r.Layer("capture").Status != StatusUnverified {
		t.Fatalf("capture layer must stay unverified in the browser: %+v", c)
	}
	if value(c, "capture.platform") != "ios" || value(c, "meta.attestation_verified") != "true" {
		t.Fatalf("capture values: %+v", c.Values)
	}
	s.objects[video] = append([]byte{9}, f.data[1:]...)
	r = run(t, s, video, Options{})
	if r.Layer("sealed").Status != StatusFail || r.Layer("capture").Status != StatusUnverified {
		t.Fatalf("layers: %+v", r.Layers)
	}
}

func TestPointerVersionMustMatchManifest(t *testing.T) {
	f := newFixture(t, testData(1000, 3), 256)
	s := newStore()
	video := "https://videos.test/clip.mp4"
	s.putBundle(f, "https://cdn.test/b/")
	s.put(video, f.data)
	p := f.pointers("https://cdn.test/b/")
	p.Version = "2"
	s.headers[video] = headerSet(p)
	r := run(t, s, video, Options{})
	if r.OK || byID(t, r, "manifest").Code != "pointer-version-mismatch" {
		t.Fatalf("%+v", r.Checks)
	}
}

func TestFolderURLWithQueryAndFragment(t *testing.T) {
	f := newFixture(t, testData(1000, 3), 256)
	s := newStore()
	s.putBundle(f, f.dir())
	s.put(f.dir()+"clip.mp4", f.data)
	for _, suffix := range []string{"?x=1", "#frag"} {
		r := run(t, s, f.dir()+suffix, Options{})
		if !r.OK || r.VideoURL != f.dir()+"clip.mp4" {
			t.Fatalf("%q: ok=%v video=%q %+v", suffix, r.OK, r.VideoURL, r.Checks)
		}
	}
}

func TestExpectedFingerprintMustBeLowercaseHexOfFullLength(t *testing.T) {
	s, f, video := setupSibling(t)
	fp := Fingerprint(f.pub)
	for name, bad := range map[string]string{"uppercase": strings.ToUpper(fp), "short": fp[:32], "long": fp + "00", "spaces": " " + fp} {
		if name == "uppercase" {
			if r := run(t, s, video, Options{ExpectedFingerprint: bad}); !r.OK {
				t.Fatal("hex case must not matter")
			}
			continue
		}
		if r := run(t, s, video, Options{ExpectedFingerprint: bad}); r.OK {
			t.Errorf("%s fingerprint accepted", name)
		}
	}
}

func TestTimestampPassIsMarkedUnauthenticated(t *testing.T) {
	s, _, video := setupSibling(t)
	c := byID(t, run(t, s, video, Options{}), "timestamp")
	if c.Code != "imprint-ok-time-unauthenticated" || value(c, "tsa_chain_validated") != "false" {
		t.Fatalf("%+v", c)
	}
}

func TestChunkBufferNeverExceedsFileSize(t *testing.T) {
	f := newFixture(t, testData(100, 1), MaxChunkSize)
	s := newStore()
	s.putBundle(f, f.dir())
	s.put(f.dir()+"clip.mp4", f.data)
	if r := run(t, s, f.dir()+"clip.mp4", Options{}); !r.OK || s.maxRange != 100 {
		t.Fatalf("ok=%v largest buffer %d", r.OK, s.maxRange)
	}
}

func TestVersion1HasNoCaptureCheck(t *testing.T) {
	s, _, video := setupSibling(t)
	r := run(t, s, video, Options{})
	for _, c := range r.Checks {
		if c.ID == "capture" {
			t.Fatal("v1 manifest has a capture check")
		}
	}
	if r.Layer("capture").ID != "" {
		t.Fatal("v1 manifest has a capture layer")
	}
}

func TestContextCancelStopsHashing(t *testing.T) {
	s, _, video := setupSibling(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := Verify(ctx, s, video, Options{Checker: StdlibChecker{}})
	if r.OK {
		t.Fatal("cancelled run reported success")
	}
}

type zeroStore struct {
	*fakeStore
	video string
	size  int64
	reads int
}

func (z *zeroStore) Range(_ context.Context, url string, off int64, buf []byte) (int, int64, error) {
	if url != z.video {
		return z.fakeStore.Range(context.Background(), url, off, buf)
	}
	z.reads++
	n := int(min(int64(len(buf)), z.size-off))
	clear(buf[:n])
	return n, z.size, nil
}

func TestOneGigabyteFileVerifiesInBoundedMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("hashes 1 GiB")
	}
	const size = 1 << 30
	const chunk = 4 << 20
	zero := make([]byte, chunk)
	leaf := MerkleLeaf(zero)
	var leaves [][32]byte
	for i := 0; i < size/chunk; i++ {
		leaves = append(leaves, leaf)
	}
	h := sha256.New()
	for i := 0; i < size/chunk; i++ {
		h.Write(zero)
	}
	f := &fixture{name: "big.bin", chunkSize: chunk, sha: hex.EncodeToString(h.Sum(nil)), size: size, createdAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	f.pub, f.priv, _ = ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(f.pub)
	f.pubPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	f.finish(t, leaves)
	z := &zeroStore{fakeStore: newStore(), video: f.dir() + "big.bin", size: size}
	z.putBundle(f, f.dir())
	z.put(z.video, nil)
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var peak uint64
	r := Verify(context.Background(), z, z.video, Options{Checker: StdlibChecker{}, Progress: func(done, total int64) {
		if done%(32<<20) == 0 {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			peak = max(peak, m.HeapInuse)
		}
	}})
	runtime.ReadMemStats(&after)
	if !r.OK || z.reads != size/chunk {
		t.Fatalf("ok=%v reads=%d checks=%+v", r.OK, z.reads, r.Checks)
	}
	if peak > before.HeapInuse+24<<20 {
		t.Fatalf("heap grew from %d to %d bytes while hashing 1 GiB", before.HeapInuse, peak)
	}
}

func TestGarbageManifestBehindHeadersFailsTheManifestCheck(t *testing.T) {
	f := newFixture(t, testData(1000, 3), 256)
	s := newStore()
	video := "https://videos.test/clip.mp4"
	s.putBundle(f, "https://cdn.test/b/")
	s.put("https://cdn.test/b/manifest.json", []byte("<html>"))
	s.put(video, f.data)
	s.headers[video] = headerSet(f.pointers("https://cdn.test/b/"))
	r := run(t, s, video, Options{})
	if r.OK || byID(t, r, "manifest").Status != StatusFail || byID(t, r, "signature").Status != StatusSkipped {
		t.Fatalf("%+v", r.Checks)
	}
}

func TestEqualHexRejectsEmptyAndWrongLength(t *testing.T) {
	full := strings.Repeat("ab", 32)
	for name, c := range map[string][2]string{"both empty": {"", ""}, "short": {"ab", "ab"}, "one empty": {full, ""}, "not hex": {strings.Repeat("zz", 32), strings.Repeat("zz", 32)}} {
		if equalHex(c[0], c[1]) {
			t.Errorf("%s accepted", name)
		}
	}
	if !equalHex(full, full) {
		t.Fatal("equal values rejected")
	}
}
