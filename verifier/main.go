//go:build js && wasm

package main

import (
	"context"
	"encoding/json"
	"syscall/js"

	"github.com/elaous/gojiberry/i18n"
	"github.com/elaous/gojiberry/sealverify"
	"github.com/elaous/gojiberry/verifier/ui"
)

var (
	global   = js.Global()
	document = global.Get("document")
)

type pageState struct {
	Phase     string            `json:"phase"`
	OK        bool              `json:"ok"`
	Method    string            `json:"method"`
	VideoURL  string            `json:"video_url"`
	Layers    map[string]string `json:"layers"`
	Checks    map[string]string `json:"checks"`
	Codes     map[string]string `json:"codes"`
	Signature string            `json:"signature_impl"`
	Error     string            `json:"error,omitempty"`
}

type app struct {
	lang        string
	cancel      context.CancelFunc
	forceStdlib bool
}

func el(tag string, attrs map[string]string, text string, kids ...js.Value) js.Value {
	e := document.Call("createElement", tag)
	for k, v := range attrs {
		e.Call("setAttribute", k, v)
	}
	if text != "" {
		e.Set("textContent", text)
	}
	for _, k := range kids {
		e.Call("appendChild", k)
	}
	return e
}

func byID(id string) js.Value { return document.Call("getElementById", id) }

func (a *app) t(key string, args ...any) string { return ui.Text(a.lang, key, args...) }

func pickLang() string {
	var preferred []string
	langs := global.Get("navigator").Get("languages")
	for i := 0; i < langs.Length(); i++ {
		preferred = append(preferred, langs.Index(i).String())
	}
	return i18n.Match(preferred, ui.Catalog.Languages(), "en")
}

func (a *app) setState(s pageState) {
	raw, _ := json.Marshal(s)
	byID("state").Set("textContent", string(raw))
}

func (a *app) field(id, labelKey, value string) js.Value {
	input := el("input", map[string]string{"id": id, "name": id, "type": "text", "autocomplete": "off", "spellcheck": "false"}, "")
	input.Set("value", value)
	return el("p", nil, "", el("label", map[string]string{"for": id}, a.t(labelKey)), input)
}

func (a *app) buildForm(q js.Value) {
	root := byID("app")
	root.Call("replaceChildren")
	document.Set("title", a.t("title"))
	document.Get("documentElement").Call("setAttribute", "lang", a.lang)
	param := func(k string) string {
		if !q.Call("has", k).Bool() {
			return ""
		}
		return q.Call("get", k).String()
	}
	manualOpen := map[string]string{}
	for _, k := range []string{"manifest", "signature", "timestamp", "pubkey", "chunks"} {
		if param(k) != "" {
			manualOpen["open"] = ""
		}
	}
	details := el("details", manualOpen, "", el("summary", nil, a.t("manual.summary")))
	for _, k := range []string{"manifest", "signature", "timestamp", "pubkey", "chunks"} {
		details.Call("appendChild", a.field("manual-"+k, "manual."+k, param(k)))
	}
	fp := a.field("fp", "fp.label", param("fp"))
	fp.Call("appendChild", el("small", map[string]string{"id": "fp-hint"}, a.t("fp.hint")))
	form := el("form", map[string]string{"id": "verify-form", "novalidate": ""}, "",
		a.field("video-url", "video.label", param("v")),
		details, fp,
		el("button", map[string]string{"type": "submit", "id": "verify-button"}, a.t("verify")))
	if param("fp") != "" {
		fp.Call("appendChild", el("p", map[string]string{"id": "fp-warning", "role": "note"}, a.t("fp.fromLink")))
	}
	form.Call("addEventListener", "submit", js.FuncOf(func(_ js.Value, args []js.Value) any {
		args[0].Call("preventDefault")
		go a.run()
		return nil
	}))
	root.Call("appendChild", el("h1", nil, a.t("title")))
	root.Call("appendChild", el("p", map[string]string{"id": "intro"}, a.t("intro")))
	root.Call("appendChild", form)
	root.Call("appendChild", el("p", map[string]string{"id": "status", "role": "status"}, ""))
	root.Call("appendChild", el("progress", map[string]string{"id": "progress", "hidden": "", "value": "0", "max": "1"}, ""))
	root.Call("appendChild", el("section", map[string]string{"id": "results", "aria-live": "polite"}, ""))
	root.Call("appendChild", el("p", map[string]string{"id": "limits"}, a.t("limits")))
}

