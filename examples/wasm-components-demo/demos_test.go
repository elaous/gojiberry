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
		if d.Int("[...document.querySelector('#demo-"+name+"').children].slice(1).reduce((h, c) => h + c.getBoundingClientRect().height, 0) | 0") == 0 {
			t.Errorf("%s: nothing is drawn", name)
		}
	}

	d.Click("#demo-KeyBindings .gj-keybindings-actions button")
	d.Press("Escape")
	d.WaitFor("recording cancelled", "!document.querySelector('[data-capture]')")
	d.Click("#demo-KeyBindings .gj-keybindings-actions button")
	d.Press("Control+Shift+K")
	d.WaitFor("the shortcut bound", "document.querySelector('#demo-KeyBindings').textContent.includes('Shift+K')")
	d.Click("#demo-KeyBindings .gj-keybindings-actions button")
	d.Click("#demo-KeyBindings .gj-keybindings-search")
	d.WaitFor("recording cancelled by leaving", "!document.querySelector('[data-capture]')")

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

	// each call stays inside the tab's deadline
	for _, name := range demoNames(t) {
		d.Eval(`(async () => {
			for (let i = 0; i < 8; i++) {
				const b = document.querySelectorAll('#demo-`+name+` button')[i];
				if (!b) break;
				if (b.textContent !== 'Open DocumentView') b.click();
				await new Promise(r => setTimeout(r, 5));
			}
		})()`, nil)
	}
	d.Sleep(1000)

	if errs := d.Errors(); len(errs) > 0 {
		t.Errorf("console errors: %s", strings.Join(errs, "; "))
	}
}
