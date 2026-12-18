package sealverify

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strconv"
	"sync"
	"testing"
	"time"
)

const testBase = "https://store.test/p/"

type fixture struct {
	name                               string
	data                               []byte
	chunkSize                          int
	priv                               ed25519.PrivateKey
	pub                                ed25519.PublicKey
	pubPEM, manifest, sig, chunks, tsr []byte
	sha                                string
	size                               int64
	m                                  *Manifest
	createdAt                          time.Time
}

func testData(size int, seed byte) []byte {
	b := make([]byte, size)
	for i := range b {
		b[i] = byte(i*31) ^ seed
	}
	return b
}

func newFixture(t testing.TB, data []byte, chunkSize int) *fixture {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{name: "clip.mp4", data: data, chunkSize: chunkSize, priv: priv, pub: pub, createdAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	f.pubPEM = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	var leaves [][32]byte
	for off := 0; off < len(data); off += chunkSize {
		end := min(off+chunkSize, len(data))
		leaves = append(leaves, MerkleLeaf(data[off:end]))
	}
	f.finish(t, leaves)
	return f
}

func (f *fixture) finish(t testing.TB, leaves [][32]byte) {
	t.Helper()
	var chunks []byte
	for _, l := range leaves {
		chunks = append(chunks, l[:]...)
	}
	root, err := MerkleRoot(leaves)
	if err != nil {
		t.Fatal(err)
	}
	chunksSum := sha256.Sum256(chunks)
	if f.sha == "" {
		sum := sha256.Sum256(f.data)
		f.sha = hex.EncodeToString(sum[:])
	}
	if f.size == 0 {
		f.size = int64(len(f.data))
	}
	f.m = &Manifest{
		Version: Version1, FileName: f.name, Size: f.size, SHA256: f.sha,
		ChunkSize: int64(f.chunkSize), ChunkCount: int64(len(leaves)), MerkleRoot: hex.EncodeToString(root[:]),
		ChunksSHA256: hex.EncodeToString(chunksSum[:]), SignerFingerprint: Fingerprint(f.pub),
		CreatedAt: f.createdAt.Format(time.RFC3339), ToolVersion: "test", Meta: map[string]string{"case_id": "42"},
	}
	f.chunks = chunks
	f.resign(t)
}

func (f *fixture) resign(t testing.TB) {
	t.Helper()
	raw, err := json.MarshalIndent(f.m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	f.manifest = raw
	f.sig = ed25519.Sign(f.priv, SignedMessage(raw))
	f.tsr = buildTSR(f.sig, f.createdAt.Add(time.Second), 0)
}

func (f *fixture) dir() string { return testBase + f.sha + "/" }

func (f *fixture) files() map[string][]byte {
	return map[string][]byte{
		"manifest.json": f.manifest, "manifest.sig": f.sig, "chunks.bin": f.chunks,
		"manifest.tsr": f.tsr, "signer.pub.pem": f.pubPEM,
	}
}

func (f *fixture) pointers(prefix string) Pointers {
	return Pointers{
		Manifest: prefix + "manifest.json", Signature: prefix + "manifest.sig", Timestamp: prefix + "manifest.tsr",
		Pubkey: prefix + "signer.pub.pem", Chunks: prefix + "chunks.bin", Version: "1",
	}
}

type tsrAlg struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type tsrImprint struct {
	Alg    tsrAlg
	Digest []byte
}

type tsrInfo struct {
	Version int
	Policy  asn1.ObjectIdentifier
	Imprint tsrImprint
	Serial  *big.Int
	GenTime asn1.RawValue
}

type tsrEncap struct {
	Type    asn1.ObjectIdentifier
	Content []byte `asn1:"explicit,tag:0"`
}

type tsrSigned struct {
	Version    int
	DigestAlgs []tsrAlg `asn1:"set"`
	Encap      tsrEncap
	Extra      []asn1.RawValue `asn1:"set"`
}

type tsrContent struct {
	Type    asn1.ObjectIdentifier
	Content tsrSigned `asn1:"explicit,tag:0"`
}

type tsrStatus struct{ Status int }

type tsrResp struct {
	Status tsrStatus
	Token  tsrContent
}

var (
	oidSHA256Test = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA1Test   = asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26}
)

func buildTSR(sig []byte, genTime time.Time, status int) []byte {
	return buildTSRWith(sig, genTime, status, oidSHA256Test)
}

func buildTSRWith(sig []byte, genTime time.Time, status int, alg asn1.ObjectIdentifier) []byte {
	return buildTSRFull(sig, asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagGeneralizedTime, Bytes: []byte(genTime.UTC().Format("20060102150405Z"))}, status, alg, 1)
}