func inputValue(id string) string { return byID(id).Get("value").String() }

func (a *app) run() {
	if a.cancel != nil {
		a.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	controller := global.Get("AbortController").New()
	go func() {
		<-ctx.Done()
		controller.Call("abort")
	}()
	video := inputValue("video-url")
	manual := sealverify.Pointers{
		Manifest: inputValue("manual-manifest"), Signature: inputValue("manual-signature"), Timestamp: inputValue("manual-timestamp"),
		Pubkey: inputValue("manual-pubkey"), Chunks: inputValue("manual-chunks"),
	}
	fp := inputValue("fp")
	byID("results").Call("replaceChildren")
	byID("status").Set("textContent", a.t("running"))
	bar := byID("progress")
	bar.Call("removeAttribute", "hidden")
	a.setState(pageState{Phase: "running"})
	opts := sealverify.Options{
		Manual: manual, ExpectedFingerprint: fp, Checker: webCryptoChecker{forceStdlib: a.forceStdlib},
		Progress: func(done, total int64) {
			bar.Set("max", total)
			bar.Set("value", done)
			byID("status").Set("textContent", a.t("progress", ui.HumanBytes(done), ui.HumanBytes(total)))
		},
	}
	report := sealverify.Verify(ctx, browserFetcher{signal: controller.Get("signal")}, video, opts)
	if ctx.Err() != nil {
		return
	}
	bar.Call("setAttribute", "hidden", "")
	byID("status").Set("textContent", "")
	a.render(report)
	a.updateLink(video, manual, fp)
	a.setState(a.stateOf(report))
}

func (a *app) stateOf(r *sealverify.Report) pageState {
	s := pageState{Phase: "done", OK: r.OK, VideoURL: r.VideoURL, Layers: map[string]string{}, Checks: map[string]string{}, Codes: map[string]string{}}
	if r.Discovery != nil {
		s.Method = r.Discovery.Method
	}
	for _, l := range r.Layers {
		s.Layers[l.ID] = string(l.Status)
	}
	for _, c := range r.Checks {
		s.Checks[c.ID] = string(c.Status)
		s.Codes[c.ID] = c.Code
		for _, v := range c.Values {
			if c.ID == "signature" && v.Name == "implementation" {
				s.Signature = v.Value
			}
		}
	}
	return s
}

func (a *app) updateLink(video string, manual sealverify.Pointers, fp string) {
	q := global.Get("URLSearchParams").New()
	q.Call("set", "v", video)
	for k, v := range map[string]string{"manifest": manual.Manifest, "signature": manual.Signature, "timestamp": manual.Timestamp, "pubkey": manual.Pubkey, "chunks": manual.Chunks, "fp": fp} {
		if v != "" {
			q.Call("set", k, v)
		}
	}
	loc := global.Get("location")
	href := loc.Get("origin").String() + loc.Get("pathname").String() + "?" + q.Call("toString").String()
	global.Get("history").Call("replaceState", js.Null(), "", href)
}

func (a *app) render(r *sealverify.Report) {
	results := byID("results")
	verdictKey, verdictVal := "verdict.fail", "false"
	if r.OK {
		verdictKey, verdictVal = "verdict.ok", "true"
	}
	results.Call("appendChild", el("p", map[string]string{"id": "verdict", "data-ok": verdictVal}, a.t(verdictKey)))
	results.Call("appendChild", el("p", map[string]string{"id": "fp-caution"}, a.t("fp.caution")))

	layers := el("ul", map[string]string{"id": "layers"}, "")
	for _, l := range r.Layers {
		layers.Call("appendChild", a.layerItem(r, l))
	}
	results.Call("appendChild", layers)

	if r.Discovery != nil && r.Discovery.Method != "" {
		results.Call("appendChild", el("p", map[string]string{"id": "method", "data-method": r.Discovery.Method}, a.t("method")+": "+r.Discovery.Method))
	}
	for _, c := range r.Checks {
		results.Call("appendChild", a.checkItem(c))
	}
	a.renderTimestampNote(results, r)
	a.renderPlayback(results, r)
	results.Call("appendChild", el("p", nil, a.t("share")+": ", el("output", map[string]string{"id": "share-link"}, global.Get("location").Get("href").String())))
}

func (a *app) layerItem(r *sealverify.Report, l sealverify.Layer) js.Value {
	label := a.t("layer." + l.ID)
	if l.ID == "sealed" && l.Status == sealverify.StatusPass {
		for _, c := range r.Checks {
			if c.ID == "timestamp" {
				for _, v := range c.Values {
					if v.Name == "gen_time" {
						label = a.t("layer.sealedAt", v.Value)
					}
				}
			}
		}
	}
	item := el("li", map[string]string{"class": "layer", "data-id": l.ID, "data-status": string(l.Status)}, "",
		el("strong", nil, label+" — "), el("span", map[string]string{"class": "status"}, a.t("status."+string(l.Status))))
	if l.ID == "capture" {
		item.Call("appendChild", el("small", nil, " "+a.t("layer.captureNote")))
	}
	return item
}

func (a *app) checkItem(c sealverify.Check) js.Value {
	values := el("dl", map[string]string{"class": "values"}, "")
	for _, v := range c.Values {
		values.Call("appendChild", el("dt", nil, v.Name))
		values.Call("appendChild", el("dd", nil, v.Value))
	}
	return el("article", map[string]string{"class": "check", "data-id": c.ID, "data-status": string(c.Status), "data-code": c.Code}, "",
		el("h2", nil, a.t("check."+c.ID)+" ", el("span", map[string]string{"class": "status"}, a.t("status."+string(c.Status)))),
		el("p", map[string]string{"class": "msg"}, a.t("code."+c.Code)),
		values)
}

func (a *app) renderTimestampNote(results js.Value, r *sealverify.Report) {
	box := el("section", map[string]string{"id": "tsa-note"}, "", el("p", nil, a.t("tsa.note")))
	if r.Discovery != nil && r.Discovery.Pointers.Signature != "" && r.Discovery.Pointers.Timestamp != "" {
		box.Call("appendChild", el("pre", map[string]string{"id": "openssl", "tabindex": "0"}, ui.OpensslCommands(r.Discovery.Pointers.Signature, r.Discovery.Pointers.Timestamp)))
	}
	results.Call("appendChild", box)
}

func (a *app) renderPlayback(results js.Value, r *sealverify.Report) {
	if r.Layer("sealed").Status != sealverify.StatusPass || r.ContentType == "" {
		return
	}
	player := el("video", map[string]string{"id": "player", "controls": "", "preload": "none"}, "")
	if player.Call("canPlayType", r.ContentType).String() == "" {
		return
	}
	player.Call("setAttribute", "src", r.VideoURL)
	results.Call("appendChild", el("section", map[string]string{"id": "playback"}, "", player, el("p", nil, a.t("playback.note"))))
}

func main() {
	a := &app{lang: pickLang()}
	q := global.Get("URLSearchParams").New(global.Get("location").Get("search"))
	a.forceStdlib = q.Call("get", "crypto").String() == "stdlib"
	a.buildForm(q)
	a.setState(pageState{Phase: "idle"})
	if q.Call("has", "v").Bool() && q.Call("get", "v").String() != "" {
		go a.run()
	}
	select {}
}
