package sealverify

import (
	"encoding/asn1"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	oidSHA256    = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSignedDat = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	oidTSTInfo   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}
)

type Timestamp struct {
	Status        int
	HashAlgorithm string
	Imprint       []byte
	GenTime       time.Time
}

type tsStatusInfo struct {
	Status       int
	StatusString []asn1.RawValue `asn1:"optional"`
	FailInfo     asn1.BitString  `asn1:"optional"`
}

type tsResp struct {
	Status tsStatusInfo
	Token  asn1.RawValue `asn1:"optional"`
}

type tsContentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"explicit,tag:0"`
}

type tsSignedData struct {
	Version    int
	DigestAlgs asn1.RawValue
	Encap      tsContentInfo
}

type tsAlgorithm struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type tsImprint struct {
	Alg    tsAlgorithm
	Digest []byte
}

type tsTSTInfo struct {
	Version int
	Policy  asn1.ObjectIdentifier
	Imprint tsImprint
	Serial  asn1.RawValue
	GenTime asn1.RawValue
}

// ParseTimestamp reads status, imprint and genTime; the CMS signature is not checked.
func ParseTimestamp(der []byte) (*Timestamp, error) {
	var resp tsResp
	if rest, err := asn1.Unmarshal(der, &resp); err != nil {
		return nil, fmt.Errorf("timestamp: %w", err)
	} else if len(rest) != 0 {
		return nil, errors.New("timestamp: trailing data")
	}
	if resp.Status.Status != 0 && resp.Status.Status != 1 {
		return nil, fmt.Errorf("timestamp: status %d is not granted", resp.Status.Status)
	}
	if len(resp.Token.FullBytes) == 0 {
		return nil, errors.New("timestamp: no token")
	}
	var token tsContentInfo
	if _, err := asn1.Unmarshal(resp.Token.FullBytes, &token); err != nil || !token.Type.Equal(oidSignedDat) {
		return nil, errors.New("timestamp: token is not SignedData")
	}
	var signed tsSignedData
	if _, err := asn1.Unmarshal(token.Content.Bytes, &signed); err != nil || !signed.Encap.Type.Equal(oidTSTInfo) {
		return nil, errors.New("timestamp: token does not carry TSTInfo")
	}
	var octets []byte
	if rest, err := asn1.Unmarshal(signed.Encap.Content.Bytes, &octets); err != nil || len(rest) != 0 {
		return nil, errors.New("timestamp: TSTInfo is not an octet string")
	}
	var info tsTSTInfo
	if _, err := asn1.Unmarshal(octets, &info); err != nil {
		return nil, fmt.Errorf("timestamp: TSTInfo: %w", err)
	}
	if !info.Imprint.Alg.Algorithm.Equal(oidSHA256) || len(info.Imprint.Digest) != 32 {
		return nil, errors.New("timestamp: imprint is not SHA-256")
	}
	gen, err := parseGenTime(info.GenTime)
	if err != nil {
		return nil, err
	}
	return &Timestamp{Status: resp.Status.Status, HashAlgorithm: "sha256", Imprint: info.Imprint.Digest, GenTime: gen}, nil
}

func parseGenTime(v asn1.RawValue) (time.Time, error) {
	if v.Class != asn1.ClassUniversal || v.Tag != asn1.TagGeneralizedTime {
		return time.Time{}, errors.New("timestamp: genTime is not GeneralizedTime")
	}
	s := string(v.Bytes)
	if !strings.HasSuffix(s, "Z") {
		return time.Time{}, errors.New("timestamp: genTime is not UTC")
	}
	t, err := time.Parse("20060102150405.999999999Z", s)
	if err != nil {
		return time.Time{}, errors.New("timestamp: bad genTime")
	}
	return t.UTC(), nil
}
