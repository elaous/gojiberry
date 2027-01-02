//go:build js && wasm

package main

import (
	"context"
	"strconv"

	"github.com/elaous/gojiberry/components"
	"github.com/elaous/gojiberry/user"
	"github.com/elaous/xango"
)

type filesState struct {
	last       string
	pending    *components.Pending
	asker      *components.Asker
	tag        string
	trashed    []string
	dialog     bool
	drop       bool
	folder     string
	people     struct{ draft, role string }
	recipient  struct{ draft, confirm string }
	passkey    struct{ email, label string }
	target     string
	format     string
	name       string
	source     string
	migrateAll bool
}

func newFilesState(render func()) filesState {
	return filesState{
		pending: components.NewPending(render),
		asker:   components.NewAsker(render),
		folder:  components.FolderNone,
		target:  "browser",
		format:  "gjdoc",
		name:    "Report",
		source:  "drive",
	}
}

func demoDocs() []components.Doc {
	return []components.Doc{
		{ID: "d1", Name: "Report", Format: "gjdoc", Size: 18400, Updated: demoTime, Tags: []string{"work"}},
		{ID: "d2", Name: "Recipes", Format: "gjdoc", Size: 5200, Updated: demoTime, Tags: []string{"home"}},
	}
}

func filesDemos(st *state, render func()) []xango.Node {
	f := &st.files
	note := func(v string) { f.last = v; render() }
	act := func(v string) func() { return func() { note(v) } }
	doc := func(verb string) components.DocAction {
		return func(_ context.Context, id string) error { note(verb + " " + id); return nil }
	}
	docs := func(verb string) components.DocsAction {
		return func(_ context.Context, ids []string) error { note(verb + " " + strconv.Itoa(len(ids))); return nil }
	}
	confirm := func(message string, do func()) { f.asker.Ask(message, do) }

	list := components.DocListProps{
		Docs:        demoDocs(),
		Current:     "d1",
		Title:       "Documents",
		Open:        doc("open"),
		Duplicate:   doc("duplicate"),
		Trash:       docs("trash"),
		TagFilter:   f.tag,
		OnTagFilter: func(t string) { f.tag = t; render() },
		Confirm:     confirm,
		Pending:     f.pending,
	}
	versions := components.VersionsProps{
		Name: "Report",
		Versions: []components.DocVersion{
			{Key: "v2", Time: demoTime, Size: 18400, Name: "Sent to review", Pinned: true, Author: "Ada"},
			{Key: "v1", Time: demoTime.AddDate(0, 0, -1), Size: 12000, Author: "Grace"},
		},
		Open:    doc("open version"),
		Compare: doc("compare"),
		Restore: doc("restore"),
		Diff:    demoChanges,
		DiffKey: "v2",
		Pending: f.pending,
	}
	trash := components.TrashProps{
		Docs:     []components.Doc{{ID: "d3", Name: "Old draft", Format: "gjdoc", Size: 900, Updated: demoTime, Trashed: demoTime}},
		Restore:  docs("restore"),
		Delete:   docs("delete"),
		Selected: f.trashed,
		OnSelect: func(ids []string) { f.trashed = ids; render() },
		Confirm:  confirm,
		Pending:  f.pending,
	}
	capacity := components.CapacityProps{Used: 42 << 20, Total: 100 << 20, Label: "Storage", ShowCounts: true, Documents: 2, Trashed: 1}

	dialog := xango.Frag()
	if f.dialog {
		dialog = components.OpenDownloadDialog(components.OpenDownload{
			Name: "Report", Current: 18400, History: 64000, Versions: 2, Drop: f.drop,
			OnDrop:    func(d bool) { f.drop = d; render() },
			OnConfirm: func() { f.dialog = false; note("download") },
			OnCancel:  func() { f.dialog = false; note("cancel") },
		})
	}

	return []xango.Node{
		group("Files and sharing"),
		result("files-result", "last="+f.last),
		f.asker.Dialog(),
		demo("DocList", components.DocList(list)),
		demo("TagFilter", components.TagFilter(components.TagFilterProps{
			Tags: []string{"work", "home"}, Selected: f.tag,
			OnSelect: func(t string) { f.tag = t; render() },
		})),
		demo("Trash", components.Trash(trash)),
		demo("Versions", components.Versions(versions)),
		demo("OpenDownloadDialog",
			components.Button(components.ButtonProps{Label: "Open download dialog", OnClick: func(xango.Event) { f.dialog = true; render() }}),
			dialog,
		),
		demo("FolderPicker", components.FolderPicker(components.FolderPickerProps{
			Supported:   true,
			State:       f.folder,
			Name:        "Documents",
			OnChoose:    func() { f.folder = components.FolderReady; render() },
			OnReconnect: func() { f.folder = components.FolderReady; render() },
			OnForget:    func() { f.folder = components.FolderNone; render() },
		})),
		demo("Capacity", components.Capacity(capacity)),
		demo("People", components.People(components.PeopleProps{
			People: []user.Person{
				{ID: "u1", Name: "Ada", Email: "ada@example.com", Role: "owner"},
				{ID: "u2", Name: "Grace", Email: "grace@example.com", Role: "editor"},
			},
			Roles:     []string{"owner", "editor", "viewer"},
			Self:      "u1",
			Draft:     f.people.draft,
			DraftRole: f.people.role,
			OnDraft:   func(id, role string) { f.people.draft, f.people.role = id, role; render() },
			Invite:    func(_ context.Context, id, _ string) error { note("invite " + id); return nil },
			SetRole:   func(_ context.Context, id, role string) error { note(id + " is " + role); return nil },
			Remove:    doc("remove"),
			Confirm:   confirm,
			Pending:   f.pending,
		})),
		demo("Recipients", components.Recipients(components.RecipientsProps{
			Owner:   []components.RecipientRow{{Label: "Ada's key", Type: "passkey", Fingerprint: "AB12 CD34"}},
			Shared:  []components.RecipientRow{{Label: "Grace", Type: "key", Fingerprint: "EF56 0078", CanRemove: true}},
			Draft:   f.recipient.draft,
			Confirm: f.recipient.confirm,
			OnDraft: func(k, c string) { f.recipient.draft, f.recipient.confirm = k, c; render() },
			Add:     func(context.Context, string, string) error { note("add recipient"); return nil },
			Remove:  func(context.Context, string) (int, error) { note("remove recipient"); return 0, nil },
			Ask:     confirm,
			Pending: f.pending,
		})),
		demo("Passkey", components.Passkey(components.PasskeyProps{
			Supported: true,
			SignedIn:  true,
			Rows:      []components.PasskeyRow{{ID: "k1", Label: "Laptop", Created: "2026-03-01", LastUsed: "2026-03-14", Synced: true}},
			Email:     f.passkey.email,
			Label:     f.passkey.label,
			OnDraft:   func(email, label string) { f.passkey.email, f.passkey.label = email, label; render() },
			Add:       func(context.Context, string) error { note("add passkey"); return nil },
			Remove:    doc("remove passkey"),
			Ask:       confirm,
			Pending:   f.pending,
		})),
		demo("Saver", components.Saver(components.SaverProps{
			Targets:     []components.SaverChoice{{Name: "browser", Label: "This browser"}, {Name: "folder", Label: "A folder"}},
			Formats:     []components.SaverChoice{{Name: "gjdoc", Label: "Document"}, {Name: "pdf", Label: "PDF"}},
			Target:      f.target,
			Format:      f.format,
			Name:        f.name,
			Status:      "Saved",
			OnTarget:    func(v string) { f.target = v; render() },
			OnFormat:    func(v string) { f.format = v; render() },
			OnName:      func(v string) { f.name = v; render() },
			OnSave:      act("save"),
			OnSaveAsNew: act("save as new"),
		})),
		demo("Transfer", components.Transfer(components.TransferProps{
			Imports:  []components.SaverChoice{{Name: "docx", Label: "Word"}, {Name: "html", Label: "HTML"}},
			Exports:  []components.SaverChoice{{Name: "pdf", Label: "PDF"}, {Name: "html", Label: "HTML"}},
			OnImport: func(v string) { note("import " + v) },
			OnExport: func(v string) { note("export " + v) },
		})),
		demo("Migrate", components.Migrate(components.MigrateProps{
			Sources:   []components.DocChoice{{Name: "drive", Label: "Drive"}},
			Source:    f.source,
			OnSource:  func(v string) { f.source = v; render() },
			Connected: true,
			Items: []components.MigrateItem{
				{ID: "m1", Name: "Notes", Folder: true, Selected: f.migrateAll},
				{ID: "m2", Name: "Plan.docx", Selected: f.migrateAll, Meta: "12 KB"},
			},
			OnOpenFolder: func(id string) { note("open " + id) },
			OnToggle:     func(id string) { note("toggle " + id) },
			OnSelectAll:  func() { f.migrateAll = !f.migrateAll; render() },
			OnStart:      act("import"),
		})),
	}
}
