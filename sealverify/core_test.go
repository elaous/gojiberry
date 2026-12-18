package sealverify

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func referenceRoot(leaves [][32]byte) [32]byte {
	level := leaves
	for len(level) > 1 {
		var next [][32]byte
		for i := 0; i < len(level); i += 2 {
			if i+1 == len(level) {
				next = append(next, level[i])
				continue
			}
			next = append(next, sha256.Sum256(append(append([]byte{1}, level[i][:]...), level[i+1][:]...)))
		}
		level = next
	}
	return level[0]
}

func TestMerkleRootPromotesUnpairedNodes(t *testing.T) {
	for _, n := range []int{1, 2, 3, 7, 8} {
		var leaves [][32]byte
		for i := 0; i < n; i++ {
			leaves = append(leaves, MerkleLeaf([]byte{byte(i)}))
		}
		got, err := MerkleRoot(leaves)
		if err != nil || got != referenceRoot(leaves) {
			t.Fatalf("n=%d: root %x err %v", n, got, err)
		}
	}
	if _, err := MerkleRoot(nil); err == nil {
		t.Fatal("empty tree accepted")
	}
}

func TestMerkleLeafKnownAnswer(t *testing.T) {
	want := sha256.Sum256([]byte("\x00abc"))
	if MerkleLeaf([]byte("abc")) != want {
		t.Fatal("leaf is not SHA256(0x00 || chunk)")
	}
}

func TestMerkleThreeLeavesPromoteNotDuplicate(t *testing.T) {
	a, b, c := MerkleLeaf([]byte("a")), MerkleLeaf([]byte("b")), MerkleLeaf([]byte("c"))
	ab := sha256.Sum256(append(append([]byte{1}, a[:]...), b[:]...))
	want := sha256.Sum256(append(append([]byte{1}, ab[:]...), c[:]...))
	got, _ := MerkleRoot([][32]byte{a, b, c})
	if got != want {
		t.Fatal("unpaired leaf was not promoted unchanged")
	}
}

func TestParseManifestAcceptsSealOutput(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	m, err := ParseManifest(f.manifest)
	if err != nil || m.SHA256 != f.sha || m.ChunkCount != 3 {
		t.Fatalf("%v %+v", err, m)
	}
}

