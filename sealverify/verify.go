package sealverify

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Status string

const (
	StatusPass       Status = "pass"
	StatusFail       Status = "fail"
	StatusSkipped    Status = "skipped"
	StatusUnverified Status = "unverified"
)

type Value struct{ Name, Value string }

type Check struct {
	ID     string
	Status Status
	Code   string
	Values []Value
}

type Layer struct {
	ID     string
	Status Status
}

type Report struct {
	VideoURL    string
	ContentType string
	Discovery   *Discovery
	Manifest    *Manifest
	Checks      []Check
	Layers      []Layer
	OK          bool
}

func (r *Report) Layer(id string) Layer {
	for _, l := range r.Layers {
		if l.ID == id {
			return l
		}
	}
	return Layer{}
}

type Options struct {
	Manual              Pointers
	Checker             SignatureChecker
	ExpectedFingerprint string
	Progress            func(done, total int64)
}

type runner struct {
	ctx    context.Context
	f      Fetcher
	opt    Options
	report *Report
}

var sealedChecks = []string{"discovery", "manifest", "signature", "signer", "chunks", "timestamp", "video"}

// Verify never returns early without a failing check; it fails closed.
func Verify(ctx context.Context, f Fetcher, videoURL string, opt Options) *Report {
	if opt.Checker == nil {
		opt.Checker = StdlibChecker{}
	}
	r := &runner{ctx: ctx, f: f, opt: opt, report: &Report{VideoURL: videoURL}}
	r.run()
	r.finish()
	return r.report
}

func (r *runner) add(id string, status Status, code string, values ...Value) Status {
	r.report.Checks = append(r.report.Checks, Check{ID: id, Status: status, Code: code, Values: values})
	return status
}

func (r *runner) fail(id, code string, err error, values ...Value) {
	if err != nil {
		values = append(values, Value{"error", err.Error()})
	}
	r.add(id, StatusFail, code, values...)
}

func (r *runner) skipFrom(ids ...string) {
	for _, id := range ids {
		r.add(id, StatusSkipped, "skipped")
	}
}

func (r *runner) run() {
	d, err := Discover(r.ctx, r.f, r.report.VideoURL, r.opt.Manual)
	r.report.Discovery = d
	values := []Value{}
	if d != nil {
		values = append(values, Value{"method", d.Method}, Value{"video_url", r.report.VideoURL})
		for _, a := range d.Attempts {
			values = append(values, Value{"attempt." + a.Method, strings.TrimSpace(a.Outcome + " " + a.Detail)})
		}
	}
	if err != nil {
		r.fail("discovery", "no-bundle", err, values...)
		r.skipFrom("manifest", "signature", "signer", "chunks", "timestamp", "video")
		return
	}
	p := d.Pointers
	values = append(values, Value{"manifest", p.Manifest}, Value{"signature", p.Signature}, Value{"timestamp", p.Timestamp},
		Value{"pubkey", p.Pubkey}, Value{"chunks", p.Chunks}, Value{"pointer_version", p.Version})
	r.add("discovery", StatusPass, "ok", values...)

	rawManifest, err := r.f.Get(r.ctx, p.Manifest, maxManifestBytes)
	if err != nil {
		r.fail("manifest", "fetch-failed", err, Value{"url", p.Manifest})
		r.skipFrom("signature", "signer", "chunks", "timestamp", "video")
		return
	}
	m, err := ParseManifest(rawManifest)
	if err != nil {
		r.fail("manifest", "invalid", err, Value{"url", p.Manifest})
		r.skipFrom("signature", "signer", "chunks", "timestamp", "video")
		return
	}
	r.report.Manifest = m
	values = manifestValues(p, m, rawManifest)
	if p.Version != "" && p.Version != strings.TrimPrefix(m.Version, "evidencelock/") {
		r.fail("manifest", "pointer-version-mismatch", nil, append(values, Value{"pointer_version", p.Version})...)
		r.skipFrom("signature", "signer", "chunks", "timestamp", "video")
		return
	}
	r.add("manifest", StatusPass, "ok", values...)
	if d.Method == MethodFolder {
		if folder, err := parseHTTPURL(r.report.VideoURL); err == nil {
			r.report.VideoURL = directoryOf(folder).String() + url.PathEscape(m.FileName)
		}
	}

	sig, trusted := r.checkSignature(p, m, rawManifest)
	if !trusted {
		r.skipFrom("chunks", "timestamp", "video")
	} else {
		leaves := r.checkChunks(p, m)
		r.checkTimestamp(p, m, sig)
		r.checkVideo(m, leaves)
	}
	if m.Version == Version2 {
		r.checkCapture(m)
	}
}

