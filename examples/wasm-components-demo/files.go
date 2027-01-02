//go:build js && wasm

package main

import (
	"context"
	"slices"
	"strconv"

	"github.com/elaous/gojiberry/components"
	"github.com/elaous/gojiberry/user"
	"github.com/elaous/xango"
)

type filesState struct {
	last      string
	pending   *components.Pending
	asker     *components.Asker
	tag       string
	docs      []components.Doc
	trashed   []components.Doc
	versions  []components.DocVersion
	selected  []string
	dialog    bool
	drop      bool
	folder    string
	people    []user.Person
	draft     struct{ id, role string }
	keys      []components.RecipientRow
	recipient struct{ draft, confirm string }
	passkeys  []components.PasskeyRow
	passkey   struct{ email, label string }
	target    string
	format    string
	name      string
	source    string
	chosen    []string
}

func newFilesState(render func()) filesState {
	return filesState{
		pending: components.NewPending(render),
		asker:   components.NewAsker(render),
		docs: []components.Doc{
			{ID: "d1", Name: "Report", Format: "gjdoc", Size: 18400, Updated: demoTime, Tags: []string{"work"}},
			{ID: "d2", Name: "Recipes", Format: "gjdoc", Size: 5200, Updated: demoTime, Tags: []string{"home"}},
		},
		trashed: []components.Doc{{ID: "d3", Name: "Old draft", Format: "gjdoc", Size: 900, Updated: demoTime, Trashed: demoTime}},
		versions: []components.DocVersion{
			{Key: "v2", Time: demoTime, Size: 18400, Name: "Sent to review", Pinned: true, Author: "Ada"},
			{Key: "v1", Time: demoTime.AddDate(0, 0, -1), Size: 12000, Author: "Grace"},
		},
		people: []user.Person{
			{ID: "u1", Name: "Ada", Email: "ada@example.com", Role: "owner"},
			{ID: "u2", Name: "Grace", Email: "grace@example.com", Role: "editor"},
		},
		keys:     []components.RecipientRow{{Label: "Grace", Type: "key", Fingerprint: "EF56 0078", CanRemove: true}},
		passkeys: []components.PasskeyRow{{ID: "k1", Label: "Laptop", Created: "2026-03-01", LastUsed: "2026-03-14", Synced: true}},
		folder:   components.FolderNone,
		target:   "browser",
		format:   "gjdoc",
		name:     "Report",
		source:   "drive",
	}
}

func moveDocs(from, to []components.Doc, ids []string) ([]components.Doc, []components.Doc) {
	var kept []components.Doc
	for _, d := range from {
		if slices.Contains(ids, d.ID) {
			to = append(to, d)
		} else {
			kept = append(kept, d)
		}
	}
	return kept, to
}

