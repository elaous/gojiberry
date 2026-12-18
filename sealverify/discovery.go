package sealverify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	MethodHeaders = "metadata-headers"
	MethodSibling = "sibling-manifest"
	MethodSidecar = "sidecar"
	MethodManual  = "manual"
	MethodFolder  = "bundle-folder"

	maxManifestBytes = 1 << 20
	maxSidecarBytes  = 64 << 10
)

var (
	ErrNotFound = errors.New("not found")
	ErrTooLarge = errors.New("response too large")
)

type Response struct {
	Header map[string]string
}

// Fetcher reads only; header names are lower case.
type Fetcher interface {
	Head(ctx context.Context, url string) (Response, error)
	Get(ctx context.Context, url string, limit int64) ([]byte, error)
	Range(ctx context.Context, url string, off int64, buf []byte) (n int, total int64, err error)
}

type Pointers struct {
	Manifest, Signature, Timestamp, Pubkey, Chunks, Version string
}

type Attempt struct {
	Method, Outcome, Detail string
}

type Discovery struct {
	Method   string
	Pointers Pointers
	Attempts []Attempt
}

var sidecarKeys = []string{"evidence-manifest", "evidence-signature", "evidence-timestamp", "evidence-pubkey", "evidence-chunks", "evidence-version"}

func parseHTTPURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || strings.ContainsAny(raw, " \t\r\n") {
		return nil, fmt.Errorf("%q is not an absolute http(s) URL without credentials", raw)
	}
	return u, nil
}

func resolve(base *url.URL, ref string) (string, error) {
	r, err := url.Parse(ref)
	if err != nil {
		return "", err
	}
	abs := base.ResolveReference(r)
	if _, err := parseHTTPURL(abs.String()); err != nil {
		return "", err
	}
	if base.Scheme == "https" && abs.Scheme != "https" {
		return "", fmt.Errorf("%q downgrades an https video to %s", abs.String(), abs.Scheme)
	}
	return abs.String(), nil
}

func withEscapedPath(u *url.URL, escaped string) *url.URL {
	out := *u
	out.RawQuery, out.Fragment, out.RawFragment = "", "", ""
	out.Path, _ = url.PathUnescape(escaped)
	out.RawPath = escaped
	return &out
}

func resolvePointers(base *url.URL, p Pointers) (Pointers, error) {
	var out Pointers
	out.Version = p.Version
	for _, f := range []struct {
		in  string
		out *string
	}{{p.Manifest, &out.Manifest}, {p.Signature, &out.Signature}, {p.Timestamp, &out.Timestamp}, {p.Pubkey, &out.Pubkey}, {p.Chunks, &out.Chunks}} {
		if f.in == "" {
			return Pointers{}, errors.New("a pointer is missing")
		}
		abs, err := resolve(base, f.in)
		if err != nil {
			return Pointers{}, err
		}
		*f.out = abs
	}
	return out, nil
}

func siblingPointers(dir *url.URL) Pointers {
	name := func(n string) string { return withEscapedPath(dir, dir.EscapedPath()+n).String() }
	return Pointers{Manifest: name("manifest.json"), Signature: name("manifest.sig"), Timestamp: name("manifest.tsr"), Pubkey: name("signer.pub.pem"), Chunks: name("chunks.bin")}
}

func directoryOf(u *url.URL) *url.URL {
	ep := u.EscapedPath()
	return withEscapedPath(u, ep[:strings.LastIndex(ep, "/")+1])
}

// Discover tries headers, sibling manifest, sidecar, then manual pointers.
func Discover(ctx context.Context, f Fetcher, videoURL string, manual Pointers) (*Discovery, error) {
	video, err := parseHTTPURL(videoURL)
	if err != nil {
		return nil, err
	}
	d := &Discovery{}
	if strings.HasSuffix(video.Path, "/") {
		d.Method, d.Pointers = MethodFolder, siblingPointers(directoryOf(video))
		d.Attempts = []Attempt{{MethodFolder, "used", ""}}
		return d, nil
	}
	note := func(method, outcome, detail string) {
		d.Attempts = append(d.Attempts, Attempt{method, outcome, detail})
	}
	use := func(method string, p Pointers) (*Discovery, error) {
		d.Method, d.Pointers = method, p
		note(method, "used", "")
		return d, nil
	}

	if p, err := fromHeaders(ctx, f, video); err == nil {
		return use(MethodHeaders, p)
	} else {
		note(MethodHeaders, outcomeFor(err), err.Error())
	}
	dir := directoryOf(video)
	sibling := siblingPointers(dir)
	if probe, err := f.Get(ctx, sibling.Manifest, maxManifestBytes); err != nil {
		note(MethodSibling, outcomeFor(err), err.Error())
	} else if _, err := ParseManifest(probe); err != nil {
		note(MethodSibling, "invalid", err.Error())
	} else {
		return use(MethodSibling, sibling)
	}
	if p, err := fromSidecar(ctx, f, video); err == nil {
		return use(MethodSidecar, p)
	} else {
		note(MethodSidecar, outcomeFor(err), err.Error())
	}
	if manual != (Pointers{}) {
		if p, err := resolvePointers(video, manual); err == nil {
			p.Version = manual.Version
			return use(MethodManual, p)
		} else {
			note(MethodManual, "invalid", err.Error())
		}
	}
	return d, errors.New("no bundle found for this video")
}

func outcomeFor(err error) string {
	if errors.Is(err, ErrNotFound) {
		return "not-found"
	}
	return "invalid"
}

func fromHeaders(ctx context.Context, f Fetcher, video *url.URL) (Pointers, error) {
	resp, err := f.Head(ctx, video.String())
	if err != nil {
		return Pointers{}, err
	}
	get := func(k string) string { return resp.Header["x-amz-meta-"+k] }
	p := Pointers{Manifest: get("evidence-manifest"), Signature: get("evidence-signature"), Timestamp: get("evidence-timestamp"), Pubkey: get("evidence-pubkey"), Chunks: get("evidence-chunks"), Version: get("evidence-version")}
	if p.Manifest == "" && p.Signature == "" && p.Chunks == "" {
		return Pointers{}, ErrNotFound
	}
	return resolvePointers(video, p)
}

func fromSidecar(ctx context.Context, f Fetcher, video *url.URL) (Pointers, error) {
	side := withEscapedPath(video, video.EscapedPath()+".evidence.json")
	raw, err := f.Get(ctx, side.String(), maxSidecarBytes)
	if err != nil {
		return Pointers{}, err
	}
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil {
		return Pointers{}, errors.New("sidecar is not a JSON object of strings")
	}
	if len(fields) != len(sidecarKeys) {
		return Pointers{}, errors.New("sidecar must hold exactly the six evidence-* fields")
	}
	for _, k := range sidecarKeys {
		if _, ok := fields[k]; !ok {
			return Pointers{}, errors.New("sidecar lacks " + k)
		}
	}
	p, err := resolvePointers(side, Pointers{Manifest: fields["evidence-manifest"], Signature: fields["evidence-signature"], Timestamp: fields["evidence-timestamp"], Pubkey: fields["evidence-pubkey"], Chunks: fields["evidence-chunks"]})
	p.Version = fields["evidence-version"]
	return p, err
}
