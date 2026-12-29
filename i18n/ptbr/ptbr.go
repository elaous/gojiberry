// Package ptbr holds the Brazilian Portuguese messages of the gojiberry components.
// It is a separate package so that only programs that import it carry the text.
package ptbr

import (
	_ "embed"

	"github.com/elaous/gojiberry/i18n"
)

//go:embed lang-pt-BR.json
var pack []byte

// Add puts the messages into c.
func Add(c *i18n.Catalog) error { return c.AddJSON(pack) }