func filesDemos(st *state, render func()) []xango.Node {
	f := &st.files
	note := func(v string) { f.last = v; render() }
	act := func(v string) func() { return func() { note(v) } }
	doc := func(verb string) components.DocAction {
		return func(_ context.Context, id string) error { note(verb + " " + id); return nil }
	}
	confirm := func(message string, do func()) { f.asker.Ask(message, do) }

	list := components.DocListProps{
		Docs:    f.docs,
		Current: "d1",
		Title:   "Documents",
		Open:    doc("open"),
		Duplicate: func(_ context.Context, id string) error {
			for _, d := range f.docs {
				if d.ID == id {
					d.ID, d.Name = d.ID+"-copy", d.Name+" copy"
					f.docs = append(f.docs, d)
					break
				}
			}
			note("duplicate " + id)
			return nil
		},
		Trash: func(_ context.Context, ids []string) error {
			f.docs, f.trashed = moveDocs(f.docs, f.trashed, ids)
			note("trash " + strconv.Itoa(len(ids)))
			return nil
		},
		TagFilter:   f.tag,
		OnTagFilter: func(t string) { f.tag = t; render() },
		Confirm:     confirm,
		Pending:     f.pending,
	}
	versions := components.VersionsProps{
		Name:     "Report",
		Versions: f.versions,
		Open:     doc("open version"),
		Compare:  doc("compare"),
		Restore: func(_ context.Context, key string) error {
			f.versions = append([]components.DocVersion{{Key: "v" + strconv.Itoa(len(f.versions)+1), Time: demoTime, Size: 18400, Name: "Restored " + key, Author: "You"}}, f.versions...)
			note("restore " + key)
			return nil
		},
		Diff:    demoChanges,
		DiffKey: "v2",
		Pending: f.pending,
	}
	trash := components.TrashProps{
		Docs: f.trashed,
		Restore: func(_ context.Context, ids []string) error {
			f.trashed, f.docs = moveDocs(f.trashed, f.docs, ids)
			f.selected = nil
			note("restore " + strconv.Itoa(len(ids)))
			return nil
		},
		Delete: func(_ context.Context, ids []string) error {
			f.trashed, _ = moveDocs(f.trashed, nil, ids)
			f.selected = nil
			note("delete " + strconv.Itoa(len(ids)))
			return nil
		},
		Selected: f.selected,
		OnSelect: func(ids []string) { f.selected = ids; render() },
		Confirm:  confirm,
		Pending:  f.pending,
	}
	capacity := components.CapacityProps{Used: 42 << 20, Total: 100 << 20, Label: "Storage", ShowCounts: true, Documents: len(f.docs), Trashed: len(f.trashed)}

	var parsed *components.RecipientRow
	if f.recipient.draft != "" {
		parsed = &components.RecipientRow{Label: "New key", Type: "key", Fingerprint: "9C41 77AA", CanRemove: true}
	}
	migrated := []components.MigrateItem{{ID: "m1", Name: "Notes", Folder: true}, {ID: "m2", Name: "Plan.docx", Meta: "12 KB"}}
	for i := range migrated {
		migrated[i].Selected = slices.Contains(f.chosen, migrated[i].ID)
	}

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
			People:    f.people,
			Roles:     []string{"editor", "viewer"},
			Self:      "u1",
			Draft:     f.draft.id,
			DraftRole: f.draft.role,
			OnDraft:   func(id, role string) { f.draft.id, f.draft.role = id, role; render() },
			Invite: func(_ context.Context, id, role string) error {
				f.people = append(f.people, user.Person{ID: id, Email: id, Role: role})
				f.draft.id = ""
				note("invite " + id)
				return nil
			},
			SetRole: func(_ context.Context, id, role string) error {
				for i := range f.people {
					if f.people[i].ID == id {
						f.people[i].Role = role
					}
				}
				note(id + " is " + role)
				return nil
			},
			Remove: func(_ context.Context, id string) error {
				f.people = slices.DeleteFunc(f.people, func(p user.Person) bool { return p.ID == id })
				note("remove " + id)
				return nil
			},
			Confirm: confirm,
			Pending: f.pending,
		})),
		demo("Recipients", components.Recipients(components.RecipientsProps{
			Owner:   []components.RecipientRow{{Label: "Ada's key", Type: "passkey", Fingerprint: "AB12 CD34"}},
			Shared:  f.keys,
			Draft:   f.recipient.draft,
			Confirm: f.recipient.confirm,
			Parsed:  parsed,
			OnDraft: func(k, c string) { f.recipient.draft, f.recipient.confirm = k, c; render() },
			Add: func(context.Context, string, string) error {
				f.keys = append(f.keys, *parsed)
				f.recipient.draft, f.recipient.confirm = "", ""
				note("add recipient")
				return nil
			},
			Remove: func(_ context.Context, fingerprint string) (int, error) {
				f.keys = slices.DeleteFunc(f.keys, func(k components.RecipientRow) bool { return k.Fingerprint == fingerprint })
				note("remove recipient")
				return 0, nil
			},
			Ask:     confirm,
			Pending: f.pending,
		})),
		demo("Passkey", components.Passkey(components.PasskeyProps{
			Supported: true,
			SignedIn:  true,
			Rows:      f.passkeys,
			Email:     f.passkey.email,
			Label:     f.passkey.label,
			OnDraft:   func(email, label string) { f.passkey.email, f.passkey.label = email, label; render() },
			Add: func(_ context.Context, label string) error {
				f.passkeys = append(f.passkeys, components.PasskeyRow{ID: "k" + strconv.Itoa(len(f.passkeys)+1), Label: label, Created: "2026-03-14"})
				f.passkey.label = ""
				note("add passkey")
				return nil
			},
			Remove: func(_ context.Context, id string) error {
				f.passkeys = slices.DeleteFunc(f.passkeys, func(k components.PasskeyRow) bool { return k.ID == id })
				note("remove passkey " + id)
				return nil
			},
			Ask:     confirm,
			Pending: f.pending,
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
			Sources:      []components.DocChoice{{Name: "drive", Label: "Drive"}},
			Source:       f.source,
			OnSource:     func(v string) { f.source = v; render() },
			Connected:    true,
			Items:        migrated,
			OnOpenFolder: func(id string) { note("open " + id) },
			OnToggle: func(id string) {
				f.chosen = toggle(f.chosen, id, !slices.Contains(f.chosen, id))
				render()
			},
			OnSelectAll: func() {
				if len(f.chosen) == len(migrated) {
					f.chosen = nil
				} else {
					f.chosen = []string{"m1", "m2"}
				}
				render()
			},
			OnStart: act("import"),
		})),
	}
}
