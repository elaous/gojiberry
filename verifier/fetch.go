//go:build js && wasm

package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"syscall/js"

	"github.com/elaous/gojiberry/sealverify"
)

type jsError struct{ name, message string }

func (e jsError) Error() string { return e.name + ": " + e.message }

func (e jsError) Is(target error) bool {
	switch target {
	case sealverify.ErrNotFound:
		return e.name == "NotFound"
	case sealverify.ErrTooLarge:
		return e.name == "TooLarge"
	}
	return false
}

func toJSError(v js.Value) error {
	if v.Type() != js.TypeObject {
		return errors.New(v.String())
	}
	return jsError{name: v.Get("name").String(), message: v.Get("message").String()}
}

func await(ctx context.Context, promise js.Value) (js.Value, error) {
	type outcome struct {
		value js.Value
		err   error
	}
	done := make(chan outcome, 1)
	onOK := js.FuncOf(func(_ js.Value, args []js.Value) any { done <- outcome{value: args[0]}; return nil })
	onErr := js.FuncOf(func(_ js.Value, args []js.Value) any { done <- outcome{err: toJSError(args[0])}; return nil })
	promise.Call("then", onOK, onErr)
	select {
	case o := <-done:
		onOK.Release()
		onErr.Release()
		return o.value, o.err
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	}
}

func bytesToJS(b []byte) js.Value {
	u := js.Global().Get("Uint8Array").New(len(b))
	js.CopyBytesToJS(u, b)
	return u
}

type browserFetcher struct{ signal js.Value }

func (f browserFetcher) helpers() js.Value { return js.Global().Get("sealFetch") }

func (f browserFetcher) Head(ctx context.Context, url string) (sealverify.Response, error) {
	v, err := await(ctx, f.helpers().Call("head", url, f.signal))
	if err != nil {
		return sealverify.Response{}, err
	}
	headers := map[string]string{}
	h := v.Get("headers")
	keys := js.Global().Get("Object").Call("keys", h)
	for i := 0; i < keys.Length(); i++ {
		k := keys.Index(i).String()
		headers[k] = h.Get(k).String()
	}
	return sealverify.Response{Header: headers}, nil
}

func (f browserFetcher) Get(ctx context.Context, url string, limit int64) ([]byte, error) {
	v, err := await(ctx, f.helpers().Call("get", url, limit, f.signal))
	if err != nil {
		return nil, err
	}
	out := make([]byte, v.Get("length").Int())
	js.CopyBytesToGo(out, v)
	return out, nil
}

func (f browserFetcher) Range(ctx context.Context, url string, off int64, buf []byte) (int, int64, error) {
	v, err := await(ctx, f.helpers().Call("range", url, off, off+int64(len(buf))-1, f.signal))
	if err != nil {
		return 0, 0, err
	}
	data := v.Get("data")
	if data.Get("length").Int() > len(buf) {
		return 0, 0, errors.New("the server sent more bytes than requested")
	}
	return js.CopyBytesToGo(buf, data), int64(v.Get("total").Int()), nil
}

// webCryptoChecker uses WebCrypto Ed25519 and falls back to the standard library when unsupported.
type webCryptoChecker struct{ forceStdlib bool }

func (c webCryptoChecker) VerifyEd25519(ctx context.Context, pub ed25519.PublicKey, msg, sig []byte) (bool, string, error) {
	fallback := func(reason string) (bool, string, error) {
		ok, _, err := sealverify.StdlibChecker{}.VerifyEd25519(ctx, pub, msg, sig)
		return ok, "stdlib (" + reason + ")", err
	}
	subtle := js.Global().Get("crypto").Get("subtle")
	if c.forceStdlib {
		return fallback("forced")
	}
	if subtle.IsUndefined() || subtle.IsNull() {
		return fallback("no WebCrypto")
	}
	key, err := await(ctx, subtle.Call("importKey", "raw", bytesToJS(pub), map[string]any{"name": "Ed25519"}, false, []any{"verify"}))
	if err != nil {
		var je jsError
		if errors.As(err, &je) && (je.name == "NotSupportedError" || je.name == "TypeError" || je.name == "SyntaxError") {
			return fallback("WebCrypto lacks Ed25519")
		}
		return false, "webcrypto", err
	}
	res, err := await(ctx, subtle.Call("verify", "Ed25519", key, bytesToJS(sig), bytesToJS(msg)))
	if err != nil {
		return false, "webcrypto", err
	}
	return res.Bool(), "webcrypto", nil
}
