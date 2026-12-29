package i18n

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestLazyPacksAreComplete(t *testing.T) {
	files, _ := filepath.Glob("testdata/lang-*.json")
	opt, _ := filepath.Glob("*/lang-*.json")
	for _, f := range opt {
		if !strings.HasPrefix(f, "testdata") {
			files = append(files, f)
		}
	}
	if len(files) < 5 {
		t.Fatalf("lazy packs: %v", files)
	}
	ref := Default().msgs["es"]
	verbs := regexp.MustCompile(`%[-+# 0]*[0-9.]*[a-zA-Z%]`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var all map[string]map[string]string
		if err := json.Unmarshal(b, &all); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if len(all) != 1 {
			t.Fatalf("%s holds %d languages, want 1", f, len(all))
		}
		for lang, msgs := range all {
			if want := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), "lang-"), ".json"); lang != want {
				t.Errorf("%s holds %q", f, lang)
			}
			overlay := strings.HasPrefix(lang, "en-")
			for id, es := range ref {
				got, ok := msgs[id]
				if !ok {
					if !overlay {
						t.Errorf("%s lacks %q", lang, id)
					}
					continue
				}
				if a, b := verbs.FindAllString(got, -1), verbs.FindAllString(es, -1); strings.Join(a, " ") != strings.Join(b, " ") {
					t.Errorf("%s %q has the verbs %v, want %v", lang, id, a, b)
				}
			}
			if overlay {
				for id := range msgs {
					if _, ok := ref[id]; !ok {
						t.Errorf("%s has %q, which the shipped packs lack", lang, id)
					}
				}
				continue
			}
			for id := range ref {
				base, ok := strings.CutSuffix(id, "#other")
				if !ok {
					continue
				}
				for n := 0; n <= 200; n++ {
					cat := PluralCategory(lang, n)
					txt, ok := msgs[base+"#"+cat]
					if !ok {
						t.Errorf("%s lacks %q (the form for %d)", lang, base+"#"+cat, n)
						break
					}
					if strings.Count(txt, "%d") < 1 {
						t.Errorf("%s %q has no number", lang, base+"#"+cat)
					}
				}
			}
		}
	}
	for _, l := range []string{"ar", "he"} {
		if Direction(l) != "rtl" {
			t.Errorf("%s is not right to left", l)
		}
	}
}
