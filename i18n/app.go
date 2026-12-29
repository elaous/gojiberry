package i18n

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// AddFS adds every pack in fsys that matches pattern, such as "packs/*.json".
func (c *Catalog) AddFS(fsys fs.FS, pattern string) error {
	files, err := fs.Glob(fsys, pattern)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("i18n: no pack matches %q", pattern)
	}
	for _, f := range files {
		b, err := fs.ReadFile(fsys, f)
		if err == nil {
			err = c.AddJSON(b)
		}
		if err != nil {
			return fmt.Errorf("i18n: %s: %w", f, err)
		}
	}
	return nil
}

// Check lists what the languages lack or get wrong against the source messages.
// With no languages it checks every language in the catalog.
func (c *Catalog) Check(source map[string]string, langs ...string) []string {
	if len(langs) == 0 {
		langs = c.Languages()
	}
	verb := regexp.MustCompile(`%%|%[-+#0]*(?:\[(\d+)\])?[-+#0-9.]*([a-zA-Z])`)
	verbs := func(s string) string {
		next := 1
		var out []string
		for _, m := range verb.FindAllStringSubmatch(s, -1) {
			if m[0] == "%%" {
				continue
			}
			if m[1] != "" {
				next, _ = strconv.Atoi(m[1])
			}
			out = append(out, strconv.Itoa(next)+m[2])
			next++
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	var problems []string
	for _, lang := range langs {
		l := normalize(lang)
		merged := map[string]string{}
		for _, k := range []string{base(l), l} {
			for id, m := range c.msgs[k] {
				merged[id] = m
			}
		}
		want := map[string]string{}
		plurals := map[string]bool{}
		for id, text := range source {
			stem, _, plural := strings.Cut(id, "#")
			if !plural {
				want[id] = text
				continue
			}
			plurals[stem] = true
			other, ok := source[stem+"#other"]
			if !ok {
				other = text
			}
			for n := 0; n <= 200; n++ {
				want[stem+"#"+PluralCategory(l, n)] = other
			}
		}
		for id, text := range want {
			got, ok := merged[id]
			switch {
			case !ok:
				problems = append(problems, fmt.Sprintf("%s lacks %q", lang, id))
			case verbs(got) != verbs(text):
				problems = append(problems, fmt.Sprintf("%s %q: verbs differ from the source", lang, id))
			}
		}
		for id := range c.msgs[l] {
			stem, _, plural := strings.Cut(id, "#")
			if _, ok := source[id]; ok || plural && plurals[stem] {
				continue
			}
			problems = append(problems, fmt.Sprintf("%s has %q, which the source lacks", lang, id))
		}
	}
	slices.Sort(problems)
	return problems
}
