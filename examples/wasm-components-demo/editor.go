//go:build js && wasm

package main

import (
	"context"
	"slices"
	"strconv"

	"github.com/elaous/gojiberry/canvas"
	"github.com/elaous/gojiberry/components"
	"github.com/elaous/gojiberry/fonts"
	"github.com/elaous/gojiberry/tokens"
	"github.com/elaous/xango"
)

type editorState struct {
	fonts         []fonts.Font
	last          string
	symbolQuery   string
	symbolCat     string
	fontOpen      bool
	fontQuery     string
	fontSelected  string
	format        canvas.Format
	themeSet      tokens.Set
	keymap        canvas.Keymap
	keyQuery      string
	recording     canvas.Command
	find, replace string
	matchCase     bool
	wholeWord     bool
	regex         bool
	spellOn       bool
	gate          string
	console       []components.ConsoleLine
	consoleInput  string
	fidelity      string
	page          components.PageSetup
	captionTrack  string
	caption       components.CaptionDraft
	suggestOpen   bool
}

func newEditorState() editorState {
	list, _ := fonts.WebSafe().Fonts(context.Background())
	return editorState{
		fonts:    list,
		themeSet: tokens.Default(),
		keymap:   canvas.DefaultKeymap(),
		spellOn:  true,
		gate:     "warn",
		console:  []components.ConsoleLine{{Text: "help", Kind: "in"}, {Text: "Type a command.", Kind: "out"}},
		fidelity: "pdf",
		page:     components.PageSetup{Paper: "a4", Margins: [4]float64{72, 72, 72, 72}},
	}
}

