package ptbr

import (
	"testing"

	"github.com/elaous/gojiberry/i18n"
)

func TestAddJoinsTheShippedPacks(t *testing.T) {
	c := i18n.Default()
	if err := Add(c); err != nil {
		t.Fatal(err)
	}
	if got := c.Text("pt-BR", "saver.save", "Save"); got != "Salvar" {
		t.Errorf("save: %q", got)
	}
	if got := i18n.Match([]string{"pt-PT"}, c.Languages(), "en"); got != "pt-br" {
		t.Errorf("match: %q", got)
	}
}
