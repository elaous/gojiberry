//go:build js && wasm

package main

import (
	"errors"
	"slices"
	"strconv"

	"github.com/elaous/gojiberry/components"
	"github.com/elaous/xango"
)

type layoutState struct {
	tableSelected []string
	sortDesc      bool
	theme         components.ThemeMode
	menuOpen      int
	picked        string
	bold          bool
}

func newLayoutState() layoutState {
	return layoutState{theme: components.ThemeDark, menuOpen: -1}
}

func layoutDemos(st *state, render func()) []xango.Node {
	l := &st.layout
	pick := func(v string) func() {
		return func() { l.picked = v; l.menuOpen = -1; render() }
	}

	names := []string{"Ada", "Grace", "Linus"}
	slices.Sort(names)
	if l.sortDesc {
		slices.Reverse(names)
	}
	var rows []components.DataTableRow
	for _, n := range names {
		rows = append(rows, components.DataTableRow{ID: n, Cells: []xango.Node{xango.Text(n), xango.Text(strconv.Itoa(len(n)))}})
	}

	fileMenu := []components.MenuItem{
		{Label: "New", Shortcut: "Ctrl+N", OnSelect: pick("new")},
		{Separator: true},
		{Label: "Export", Items: []components.MenuItem{{Label: "PDF", OnSelect: pick("pdf")}}},
	}

	return []xango.Node{
		group("Layout and menus"),
		demo("DataTable",
			components.DataTable(components.DataTableProps{
				Columns: []components.DataTableColumn{
					{Key: "name", Header: "Name", Sortable: true},
					{Key: "length", Header: "Letters"},
				},
				Rows:       rows,
				Selectable: true,
				Selected:   l.tableSelected,
				SortKey:    "name",
				SortDesc:   l.sortDesc,
				OnSort:     func(string) { l.sortDesc = !l.sortDesc; render() },
				OnSelectChange: func(id string, on bool) {
					l.tableSelected = toggle(l.tableSelected, id, on)
					render()
				},
				OnSelectAll: func(on bool) {
					l.tableSelected = nil
					if on {
						l.tableSelected = slices.Clone(names)
					}
					render()
				},
			}),
			result("datatable-result", "selected="+strconv.Itoa(len(l.tableSelected))),
		),
		demo("Grid",
			components.Grid(components.GridProps{
				Columns:  "repeat(3, 1fr)",
				Gap:      "0.5em",
				Children: []xango.Node{text("One"), text("Two"), text("Three")},
			}),
		),
		demo("Theme",
			components.Button(components.ButtonProps{Label: "Switch theme", OnClick: func(xango.Event) {
				if l.theme == components.ThemeDark {
					l.theme = components.ThemeLight
				} else {
					l.theme = components.ThemeDark
				}
				render()
			}}),
			components.Theme(components.ThemeProps{
				Mode: l.theme,
				Children: []xango.Node{xango.El("div",
					[]xango.Attr{xango.A("style", "background:var(--gj-bg); color:var(--gj-text); padding:1em;")},
					xango.Text("Themed content: "+string(l.theme)))},
			}),
		),
		demo("List",
			components.List(components.ListProps[string]{
				Items:   names,
				Item:    func(n string) xango.Node { return xango.Text(n) },
				Key:     func(n string) string { return n },
				Ordered: true,
			}),
		),
		demo("Material",
			components.Material("format_bold"),
			components.Material("undo"),
			components.Material("search"),
		),
		demo("ErrorView",
			components.ErrorView("demo-error", errors.New("the example server did not answer")),
		),
		demo("StatusBar",
			components.StatusBar(components.StatusBarProps{Items: []components.StatusItem{
				{ID: "words", Text: "128 words"},
				{ID: "sync", Text: "Saved", Title: "All changes saved"},
			}}),
		),
		demo("Menu",
			components.Menu(components.MenuProps{Label: "File", Items: fileMenu}),
		),
		demo("MenuBar",
			components.MenuBar(components.MenuBarProps{
				Entries: []components.MenuBarEntry{
					{Label: "File", Items: fileMenu},
					{Label: "View", Items: []components.MenuItem{{Label: "Zoom in", OnSelect: pick("zoom")}}},
				},
				Open:   l.menuOpen,
				OnOpen: func(i int) { l.menuOpen = i; render() },
			}),
			result("menu-result", "picked="+l.picked),
		),
		demo("IconToolbar",
			components.IconToolbar(components.IconToolbarProps{
				ID:    "demo-toolbar",
				Label: "Formatting",
				Items: []components.ToolbarItem{
					{ID: "bold", Label: "Bold", Icon: "format_bold", Toggle: true, Pressed: l.bold, OnClick: func() { l.bold = !l.bold; render() }},
					{ID: "sep", Separator: true},
					{ID: "undo", Label: "Undo", Icon: "undo", OnClick: pick("undo")},
				},
			}),
		),
	}
}