func TestParseManifestRejects(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	mutate := func(fn func(m *Manifest)) []byte {
		c := *f.m
		fn(&c)
		raw, _ := json.MarshalIndent(&c, "", "  ")
		return raw
	}
	good := string(f.manifest)
	cases := map[string][]byte{
		"empty":                {},
		"not json":             []byte("{"),
		"array":                []byte("[]"),
		"unknown field":        []byte(strings.Replace(good, `"version"`, `"extra": 1, "version"`, 1)),
		"trailing data":        []byte(good + " {}"),
		"unknown version":      mutate(func(m *Manifest) { m.Version = "evidencelock/3" }),
		"v2 without capture":   mutate(func(m *Manifest) { m.Version = Version2 }),
		"v1 with capture":      mutate(func(m *Manifest) { m.Capture = json.RawMessage(`{"a":1}`) }),
		"slash in name":        mutate(func(m *Manifest) { m.FileName = "a/b.mp4" }),
		"backslash in name":    mutate(func(m *Manifest) { m.FileName = `a\b.mp4` }),
		"dotdot name":          mutate(func(m *Manifest) { m.FileName = ".." }),
		"empty name":           mutate(func(m *Manifest) { m.FileName = "" }),
		"zero size":            mutate(func(m *Manifest) { m.Size = 0 }),
		"chunk count mismatch": mutate(func(m *Manifest) { m.ChunkCount = 4 }),
		"chunk too big":        mutate(func(m *Manifest) { m.ChunkSize = MaxChunkSize + 1 }),
		"uppercase hex":        mutate(func(m *Manifest) { m.SHA256 = strings.ToUpper(m.SHA256) }),
		"short hex":            mutate(func(m *Manifest) { m.MerkleRoot = "ab" }),
		"local time":           mutate(func(m *Manifest) { m.CreatedAt = "2026-12-05T10:00:00+01:00" }),
		"too many chunks":      mutate(func(m *Manifest) { m.Size = MaxChunks + 1; m.ChunkSize = 1; m.ChunkCount = MaxChunks + 1 }),
		"duplicate key":        []byte(strings.Replace(good, `"version"`, `"size": 1, "size"`, 1)),
		"case-folded key":      []byte(strings.Replace(good, `"file_name"`, `"File_Name"`, 1)),
		"duplicate meta key":   []byte(strings.Replace(good, `"case_id": "42"`, `"case_id": "42", "case_id": "43"`, 1)),
		"missing capture type": mutate(func(m *Manifest) { m.Version = Version2; m.Capture = json.RawMessage(`[1]`) }),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseManifest(raw); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestParseManifestIgnoresWhitespace(t *testing.T) {
	f := newFixture(t, testData(300, 1), 100)
	compact, _ := json.Marshal(f.m)
	if _, err := ParseManifest(compact); err != nil {
		t.Fatal(err)
	}
}

func TestParseManifestAcceptsVersion2WithCapture(t *testing.T) {
	f := newFixture(t, testData(100, 1), 100)
	f.m.Version = Version2
	f.m.Capture = json.RawMessage(`{"session_id":"00","platform":"ios"}`)
	f.resign(t)
	m, err := ParseManifest(f.manifest)
	if err != nil || m.Version != Version2 {
		t.Fatalf("%v", err)
	}
}

func TestParsePublicKey(t *testing.T) {
	f := newFixture(t, testData(10, 1), 10)
	pub, err := ParsePublicKey(f.pubPEM)
	if err != nil || !bytes.Equal(pub, f.pub) {
		t.Fatalf("%v", err)
	}
	rsaLike := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("junk")})
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKIXPublicKey(other)
	two := append(append([]byte{}, f.pubPEM...), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})...)
	for name, raw := range map[string][]byte{
		"empty": {}, "garbage": []byte("hello"), "bad der": rsaLike, "wrong block type": bytes.ReplaceAll(f.pubPEM, []byte("PUBLIC"), []byte("PRIVATE")),
		"two blocks": two, "trailing": append(append([]byte{}, f.pubPEM...), "x"...),
	} {
		if _, err := ParsePublicKey(raw); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestFingerprintIsSHA256OfRawKey(t *testing.T) {
	f := newFixture(t, testData(10, 1), 10)
	sum := sha256.Sum256(f.pub)
	if Fingerprint(f.pub) != hex.EncodeToString(sum[:]) {
		t.Fatal("fingerprint")
	}
}

func TestSignedMessageHasDomainPrefix(t *testing.T) {
	if string(SignedMessage([]byte("m"))) != "evidencelock-v1\nm" {
		t.Fatal("prefix")
	}
}

func TestParseTimestamp(t *testing.T) {
	sig := []byte("signature")
	gen := time.Date(2026, 12, 5, 10, 0, 1, 0, time.UTC)
	ts, err := ParseTimestamp(buildTSR(sig, gen, 0))
	if err != nil || !ts.GenTime.Equal(gen) || ts.Status != 0 {
		t.Fatalf("%v %+v", err, ts)
	}
	want := sha256.Sum256(sig)
	if !bytes.Equal(ts.Imprint, want[:]) || ts.HashAlgorithm != "sha256" {
		t.Fatalf("imprint %x alg %s", ts.Imprint, ts.HashAlgorithm)
	}
	frac := buildTSRTime(sig, "20261205100001.25Z", 0)
	if ts, err := ParseTimestamp(frac); err != nil || ts.GenTime.Nanosecond() != 250_000_000 {
		t.Fatalf("fractional genTime: %v", err)
	}
	good := buildTSR(sig, gen, 0)
	for name, raw := range map[string][]byte{
		"empty":                  {},
		"truncated":              good[:len(good)/2],
		"trailing":               append(append([]byte{}, good...), 0),
		"rejected":               buildTSR(sig, gen, 2),
		"waiting":                buildTSR(sig, gen, 3),
		"granted with mods":      buildTSR(sig, gen, 1),
		"trailing zero fraction": buildTSRTime(sig, "20261205100001.50Z", 0),
		"no Z":                   buildTSRTime(sig, "20261205100001", 0),
		"offset":                 buildTSRTime(sig, "20261205100001+0100", 0),
		"letters":                buildTSRTime(sig, "2026120510000aZ", 0),
		"tst version 2":          buildTSRVersion(sig, gen, 2),
		"sha1 imprint":           buildTSRWith(sig, gen, 0, oidSHA1Test),
		"garbage":                []byte("not der"),
		"wrong content":          mustMarshal(t, struct{ A int }{1}),
	} {
		if _, err := ParseTimestamp(raw); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestStdlibCheckerVerifies(t *testing.T) {
	f := newFixture(t, testData(10, 1), 10)
	ok, impl, err := StdlibChecker{}.VerifyEd25519(context.Background(), f.pub, SignedMessage(f.manifest), f.sig)
	if !ok || err != nil || impl == "" {
		t.Fatalf("%v %v %q", ok, err, impl)
	}
	ok, _, _ = StdlibChecker{}.VerifyEd25519(context.Background(), f.pub, SignedMessage(append([]byte("x"), f.manifest...)), f.sig)
	if ok {
		t.Fatal("tampered message verified")
	}
	if ok, _, _ := (StdlibChecker{}).VerifyEd25519(context.Background(), f.pub[:5], nil, f.sig); ok {
		t.Fatal("short key verified")
	}
}

func TestMerkleRootOfBytesMatchesMerkleRoot(t *testing.T) {
	for n := 1; n <= 17; n++ {
		var leaves [][32]byte
		var flat []byte
		for i := 0; i < n; i++ {
			l := MerkleLeaf([]byte{byte(i), byte(n)})
			leaves = append(leaves, l)
			flat = append(flat, l[:]...)
		}
		want, _ := MerkleRoot(leaves)
		got, err := merkleRootOfBytes(flat)
		if err != nil || got != want || got != referenceRoot(leaves) {
			t.Fatalf("n=%d: %x vs %x (%v)", n, got, want, err)
		}
	}
	if _, err := merkleRootOfBytes(make([]byte, 33)); err == nil {
		t.Fatal("ragged leaf bytes accepted")
	}
	if _, err := merkleRootOfBytes(nil); err == nil {
		t.Fatal("empty accepted")
	}
}

func TestParseTimestampStructureChecks(t *testing.T) {
	sig := []byte("signature")
	gen := time.Date(2026, 12, 5, 10, 0, 1, 0, time.UTC)
	good := buildTSR(sig, gen, 0)
	statusOnly := mustMarshal(t, struct{ Status tsrStatus }{tsrStatus{Status: 2}})
	if _, err := ParseTimestamp(statusOnly); err == nil || !strings.Contains(err.Error(), "not granted") {
		t.Fatalf("rejection without token reported as %v", err)
	}
	if _, err := ParseTimestamp(mustMarshal(t, struct{ Status tsrStatus }{tsrStatus{Status: 0}})); err == nil || !strings.Contains(err.Error(), "no token") {
		t.Fatalf("granted without token: %v", err)
	}
	asSet := append([]byte(nil), good...)
	asSet[0] = 0x31
	if _, err := ParseTimestamp(asSet); err == nil {
		t.Fatal("outer SET accepted as SEQUENCE")
	}
	digest := sha256.Sum256(sig)
	at := bytes.Index(good, digest[:])
	if good[at-2] != 0x04 {
		t.Fatalf("imprint header is %x", good[at-2:at])
	}
	retagged := append([]byte(nil), good...)
	retagged[at-2] = 0x84
	if _, err := ParseTimestamp(retagged); err == nil {
		t.Fatal("context-specific imprint accepted")
	}
}
