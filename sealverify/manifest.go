// Package sealverify checks sealed video bundles in the browser.
package sealverify

import (
	"bytes"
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

	MaxChunkSize = 32 << 20
	MaxChunks    = 1 << 20
	maxFileSize  = 1 << 46
)

type Manifest struct {
	Version           string            `json:"version"`
	FileName          string            `json:"file_name"`
	CreatedAt         string            `json:"created_at"`
	ToolVersion       string            `json:"tool_version"`
	Meta              map[string]string `json:"meta"`
	SignerFingerprint string            `json:"signer_fingerprint"`
	Size              int64             `json:"size"`
	SHA256            string            `json:"sha256"`
	ChunkSize         int64             `json:"chunk_size"`
	ChunkCount        int64             `json:"chunk_count"`
	ChunksSHA256      string            `json:"chunks_sha256"`
	MerkleRoot        string            `json:"merkle_root"`
	Capture           json.RawMessage   `json:"capture,omitempty"`
}

var manifestKeys = map[string]bool{
	"version": true, "file_name": true, "size": true, "sha256": true, "chunk_size": true, "chunk_count": true,
	"merkle_root": true, "chunks_sha256": true, "signer_fingerprint": true, "created_at": true,
	"tool_version": true, "meta": true, "capture": true,
}

// ParseManifest rejects duplicate keys at any depth and unknown top-level keys.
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
		return nil, errors.New("manifest: data after the object")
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
	return scanObject(dec, true)
}

// scanObject consumes an object body after its opening brace.
func scanObject(dec *json.Decoder, top bool) error {
	seen := map[string]bool{}
	for dec.More() {
		tok, err := dec.Token()
		key, isString := tok.(string)
		if err != nil || !isString {
			return errors.New("manifest: bad key")
		}
		if seen[key] || (top && !manifestKeys[key]) {
			return fmt.Errorf("manifest: unknown or repeated key %q", key)
		}
		seen[key] = true
		if err := scanValue(dec); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

func scanValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	switch tok {
	case json.Delim('{'):
		return scanObject(dec, false)
	case json.Delim('['):
		for dec.More() {
			if err := scanValue(dec); err != nil {
				return err
			}
		}
		_, err := dec.Token()
		return err
	}
	return nil
}

func (m *Manifest) check() error {
	if err := m.checkVersion(); err != nil {
		return err
	}
	if !safeFileName(m.FileName) {
		return errors.New("manifest: invalid file_name")
	}
	rules := []struct {
		field string
		ok    bool
	}{
		{"size", m.Size > 0 && m.Size <= maxFileSize},
		{"chunk_size", m.ChunkSize > 0 && m.ChunkSize <= MaxChunkSize},
	}
	for _, r := range rules {
		if !r.ok {
			return fmt.Errorf("manifest: invalid %s", r.field)
		}
	}
	if want := (m.Size + m.ChunkSize - 1) / m.ChunkSize; m.ChunkCount != want {
		return fmt.Errorf("manifest: chunk_count %d, but size and chunk_size need %d", m.ChunkCount, want)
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
		return fmt.Errorf("manifest: version %q is not supported", m.Version)
	}
	if (m.Version == Version2) != hasCapture {
		return fmt.Errorf("manifest: version %s and the capture section disagree", m.Version)
	}
	return nil
}

func isLowerHex32(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func safeFileName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	for _, r := range name {
		switch {
		case r == '/' || r == '\\' || r == ':':
			return false
		case unicode.IsControl(r):
			return false
		}
	}
	return true
}