func manifestValues(p Pointers, m *Manifest, raw []byte) []Value {
	sum := sha256.Sum256(raw)
	v := []Value{{"url", p.Manifest}, {"manifest_sha256", hex.EncodeToString(sum[:])}, {"version", m.Version}, {"file_name", m.FileName},
		{"size", strconv.FormatInt(m.Size, 10)}, {"sha256", m.SHA256}, {"chunk_size", strconv.FormatInt(m.ChunkSize, 10)},
		{"chunk_count", strconv.FormatInt(m.ChunkCount, 10)}, {"merkle_root", m.MerkleRoot}, {"chunks_sha256", m.ChunksSHA256},
		{"signer_fingerprint", m.SignerFingerprint}, {"created_at", m.CreatedAt}, {"tool_version", m.ToolVersion}}
	keys := make([]string, 0, len(m.Meta))
	for k := range m.Meta {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v = append(v, Value{"meta." + k, m.Meta[k]})
	}
	return v
}

func equalHex(a, b string) bool {
	x, errX := hex.DecodeString(a)
	y, errY := hex.DecodeString(b)
	return errX == nil && errY == nil && len(x) == 32 && len(y) == 32 && subtle.ConstantTimeCompare(x, y) == 1
}

func (r *runner) checkSignature(p Pointers, m *Manifest, rawManifest []byte) (sig []byte, trusted bool) {
	urls := []Value{{"signature_url", p.Signature}, {"pubkey_url", p.Pubkey}}
	sig, err := r.f.Get(r.ctx, p.Signature, 1<<10)
	if err != nil {
		r.fail("signature", "signature-unavailable", err, urls...)
		r.skipFrom("signer")
		return nil, false
	}
	rawPub, err := r.f.Get(r.ctx, p.Pubkey, 16<<10)
	if err != nil {
		r.fail("signature", "pubkey-unavailable", err, urls...)
		r.skipFrom("signer")
		return nil, false
	}
	pub, err := ParsePublicKey(rawPub)
	if err != nil {
		r.fail("signature", "pubkey-invalid", err, urls...)
		r.skipFrom("signer")
		return nil, false
	}
	urls = append(urls, Value{"signature", hex.EncodeToString(sig)}, Value{"public_key", hex.EncodeToString(pub)})
	ok, impl, err := r.opt.Checker.VerifyEd25519(r.ctx, pub, SignedMessage(rawManifest), sig)
	urls = append(urls, Value{"implementation", impl})
	sigOK := false
	switch {
	case err != nil:
		r.fail("signature", "verify-error", err, urls...)
	case !ok:
		r.fail("signature", "signature-invalid", nil, urls...)
	default:
		sigOK = r.add("signature", StatusPass, "ok", urls...) == StatusPass
	}

	fp := Fingerprint(pub)
	vals := []Value{{"fingerprint", fp}, {"manifest.signer_fingerprint", m.SignerFingerprint}}
	signerOK := equalHex(fp, m.SignerFingerprint)
	code := "ok"
	if !signerOK {
		code = "fingerprint-mismatch"
	}
	if r.opt.ExpectedFingerprint != "" {
		vals = append(vals, Value{"expected_fingerprint", r.opt.ExpectedFingerprint})
		if !equalHex(fp, r.opt.ExpectedFingerprint) || len(r.opt.ExpectedFingerprint) != 64 {
			signerOK, code = false, "expected-fingerprint-mismatch"
		}
	} else {
		vals = append(vals, Value{"expected_fingerprint", ""})
	}
	if signerOK {
		r.add("signer", StatusPass, code, vals...)
	} else {
		r.add("signer", StatusFail, code, vals...)
	}
	return sig, sigOK && signerOK
}

