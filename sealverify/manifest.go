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
	MaxSize      = 1 << 50
	MaxChunks    = 1 << 21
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

// ParseManifest fails closed on unknown fields, versions and non-canonical bytes.
func ParseManifest(raw []byte) (*Manifest, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("manifest: %w", err)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return nil, errors.New("manifest: trailing data")
	}
	if err := m.validate(); err != nil {
		return nil, err
	}
	canonical, err := json.MarshalIndent(&m, "", "  ")
	if err != nil || !bytes.Equal(canonical, raw) {
		return nil, errors.New("manifest: not in canonical form")
	}
	return &m, nil
}

func (m *Manifest) validate() error {
	hasCapture := len(m.Capture) > 0
	if hasCapture {
		trimmed := bytes.TrimSpace(m.Capture)
		if trimmed[0] != '{' || !json.Valid(trimmed) {
			return errors.New("manifest: capture must be an object")
		}
	}
	switch {
	case m.Version == Version1 && !hasCapture:
	case m.Version == Version2 && hasCapture:
	case m.Version == Version1 || m.Version == Version2:
		return fmt.Errorf("manifest: version %s does not match capture section", m.Version)
	default:
		return fmt.Errorf("manifest: unknown version %q", m.Version)
	}
	if !validFileName(m.FileName) {
		return errors.New("manifest: invalid file_name")
	}
	if m.Size <= 0 || m.Size > MaxSize || m.ChunkSize <= 0 || m.ChunkSize > MaxChunkSize {
		return errors.New("manifest: size or chunk_size out of range")
	}
	if m.ChunkCount != (m.Size-1)/m.ChunkSize+1 {
		return errors.New("manifest: chunk_count does not match size and chunk_size")
	}
	if m.ChunkCount > MaxChunks {
		return fmt.Errorf("manifest: more than %d chunks", MaxChunks)
	}
	for name, value := range map[string]string{
		"sha256": m.SHA256, "merkle_root": m.MerkleRoot,
		"chunks_sha256": m.ChunksSHA256, "signer_fingerprint": m.SignerFingerprint,
	} {
		if err := checkHex32(value); err != nil {
			return fmt.Errorf("manifest: %s: %w", name, err)
		}
	}
	if _, err := time.Parse(time.RFC3339, m.CreatedAt); err != nil || !strings.HasSuffix(m.CreatedAt, "Z") {
		return errors.New("manifest: created_at must be UTC RFC 3339")
	}
	return nil
}

func checkHex32(s string) error {
	raw, err := hex.DecodeString(s)
	if err != nil || len(raw) != 32 || s != hex.EncodeToString(raw) {
		return errors.New("must be 64 lowercase hex characters")
	}
	return nil
}

func validFileName(name string) bool {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\:`) {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
