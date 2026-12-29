package i18n

import (
	"slices"
	"testing"
	"testing/fstest"
)

func TestAddFS(t *testing.T) {
	c := New()
	err := c.AddFS(fstest.MapFS{
		"packs/pt-BR.json": {Data: []byte(`{"pt-BR":{"hello":"olá"}}`)},
		"packs/ja.json":    {Data: []byte(`{"ja":{"hello":"こんにちは"}}`)},
	}, "packs/*.json")
	if err != nil {
		t.Fatal(err)
	}
	if got := c.Text("pt-BR", "hello", "hello"); got != "olá" {
		t.Errorf("pt-BR: %q", got)
	}
	if got := c.Languages(); !slices.Equal(got, []string{"ja", "pt-br"}) {
		t.Errorf("languages %v", got)
	}
	if err := c.AddFS(fstest.MapFS{}, "packs/*.json"); err == nil {
		t.Error("no pack must be an error")
	}
	if err := c.AddFS(fstest.MapFS{"a.json": {Data: []byte(`{`)}}, "*.json"); err == nil {
		t.Error("a broken pack must be an error")
	}
}

func TestCheck(t *testing.T) {
	source := map[string]string{
		"hello": "Hello %s", "pair": "%d of %d", "full": "%.0f%% full, 100% sure",
		"files#one": "%d file", "files#other": "%d files",
	}
	c := New()
	c.Add("pt", map[string]string{"hello": "Olá %s", "pair": "%d de %d", "full": "%.0f%% cheio, 100% certo"})
	c.Add("pt-BR", map[string]string{"files#one": "%d arquivo", "files#other": "%d arquivos"})
	c.Add("ja", map[string]string{"hello": "%s さん", "pair": "%[2]d 中 %[1]d", "full": "%.0f%%", "files#other": "%d 件"})
	if got := c.Check(source, "pt-BR", "ja"); len(got) != 0 {
		t.Errorf("complete packs: %v", got)
	}
	c.Add("de", map[string]string{"hello": "Hallo", "pair": "%d von %d", "full": "%.0f%%", "files#other": "%d Dateien", "old": "alt"})
	want := []string{`de "hello": verbs differ from the source`, `de has "old", which the source lacks`, `de lacks "files#one"`}
	if got := c.Check(source, "de"); !slices.Equal(got, want) {
		t.Errorf("de: %q", got)
	}
	if got := c.Check(source, "it"); len(got) != 5 {
		t.Errorf("a missing language: %q", got)
	}
}