func (r *runner) checkChunks(p Pointers, m *Manifest) []byte {
	vals := []Value{{"url", p.Chunks}, {"chunk_count", strconv.FormatInt(m.ChunkCount, 10)}}
	raw, err := r.f.Get(r.ctx, p.Chunks, m.ChunkCount*32)
	if err != nil {
		r.fail("chunks", "chunks-unavailable", err, vals...)
		return nil
	}
	sum := sha256.Sum256(raw)
	computed := hex.EncodeToString(sum[:])
	vals = append(vals, Value{"chunks_sha256.manifest", m.ChunksSHA256}, Value{"chunks_sha256.computed", computed})
	if int64(len(raw)) != m.ChunkCount*32 {
		r.fail("chunks", "chunks-length", nil, append(vals, Value{"length", strconv.Itoa(len(raw))})...)
		return nil
	}
	root, err := merkleRootOfBytes(raw)
	if err != nil {
		r.fail("chunks", "merkle-error", err, vals...)
		return nil
	}
	rootHex := hex.EncodeToString(root[:])
	vals = append(vals, Value{"merkle_root.manifest", m.MerkleRoot}, Value{"merkle_root.computed", rootHex})
	switch {
	case !equalHex(computed, m.ChunksSHA256):
		r.fail("chunks", "chunks-hash-mismatch", nil, vals...)
		return nil
	case !equalHex(rootHex, m.MerkleRoot):
		r.fail("chunks", "merkle-root-mismatch", nil, vals...)
		return nil
	}
	r.add("chunks", StatusPass, "ok", vals...)
	return raw
}

func (r *runner) checkTimestamp(p Pointers, m *Manifest, sig []byte) {
	vals := []Value{{"url", p.Timestamp}}
	raw, err := r.f.Get(r.ctx, p.Timestamp, 256<<10)
	if err != nil {
		r.fail("timestamp", "timestamp-unavailable", err, vals...)
		return
	}
	ts, err := ParseTimestamp(raw)
	if err != nil {
		r.fail("timestamp", "timestamp-invalid", err, vals...)
		return
	}
	want := sha256.Sum256(sig)
	created, _ := time.Parse(time.RFC3339, m.CreatedAt)
	vals = append(vals, Value{"status", strconv.Itoa(ts.Status)}, Value{"hash_algorithm", ts.HashAlgorithm},
		Value{"imprint", hex.EncodeToString(ts.Imprint)}, Value{"imprint.expected", hex.EncodeToString(want[:])},
		Value{"gen_time", ts.GenTime.UTC().Format(time.RFC3339)}, Value{"created_at", m.CreatedAt},
		Value{"skew_seconds", strconv.FormatInt(ts.GenTime.Unix()-created.Unix(), 10)})
	if subtle.ConstantTimeCompare(ts.Imprint, want[:]) != 1 {
		r.fail("timestamp", "imprint-mismatch", nil, vals...)
		return
	}
	vals = append(vals, Value{"tsa_chain_validated", "false"})
	r.add("timestamp", StatusPass, "imprint-ok-time-unauthenticated", vals...)
}

