// Package sealverify checks a sealed video bundle against its signed manifest.
package sealverify

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"
)

const (
	Version1 = "evidencelock/1"
	Version2 = "evidencelock/2"

	MaxChunkSize = 64 << 20
	MaxChunks    = 1 << 20
	maxFileSize  = 1 << 50
)

type Manifest struct {
	Version           string            `json:"version"`
	FileName          string            `json:"file_name"`
	Size              int64             `json:"size"`
	SHA256            string            `json:"sha256"`
	ChunkSize         int64             `json:"chunk_size"`
	ChunkCount        int64             `json:"chunk_count"`
	MerkleRoot        string            `json:"merkle_root"`
	ChunksSHA256      string            `json:"chunks_sha256"`
	SignerFingerprint string            `json:"signer_fingerprint"`
	CreatedAt         string            `json:"created_at"`
	ToolVersion       string            `json:"tool_version"`
	Meta              map[string]string `json:"meta"`
	Capture           json.RawMessage   `json:"capture,omitempty"`
}

var manifestKeys = map[string]bool{
	"version": true, "file_name": true, "size": true, "sha256": true, "chunk_size": true, "chunk_count": true,
	"merkle_root": true, "chunks_sha256": true, "signer_fingerprint": true, "created_at": true,
	"tool_version": true, "meta": true, "capture": true,
}

// ParseManifest rejects duplicate, unknown or differently cased top-level keys.
func ParseManifest(raw []byte) (*Manifest, error) {
	if err := checkTopLevelKeys(raw); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("manifest: trailing data")
	}
	if err := m.check(); err != nil {
		return nil, err
	}
	return &m, nil
}

func checkTopLevelKeys(raw []byte) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return errors.New("manifest: not a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		key, isString := tok.(string)
		if err != nil || !isString {
			return errors.New("manifest: bad key")
		}
		if !manifestKeys[key] || seen[key] {
			return fmt.Errorf("manifest: unknown or repeated key %q", key)
		}
		seen[key] = true
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return fmt.Errorf("manifest: %w", err)
		}
	}
	return nil
}

func (m *Manifest) check() error {
	if err := m.checkVersion(); err != nil {
		return err
	}
	rules := []struct {
		field string
		ok    bool
	}{
		{"file_name", safeFileName(m.FileName)},
		{"size", m.Size > 0 && m.Size <= maxFileSize},
		{"chunk_size", m.ChunkSize > 0 && m.ChunkSize <= MaxChunkSize},
	}
	for _, r := range rules {
		if !r.ok {
			return fmt.Errorf("manifest: invalid %s", r.field)
		}
	}
	if want := (m.Size + m.ChunkSize - 1) / m.ChunkSize; m.ChunkCount != want {
		return fmt.Errorf("manifest: chunk_count is %d, size and chunk_size give %d", m.ChunkCount, want)
	}
	if m.ChunkCount > MaxChunks {
		return fmt.Errorf("manifest: more than %d chunks", MaxChunks)
	}
	for field, value := range map[string]string{"sha256": m.SHA256, "merkle_root": m.MerkleRoot, "chunks_sha256": m.ChunksSHA256, "signer_fingerprint": m.SignerFingerprint} {
		if !isLowerHex32(value) {
			return fmt.Errorf("manifest: %s is not 64 lowercase hex characters", field)
		}
	}
	if t, err := time.Parse(time.RFC3339, m.CreatedAt); err != nil || t.IsZero() || !strings.HasSuffix(m.CreatedAt, "Z") {
		return errors.New("manifest: created_at is not UTC RFC 3339")
	}
	return nil
}

func (m *Manifest) checkVersion() error {
	hasCapture := len(bytes.TrimSpace(m.Capture)) > 0
	if hasCapture && !bytes.HasPrefix(bytes.TrimSpace(m.Capture), []byte("{")) {
		return errors.New("manifest: capture is not an object")
	}
	switch m.Version {
	case Version1, Version2:
	default:
		return fmt.Errorf("manifest: unknown version %q", m.Version)
	}
	if (m.Version == Version2) != hasCapture {
		return fmt.Errorf("manifest: version %s and the capture section disagree", m.Version)
	}
	return nil
}

func isLowerHex32(s string) bool {
	b, err := hex.DecodeString(s)
	return err == nil && len(b) == 32 && hex.EncodeToString(b) == s
}

func safeFileName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`/\:`, r) }) < 0
}
