//go:build !(js && wasm)

package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/elaous/gojiberry/e2etest"
)

func demoNames(t *testing.T) []string {
	var names []string
	for _, path := range []string{"layout.go", "editor.go", "review.go", "files.go"} {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`demo\("(\w+)"`).FindAllSubmatch(b, -1) {
			names = append(names, string(m[1]))
		}
	}
	return names
}

func TestDemosDrawAndRespond(t *testing.T) {
	d := e2etest.NewSite(t, "../../components/*.css").OpenURL(t, "/index.html", e2etest.Options{Width: 1400, Height: 1000, ConsoleErrors: true})
	d.WaitSelector("#demo-Migrate")

	for _, name := range demoNames(t) {
		if name == "OpenDownloadDialog" || name == "Suggestions" {
			continue
		}
		if d.Int("document.querySelector('#demo-"+name+"').children.length") < 2 {
			t.Errorf("%s: the section is empty", name)
		}
	}

	d.Click("#demo-DataTable thead input[type=checkbox]")
	d.WaitFor("every row selected", "document.querySelector('#datatable-result').textContent === 'selected=3'")

	d.Click("#demo-MenuBar .gj-menubar-button")
	d.WaitSelector("#demo-MenuBar .gj-menubar-panel")

	d.MouseClick(5, 5, 1)
	d.WaitFor("the menu closed", "!document.querySelector('#demo-MenuBar .gj-menubar-panel')")
	d.Click("#demo-Suggestions button")
	d.WaitSelector("#demo-suggest")
	d.Click("#demo-suggest [role=option]")
	d.WaitFor("the word picked", "document.querySelector('#editor-result').textContent === 'last=picked word 1'")

	d.Click("#demo-OpenDownloadDialog button")
	d.WaitSelector("#demo-OpenDownloadDialog [role=dialog]")

	d.Click("#demo-OpenDownloadDialog .gj-btn-secondary, #demo-OpenDownloadDialog [role=dialog] button")
	d.Click("#demo-DocumentView button")
	d.WaitSelector(".gj-docview")
	for _, v := range d.Axe("") {
		t.Errorf("DocumentView: %s", v)
	}
	d.Click(".gj-docview-toolbar button")
	d.WaitSelector("#demo-DocumentView")

	if errs := d.Errors(); len(errs) > 0 {
		t.Errorf("console errors: %s", strings.Join(errs, "; "))
	}
}