func (r *runner) checkVideo(m *Manifest, leaves []byte) {
	video := r.report.VideoURL
	vals := []Value{{"url", video}, {"size.manifest", strconv.FormatInt(m.Size, 10)}}
	if leaves == nil {
		r.add("video", StatusSkipped, "skipped", vals...)
		return
	}
	if resp, err := r.f.Head(r.ctx, video); err == nil {
		r.report.ContentType = resp.Header["content-type"]
	}
	buf := make([]byte, min(m.ChunkSize, m.Size))
	whole := sha256.New()
	var verified int64
	var bad []string
	var done int64
	for i := int64(0); i < m.ChunkCount; i++ {
		if r.ctx.Err() != nil {
			r.fail("video", "cancelled", r.ctx.Err(), vals...)
			return
		}
		want := min(m.ChunkSize, m.Size-i*m.ChunkSize)
		chunk := buf[:want]
		n, total, err := r.f.Range(r.ctx, video, i*m.ChunkSize, chunk)
		vals2 := append(vals[:2:2], Value{"size.server", strconv.FormatInt(total, 10)})
		switch {
		case err != nil:
			r.fail("video", "range-error", err, append(vals2, Value{"chunk", strconv.FormatInt(i, 10)})...)
			return
		case total != m.Size:
			r.fail("video", "size-mismatch", nil, vals2...)
			return
		case int64(n) != want:
			r.fail("video", "short-read", nil, append(vals2, Value{"chunk", strconv.FormatInt(i, 10)})...)
			return
		}
		whole.Write(chunk)
		leaf := MerkleLeaf(chunk)
		if subtle.ConstantTimeCompare(leaf[:], leaves[i*32:i*32+32]) == 1 {
			verified++
		} else if len(bad) < 10 {
			bad = append(bad, strconv.FormatInt(i, 10))
		}
		done += want
		if r.opt.Progress != nil {
			r.opt.Progress(done, m.Size)
		}
	}
	computed := hex.EncodeToString(whole.Sum(nil))
	vals = append(vals, Value{"size.server", strconv.FormatInt(m.Size, 10)}, Value{"sha256.manifest", m.SHA256}, Value{"sha256.computed", computed},
		Value{"chunks.verified", fmt.Sprintf("%d/%d", verified, m.ChunkCount)})
	if len(bad) > 0 {
		r.fail("video", "chunk-mismatch", nil, append(vals, Value{"chunks.bad", strings.Join(bad, ",")})...)
		return
	}
	if !equalHex(computed, m.SHA256) {
		r.fail("video", "sha256-mismatch", nil, vals...)
		return
	}
	r.add("video", StatusPass, "ok", vals...)
}

// checkCapture never reports a pass: device and attestation checks are not done in the browser.
func (r *runner) checkCapture(m *Manifest) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(m.Capture, &fields); err != nil {
		r.fail("capture", "capture-invalid", err)
		return
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var vals []Value
	for _, k := range keys {
		var s string
		if json.Unmarshal(fields[k], &s) != nil {
			s = string(fields[k])
		}
		vals = append(vals, Value{"capture." + k, s})
	}
	if v, ok := m.Meta["attestation_verified"]; ok {
		vals = append(vals, Value{"meta.attestation_verified", v})
	}
	r.add("capture", StatusUnverified, "capture-unverified", vals...)
}

func (r *runner) finish() {
	status := StatusPass
	for _, id := range sealedChecks {
		found := false
		for _, c := range r.report.Checks {
			if c.ID != id {
				continue
			}
			found = true
			if c.Status == StatusFail {
				status = StatusFail
			} else if c.Status != StatusPass && status != StatusFail {
				status = StatusSkipped
			}
		}
		if !found && status != StatusFail {
			status = StatusSkipped
		}
	}
	r.report.Layers = []Layer{{"sealed", status}}
	for _, c := range r.report.Checks {
		if c.ID == "capture" {
			r.report.Layers = append([]Layer{{"capture", c.Status}}, r.report.Layers...)
		}
	}
	r.report.OK = status == StatusPass
}
