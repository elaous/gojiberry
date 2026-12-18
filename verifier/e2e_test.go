//go:build !(js && wasm)

package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elaous/gojiberry/e2etest"
)

const fixtureScript = "../.claude/skills/seal-fixtures/scripts/fixtures.sh"

type fixtureEntry struct {
	Name   string            `json:"name"`
	URL    string            `json:"url"`
	Method string            `json:"method"`
	Manual map[string]string `json:"manual"`
	Expect string            `json:"expect"`
	Check  string            `json:"check"`
}

type fixtureSet struct {
	Base        string         `json:"base"`
	SHA         string         `json:"sha"`
	Fingerprint string         `json:"fingerprint"`
	Discovery   []fixtureEntry `json:"discovery"`
	WrongPtr    []fixtureEntry `json:"wrong_pointer"`
	Variants    []fixtureEntry `json:"variants"`
	Big         *struct {
		URL  string `json:"url"`
		Size int64  `json:"size"`
	} `json:"big"`
}

var (
	fixtureOnce sync.Once
	fixtureData *fixtureSet
	fixtureErr  error
	fixtureOut  string
)

func TestMain(m *testing.M) {
	code := m.Run()
	if fixtureOut != "" {
		_ = exec.Command("bash", fixtureScript, "stop", fixtureOut).Run()
		_ = os.RemoveAll(fixtureOut)
	}
	os.Exit(code)
}

func fixtures(t *testing.T) *fixtureSet {
	t.Helper()
	fixtureOnce.Do(func() {
		out, err := os.MkdirTemp("", "seal-fixtures-")
		if err != nil {
			fixtureErr = err
			return
		}
		fixtureOut = out
		args := []string{fixtureScript, "all"}
		if !testing.Short() {
			args = append(args, "--big")
		}
		args = append(args, out)
		if b, err := exec.Command("bash", args...).CombinedOutput(); err != nil {
			fixtureErr = errors.Join(err, errors.New(string(b)))
			return
		}
		raw, err := os.ReadFile(filepath.Join(out, "fixtures.json"))
		if err != nil {
			fixtureErr = err
			return
		}
		fixtureData = new(fixtureSet)
		fixtureErr = json.Unmarshal(raw, fixtureData)
	})
	var ee *exec.ExitError
	if errors.As(fixtureErr, &ee) && ee.ExitCode() == 3 && os.Getenv("SEAL_FIXTURES_REQUIRED") == "" {
		t.Skipf("seal fixtures unavailable (set SEAL_SRC, install ffmpeg and python3): %v", fixtureErr)
	}
	if fixtureErr != nil {
		t.Fatalf("fixtures: %v", fixtureErr)
	}
	return fixtureData
}

func verify(t *testing.T, site *e2etest.Site, query string, limit time.Duration) (*e2etest.Tab, e2etest.State) {
	t.Helper()
	tab := site.Open(t, query)
	tab.WaitForTimeout("the verdict", `(() => { try { return JSON.parse(document.getElementById('state').textContent).phase === 'done'; } catch (e) { return false; } })()`, limit)
	return tab, tab.State()
}

func videoQuery(fx *fixtureSet, path string, extra url.Values) string {
	q := url.Values{}
	for k, v := range extra {
		q[k] = v
	}
	q.Set("v", fx.Base+path)
	return "?" + q.Encode()
}

func manualQuery(d fixtureEntry) url.Values {
	q := url.Values{}
	for k, v := range d.Manual {
		q.Set(k, v)
	}
	return q
}

func TestDiscoveryMethods(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	for _, d := range fx.Discovery {
		t.Run(d.Name, func(t *testing.T) {
			tab, st := verify(t, site, videoQuery(fx, d.URL, manualQuery(d)), e2etest.Timeout)
			if !st.Bool("ok") {
				t.Fatalf("not ok: %v", st.Get("checks"))
			}
			if got := st.Str("method"); got != d.Method {
				t.Fatalf("method = %q, want %q", got, d.Method)
			}
			tab.OK(tab.Bool(`document.querySelector('#method[data-method='+JSON.stringify(`+e2etest.J(d.Method)+`)+']') !== null || document.querySelector('[data-method="`+d.Method+`"]') !== null`), "method shown on page")
			for _, id := range []string{"discovery", "manifest", "signature", "signer", "chunks", "timestamp", "video"} {
				if st.Str("checks."+id) != "pass" {
					t.Errorf("check %s = %q", id, st.Str("checks."+id))
				}
			}
			tab.OK(tab.Bool(`document.body.textContent.includes('openssl')`), "openssl command shown")
			tab.OK(tab.Bool(`document.querySelectorAll('#results *').length > 0 && !document.querySelector('#results script')`), "results rendered as elements")
			tab.NoErrors()
		})
	}
}

