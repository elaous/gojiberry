package sealverify

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"strings"
)

const signaturePrefix = "evidencelock-v1\n"

func SignedMessage(manifest []byte) []byte {
	return append([]byte(signaturePrefix), manifest...)
}

func Fingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

// ParsePublicKey accepts exactly one Ed25519 PUBLIC KEY block.
func ParsePublicKey(raw []byte) (ed25519.PublicKey, error) {
	block, rest := pem.Decode(raw)
	if block == nil || block.Type != "PUBLIC KEY" || len(block.Headers) != 0 {
		return nil, errors.New("public key: no PUBLIC KEY block")
	}
	if strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("public key: trailing data")
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, errors.New("public key: " + err.Error())
	}
	key, ok := parsed.(ed25519.PublicKey)
	if !ok {
		return nil, errors.New("public key: not an Ed25519 key")
	}
	return key, nil
}

// SignatureChecker returns the name of the implementation that decided.
type SignatureChecker interface {
	VerifyEd25519(ctx context.Context, pub ed25519.PublicKey, msg, sig []byte) (ok bool, impl string, err error)
}

type StdlibChecker struct{}

func (StdlibChecker) VerifyEd25519(_ context.Context, pub ed25519.PublicKey, msg, sig []byte) (bool, string, error) {
	if len(pub) != ed25519.PublicKeySize || len(sig) != ed25519.SignatureSize {
		return false, "stdlib", nil
	}
	return ed25519.Verify(pub, msg, sig), "stdlib", nil
}
