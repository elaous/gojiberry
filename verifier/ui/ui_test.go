package ui

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPacksCoverEveryEnglishKey(t *testing.T) {
	entries, err := packFS.ReadDir("packs")
	if err != nil || len(entries) == 0 {
		t.Fatalf("packs: %v", err)
	}
	for _, e := range entries {
		raw, err := packFS.ReadFile("packs/" + e.Name())
		if err != nil {
			t.Fatal(err)
		}
		var packs map[string]map[string]string
		if err := json.Unmarshal(raw, &packs); err != nil || len(packs) != 1 {
			t.Fatalf("%s: %v", e.Name(), err)
		}
		var doc struct{ Strings map[string]string }
		for _, m := range packs {
			doc.Strings = m
		}
		for key := range English {
			if doc.Strings[key] == "" {
				t.Errorf("%s misses %q", e.Name(), key)
			}
		}
		for key := range doc.Strings {
			if _, ok := English[key]; !ok {
				t.Errorf("%s has unknown key %q", e.Name(), key)
			}
		}
	}
}

func TestTextFallsBackToEnglish(t *testing.T) {
	if got := Text("xx", "title"); got != English["title"] {
		t.Fatalf("got %q", got)
	}
}

func TestShellQuoteNeutralisesQuotes(t *testing.T) {
	got := ShellQuote("a'b; rm -rf /")
	if got != `'a'\''b; rm -rf /'` {
		t.Fatalf("got %s", got)
	}
}

func TestOpensslCommandsQuoteTheURLs(t *testing.T) {
	out := OpensslCommands("https://x/s'ig", "https://x/t")
	if !strings.Contains(out, `'https://x/s'\''ig'`) || !strings.Contains(out, "openssl ts -verify") {
		t.Fatalf("got %s", out)
	}
}

func TestHumanBytes(t *testing.T) {
	if HumanBytes(2048) != "2 KiB" || HumanBytes(3<<20) != "3 MiB" {
		t.Fatal(HumanBytes(2048), HumanBytes(3<<20))
	}
}