func TestWrongPointerFails(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	for _, d := range fx.WrongPtr {
		t.Run(d.Name, func(t *testing.T) {
			_, st := verify(t, site, videoQuery(fx, d.URL, nil), e2etest.Timeout)
			if st.Bool("ok") {
				t.Fatalf("wrong manifest pointer verified: %v", st.Get("checks"))
			}
		})
	}
}

func TestTamperMatrix(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	for _, v := range fx.Variants {
		t.Run(v.Name, func(t *testing.T) {
			_, st := verify(t, site, videoQuery(fx, v.URL, nil), e2etest.Timeout)
			switch v.Expect {
			case "pass":
				if !st.Bool("ok") {
					t.Fatalf("expected pass: %v", st.Get("checks"))
				}
			default:
				if st.Bool("ok") {
					t.Fatalf("tampered bundle verified: %v", st.Get("checks"))
				}
				if v.Check != "" && st.Str("checks."+v.Check) != "fail" {
					t.Fatalf("check %s = %q, want fail: %v", v.Check, st.Str("checks."+v.Check), st.Get("checks"))
				}
			}
		})
	}
}

func TestExpectedFingerprint(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	path := "/store/" + fx.SHA + "/clip.mp4"
	_, st := verify(t, site, videoQuery(fx, path, url.Values{"fp": {fx.Fingerprint}}), e2etest.Timeout)
	if !st.Bool("ok") {
		t.Fatalf("matching fingerprint failed: %v", st.Get("checks"))
	}
	_, st = verify(t, site, videoQuery(fx, path, url.Values{"fp": {strings.Repeat("0", 64)}}), e2etest.Timeout)
	if st.Bool("ok") || st.Str("checks.signer") != "fail" {
		t.Fatalf("wrong fingerprint accepted: %v", st.Get("checks"))
	}
}

func TestStdlibSignatureFallback(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	path := "/store/" + fx.SHA + "/clip.mp4"
	_, st := verify(t, site, videoQuery(fx, path, url.Values{"crypto": {"stdlib"}}), e2etest.Timeout)
	if !st.Bool("ok") {
		t.Fatalf("stdlib path failed: %v", st.Get("checks"))
	}
	if !strings.Contains(strings.ToLower(st.Str("signature_impl")), "stdlib") {
		t.Fatalf("signature_impl = %q", st.Str("signature_impl"))
	}
}

func TestLargeFileBoundedMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("1 GiB fixture skipped in -short mode")
	}
	fx := fixtures(t)
	if fx.Big == nil {
		t.Fatal("fixtures built without the big file")
	}
	site := e2etest.NewSite(t)
	tab := site.OpenURL(t, "/index.html"+videoQuery(fx, fx.Big.URL, nil))
	tab.Eval(`(() => { window.__peak = 0; setInterval(() => { const m = performance.memory; if (m) window.__peak = Math.max(window.__peak, m.usedJSHeapSize); }, 50); return true; })()`, new(bool))
	tab.WaitForTimeout("the verdict", `(() => { try { return JSON.parse(document.getElementById('state').textContent).phase === 'done'; } catch (e) { return false; } })()`, 3*time.Minute)
	st := tab.State()
	if !st.Bool("ok") {
		t.Fatalf("1 GiB file did not verify: %v", st.Get("checks"))
	}
	const limit = 256 << 20
	wasm := tab.Float(`window.__wasmMemory.buffer.byteLength`)
	peak := tab.Float(`window.__peak`)
	t.Logf("wasm memory %.0f MiB, peak JS heap %.0f MiB, file %d MiB", wasm/(1<<20), peak/(1<<20), fx.Big.Size>>20)
	if wasm > limit {
		t.Errorf("wasm memory %.0f MiB exceeds %d MiB", wasm/(1<<20), limit>>20)
	}
	if peak > limit {
		t.Errorf("peak JS heap %.0f MiB exceeds %d MiB", peak/(1<<20), limit>>20)
	}
}

func TestAccessibility(t *testing.T) {
	fx := fixtures(t)
	site := e2etest.NewSite(t)
	tab, _ := verify(t, site, videoQuery(fx, "/store/"+fx.SHA+"/clip.mp4", nil), e2etest.Timeout)
	for _, v := range tab.Axe("body") {
		t.Error(v.String())
	}
}