func editorDemos(st *state, render func()) []xango.Node {
	e := &st.editor
	note := func(v string) { e.last = v; render() }
	act := func(v string) func() { return func() { note(v) } }

	fontProps := components.FontSelectorProps{
		Fonts:        e.fonts,
		Selected:     e.fontSelected,
		Query:        e.fontQuery,
		Placeholder:  "Choose a font",
		Open:         e.fontOpen,
		OnToggleOpen: func(open bool) { e.fontOpen = open; render() },
		OnQuery:      func(q string) { e.fontQuery = q; render() },
		OnSelect:     func(f fonts.Font) { e.fontSelected = f.Family; e.fontOpen = false; render() },
	}
	commands := []canvas.CommandInfo{
		{Name: canvas.CmdBold, Title: "Bold", Feature: "text"},
		{Name: canvas.CmdItalic, Title: "Italic", Feature: "text"},
		{Name: canvas.CmdSelectAll, Title: "Select all", Feature: "text"},
	}

	suggestions := xango.Frag()
	if e.suggestOpen {
		suggestions = components.Suggestions(components.SuggestionsProps{
			ID:     "demo-suggest",
			State:  components.SuggestState{Words: []string{"hello", "help", "helm"}, Open: true, Numbers: true},
			X:      8,
			Y:      48,
			OnPick: func(i int) { e.suggestOpen = false; note("picked word " + strconv.Itoa(i+1)) },
		})
	}

	return []xango.Node{
		group("Editing"),
		result("editor-result", "last="+e.last),
		demo("SymbolPicker",
			components.SymbolPicker(components.SymbolPickerProps{
				Query:      e.symbolQuery,
				Category:   e.symbolCat,
				OnPick:     func(c string) { note(c) },
				OnQuery:    func(q string) { e.symbolQuery = q; render() },
				OnCategory: func(c string) { e.symbolCat = c; render() },
			}),
		),
		demo("FontSelector", components.FontSelector(fontProps)),
		demo("StyleEditor",
			components.StyleEditor(components.StyleEditorProps{
				Format:      e.format,
				Base:        canvas.TextStyle{FontFamily: "serif", FontSize: 16},
				OnChange:    func(f canvas.Format) { e.format = f; render() },
				PreviewText: "The quick brown fox",
			}),
		),
		demo("StylePicker",
			components.StylePicker(components.StylePickerProps{
				Styles: canvas.DefaultStyles(),
				Base:   canvas.TextStyle{FontFamily: "serif", FontSize: 16},
				OnPick: func(name string, _ bool) { note(name) },
			}),
		),
		demo("ThemeEditor",
			components.ThemeEditor(components.ThemeEditorProps{
				Set:      e.themeSet,
				OnChange: func(s tokens.Set) { e.themeSet = s; render() },
				OnReset:  func() { e.themeSet = tokens.Default(); render() },
			}),
		),
		demo("KeyBindings",
			components.KeyBindings(components.KeyBindingsProps{
				Commands:  commands,
				Keymap:    e.keymap,
				Defaults:  canvas.DefaultKeymap(),
				Query:     e.keyQuery,
				Recording: e.recording,
				OnQuery:   func(q string) { e.keyQuery = q; render() },
				OnRecord:  func(c canvas.Command) { e.recording = c; render() },
				OnBind: func(c canvas.Command, chord string) {
					e.keymap[chord] = c
					e.recording = ""
					render()
				},
				OnClear: func(c canvas.Command) {
					for _, chord := range e.keymap.Chords(c) {
						delete(e.keymap, chord)
					}
					render()
				},
				OnReset:    func(canvas.Command) { e.keymap = canvas.DefaultKeymap(); render() },
				OnResetAll: func() { e.keymap = canvas.DefaultKeymap(); render() },
			}),
		),
		demo("FindReplace",
			components.FindReplace(components.FindReplaceProps{
				Query:         e.find,
				Replacement:   e.replace,
				MatchCase:     e.matchCase,
				WholeWord:     e.wholeWord,
				Regex:         e.regex,
				Count:         3,
				Current:       1,
				OnQuery:       func(s string) { e.find = s; render() },
				OnReplacement: func(s string) { e.replace = s; render() },
				OnOptions:     func(c, w, r bool) { e.matchCase, e.wholeWord, e.regex = c, w, r; render() },
				OnNext:        act("next"),
				OnPrev:        act("previous"),
				OnReplace:     act("replace"),
				OnReplaceAll:  act("replace all"),
				OnClose:       act("close"),
			}),
		),
		demo("LanguagePanel",
			components.LanguagePanel(components.LanguagePanelProps{
				Detected:       "English",
				OnUseDetected:  act("use detected"),
				Targets:        []components.LanguageTarget{{Code: "pt-BR", Name: "Português (Brasil)"}, {Code: "fr", Name: "Français"}},
				Target:         "pt-BR",
				Translation:    "Olá, mundo",
				HasSelection:   true,
				GrammarEnabled: true,
				Checked:        true,
				Issues:         []components.GrammarIssue{{Text: "a apple", Message: "Use \"an\" before a vowel", Suggestion: "an apple"}},
				OnTranslate:    act("translate"),
				OnUseTranslate: act("use translation"),
				OnCheckGrammar: act("check grammar"),
				OnApplyIssue:   func(int) { note("apply fix") },
				OnGotoIssue:    func(int) { note("go to issue") },
			}),
		),
		demo("SpellPanel",
			components.SpellPanel(components.SpellPanelProps{
				Enabled:  e.spellOn,
				Language: "en",
				Items:    []components.SpellItem{{Word: "teh", Count: 2, Suggestions: []string{"the", "tea"}}},
				OnToggle: func(on bool) { e.spellOn = on; render() },
				OnPick:   func(w, s string) { note(w + " to " + s) },
				OnIgnore: func(w string) { note("ignore " + w) },
				OnAdd:    func(w string) { note("add " + w) },
				OnGoto:   func(w string) { note("go to " + w) },
			}),
		),
		demo("CheckPanel",
			components.CheckPanel(components.CheckPanelProps{
				Checked: true,
				Findings: []components.CheckFinding{
					{Rule: "image-alt", Severity: "error", Message: "Image has no description", Fix: "alt", FixLabel: "Describe"},
					{Rule: "heading-order", Severity: "warning", Message: "Heading level is skipped", Text: "Results"},
				},
				Gate:    e.gate,
				OnGate:  func(m string) { e.gate = m; render() },
				OnCheck: act("check"),
				OnGo:    func(int) { note("go to finding") },
				OnFix:   func(int) { note("fix finding") },
			}),
		),
		demo("ConsolePanel",
			components.ConsolePanel(components.ConsoleProps{
				Lines:   e.console,
				Prompt:  ">",
				Input:   e.consoleInput,
				OnInput: func(s string) { e.consoleInput = s; render() },
				OnSubmit: func() {
					e.console = append(slices.Clone(e.console), components.ConsoleLine{Text: e.consoleInput, Kind: "in"})
					e.consoleInput = ""
					render()
				},
				OnClear: func() { e.console = nil; render() },
			}),
		),
		demo("FidelityPanel",
			components.FidelityPanel(components.FidelityPanelProps{
				Formats:  []components.SaverChoice{{Name: "pdf", Label: "PDF"}, {Name: "docx", Label: "Word"}},
				Format:   e.fidelity,
				OnFormat: func(n string) { e.fidelity = n; render() },
				Export: components.FidelityReport{Known: true, Losses: []components.FidelityLoss{
					{Feature: "Comments", Treatment: "dropped", Note: "Not written to this format", Count: 2},
				}},
			}),
		),
		demo("PageSetupPanel",
			components.PageSetupPanel(components.PageSetupProps{
				Setup:    e.page,
				OnChange: func(p components.PageSetup) { e.page = p; render() },
			}),
		),
		demo("CaptionEditor",
			components.CaptionEditor(components.CaptionEditorProps{
				ID:      "demo-caption",
				Track:   e.captionTrack,
				OnTrack: func(s string) { e.captionTrack = s; render() },
				Draft:   e.caption,
				OnDraft: func(d components.CaptionDraft) { e.caption = d; render() },
				OnAdd:   act("add caption"),
			}),
		),
		demo("Suggestions",
			components.Button(components.ButtonProps{Label: "Show suggestions", OnClick: func(xango.Event) { e.suggestOpen = !e.suggestOpen; render() }}),
			xango.El("div", []xango.Attr{xango.A("style", "position:relative; transform:translate(0); height:12em;")}, suggestions),
		),
		demo("LinkPreview",
			components.LinkPreview(components.LinkPreviewProps{
				URL:         "https://example.com/article",
				Title:       "An example article",
				Description: "What a link looks like before it is opened.",
				SiteName:    "example.com",
				OnOpen:      act("open link"),
				OnClose:     act("close preview"),
			}),
		),
		demo("MarkdownText",
			components.MarkdownText("**Bold**, _italic_ and `code`, with a [link](https://example.com)."),
		),
	}
}
