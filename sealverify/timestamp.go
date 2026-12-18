package sealverify

import (
	"encoding/asn1"
	"errors"
	"fmt"
	"time"
)

var (
	sha256OID     = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	signedDataOID = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 7, 2}
	tstInfoOID    = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}
)

type Timestamp struct {
	Status        int
	HashAlgorithm string
	Imprint       []byte
	GenTime       time.Time
}

// ParseTimestamp ignores the CMS signature.
func ParseTimestamp(der []byte) (*Timestamp, error) {
	top, err := single(der)
	if err != nil {
		return nil, err
	}
	resp, err := sequence(top, 1)
	if err != nil {
		return nil, fmt.Errorf("timestamp response: %w", err)
	}
	statusInfo, err := sequence(resp[0], 1)
	if err != nil {
		return nil, fmt.Errorf("timestamp status: %w", err)
	}
	status, err := integer(statusInfo[0])
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, fmt.Errorf("timestamp: status %d is not granted", status)
	}
	if len(resp) != 2 {
		return nil, errors.New("timestamp: no token")
	}
	signed, err := unwrapContent(resp[1], signedDataOID)
	if err != nil {
		return nil, fmt.Errorf("timestamp token: %w", err)
	}
	signedFields, err := sequence(signed, 3)
	if err != nil {
		return nil, fmt.Errorf("timestamp SignedData: %w", err)
	}
	eContent, err := unwrapContent(signedFields[2], tstInfoOID)
	if err != nil {
		return nil, fmt.Errorf("timestamp content: %w", err)
	}
	if eContent.Class != asn1.ClassUniversal || eContent.Tag != asn1.TagOctetString || eContent.IsCompound {
		return nil, errors.New("timestamp: TSTInfo is not an octet string")
	}
	infoTop, err := single(eContent.Bytes)
	if err != nil {
		return nil, fmt.Errorf("timestamp TSTInfo: %w", err)
	}
	info, err := sequence(infoTop, 5)
	if err != nil {
		return nil, fmt.Errorf("timestamp TSTInfo: %w", err)
	}
	if version, err := integer(info[0]); err != nil || version != 1 {
		return nil, errors.New("timestamp: TSTInfo version is not 1")
	}
	imprint, err := sequence(info[2], 2)
	if err != nil || len(imprint) != 2 {
		return nil, errors.New("timestamp: bad message imprint")
	}
	alg, err := sequence(imprint[0], 1)
	if err != nil {
		return nil, errors.New("timestamp: bad imprint algorithm")
	}
	var oid asn1.ObjectIdentifier
	if rest, err := asn1.Unmarshal(alg[0].FullBytes, &oid); err != nil || len(rest) != 0 || !oid.Equal(sha256OID) {
		return nil, errors.New("timestamp: imprint algorithm is not SHA-256")
	}
	if imprint[1].Class != asn1.ClassUniversal || imprint[1].Tag != asn1.TagOctetString || len(imprint[1].Bytes) != 32 {
		return nil, errors.New("timestamp: imprint is not 32 bytes")
	}
	gen, err := generalizedTime(info[4])
	if err != nil {
		return nil, err
	}
	return &Timestamp{Status: status, HashAlgorithm: "sha256", Imprint: imprint[1].Bytes, GenTime: gen}, nil
}

func single(der []byte) (asn1.RawValue, error) {
	var rv asn1.RawValue
	rest, err := asn1.Unmarshal(der, &rv)
	if err != nil {
		return rv, err
	}
	if len(rest) != 0 {
		return rv, errors.New("trailing data")
	}
	return rv, nil
}

// sequence returns the elements of a universal SEQUENCE.
func sequence(rv asn1.RawValue, atLeast int) ([]asn1.RawValue, error) {
	if rv.Class != asn1.ClassUniversal || rv.Tag != asn1.TagSequence {
		return nil, errors.New("expected a SEQUENCE")
	}
	return children(rv, atLeast)
}

// children returns the elements of a constructed value.
func children(rv asn1.RawValue, atLeast int) ([]asn1.RawValue, error) {
	if !rv.IsCompound {
		return nil, errors.New("expected a constructed value")
	}
	var out []asn1.RawValue
	for rest := rv.Bytes; len(rest) > 0; {
		var item asn1.RawValue
		var err error
		if rest, err = asn1.Unmarshal(rest, &item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if len(out) < atLeast {
		return nil, fmt.Errorf("expected at least %d elements, found %d", atLeast, len(out))
	}
	return out, nil
}

func integer(rv asn1.RawValue) (int, error) {
	var n int
	if rest, err := asn1.Unmarshal(rv.FullBytes, &n); err != nil || len(rest) != 0 {
		return 0, errors.New("expected an integer")
	}
	return n, nil
}

// unwrapContent returns the value inside { OID, [0] value }.
func unwrapContent(rv asn1.RawValue, want asn1.ObjectIdentifier) (asn1.RawValue, error) {
	parts, err := sequence(rv, 2)
	if err != nil || len(parts) != 2 {
		return asn1.RawValue{}, errors.New("expected { OID, [0] content }")
	}
	var oid asn1.ObjectIdentifier
	if rest, err := asn1.Unmarshal(parts[0].FullBytes, &oid); err != nil || len(rest) != 0 || !oid.Equal(want) {
		return asn1.RawValue{}, fmt.Errorf("unexpected content type %v", oid)
	}
	if parts[1].Class != asn1.ClassContextSpecific || parts[1].Tag != 0 {
		return asn1.RawValue{}, errors.New("missing [0] wrapper")
	}
	inner, err := children(parts[1], 1)
	if err != nil || len(inner) != 1 {
		return asn1.RawValue{}, errors.New("[0] wrapper must hold one value")
	}
	return inner[0], nil
}

// generalizedTime requires DER form: no trailing fraction zero.
func generalizedTime(rv asn1.RawValue) (time.Time, error) {
	if rv.Class != asn1.ClassUniversal || rv.Tag != asn1.TagGeneralizedTime {
		return time.Time{}, errors.New("timestamp: genTime has the wrong type")
	}
	s := string(rv.Bytes)
	bad := errors.New("timestamp: malformed genTime")
	if len(s) < 15 || s[len(s)-1] != 'Z' {
		return time.Time{}, bad
	}
	body := s[:len(s)-1]
	if len(body) > 14 {
		frac := body[14:]
		if frac[0] != '.' || len(frac) < 2 || frac[len(frac)-1] == '0' {
			return time.Time{}, bad
		}
		body = body[:14]
		for _, c := range frac[1:] {
			if c < '0' || c > '9' {
				return time.Time{}, bad
			}
		}
		t, err := time.Parse("20060102150405.999999999", body+frac)
		if err != nil {
			return time.Time{}, bad
		}
		return t.UTC(), nil
	}
	t, err := time.Parse("20060102150405", body)
	if err != nil {
		return time.Time{}, bad
	}
	return t.UTC(), nil
}