func buildTSRTime(sig []byte, gen string, status int) []byte {
	return buildTSRFull(sig, asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagGeneralizedTime, Bytes: []byte(gen)}, status, oidSHA256Test, 1)
}

func buildTSRVersion(sig []byte, genTime time.Time, version int) []byte {
	return buildTSRFull(sig, asn1.RawValue{Class: asn1.ClassUniversal, Tag: asn1.TagGeneralizedTime, Bytes: []byte(genTime.UTC().Format("20060102150405Z"))}, 0, oidSHA256Test, version)
}

func buildTSRFull(sig []byte, gen asn1.RawValue, status int, alg asn1.ObjectIdentifier, version int) []byte {
	digest := sha256.Sum256(sig)
	info, _ := asn1.Marshal(tsrInfo{
		Version: version, Policy: asn1.ObjectIdentifier{1, 2, 3, 4},
		Imprint: tsrImprint{Alg: tsrAlg{Algorithm: alg, Parameters: asn1.NullRawValue}, Digest: digest[:]},
		Serial:  big.NewInt(7), GenTime: gen,
	})
	out, _ := asn1.Marshal(tsrResp{Status: tsrStatus{Status: status}, Token: tsrContent{
		Type: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2},
		Content: tsrSigned{
			Version: 3, DigestAlgs: []tsrAlg{{Algorithm: oidSHA256Test, Parameters: asn1.NullRawValue}},
			Encap: tsrEncap{Type: asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}, Content: info},
			Extra: []asn1.RawValue{},
		},
	}})
	return out
}

type request struct{ method, url string }

type fakeStore struct {
	mu          sync.Mutex
	objects     map[string][]byte
	headers     map[string]map[string]string
	requests    []request
	maxRange    int
	ignoreRange bool
	total       map[string]int64
}

func newStore() *fakeStore {
	return &fakeStore{objects: map[string][]byte{}, headers: map[string]map[string]string{}, total: map[string]int64{}}
}

func (s *fakeStore) put(url string, data []byte) { s.objects[url] = data }

func (s *fakeStore) putBundle(f *fixture, base string) {
	for name, b := range f.files() {
		s.put(base+name, b)
	}
}

func (s *fakeStore) record(method, url string) {
	s.mu.Lock()
	s.requests = append(s.requests, request{method, url})
	s.mu.Unlock()
}

func (s *fakeStore) Head(_ context.Context, url string) (Response, error) {
	s.record("HEAD", url)
	data, ok := s.objects[url]
	if !ok {
		return Response{}, ErrNotFound
	}
	h := map[string]string{"content-length": itoa(len(data)), "content-type": "video/mp4"}
	for k, v := range s.headers[url] {
		h[k] = v
	}
	return Response{Header: h}, nil
}

func (s *fakeStore) Get(_ context.Context, url string, limit int64) ([]byte, error) {
	s.record("GET", url)
	data, ok := s.objects[url]
	if !ok {
		return nil, ErrNotFound
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return append([]byte(nil), data...), nil
}

func (s *fakeStore) Range(_ context.Context, url string, off int64, buf []byte) (int, int64, error) {
	s.record("RANGE", url)
	data, ok := s.objects[url]
	if !ok {
		return 0, 0, ErrNotFound
	}
	if s.ignoreRange {
		return 0, 0, errors.New("server ignored Range")
	}
	s.mu.Lock()
	s.maxRange = max(s.maxRange, len(buf))
	s.mu.Unlock()
	total := int64(len(data))
	if t, ok := s.total[url]; ok {
		total = t
	}
	if off >= int64(len(data)) {
		return 0, total, nil
	}
	return copy(buf, data[off:]), total, nil
}

func itoa(n int) string { return strconv.Itoa(n) }
