//go:build js && wasm

package main

import (
	"slices"
	"strconv"
	"time"

	"github.com/elaous/gojiberry/canvas"
	"github.com/elaous/gojiberry/components"
	"github.com/elaous/gojiberry/docdiff"
	"github.com/elaous/gojiberry/export"
	"github.com/elaous/xango"
)

var demoTime = time.Date(2026, 3, 14, 9, 30, 0, 0, time.UTC)

var demoChanges = []docdiff.Change{
	{Op: docdiff.Equal, Kind: export.Paragraph, Text: "Introduction"},
	{Op: docdiff.Delete, Kind: export.Paragraph, Text: "The old sentence."},
	{Op: docdiff.Insert, Kind: export.Paragraph, Text: "The new sentence."},
}

type reviewState struct {
	last      string
	selected  string
	drafts    map[string]string
	filter    string
	collapsed []int
	title     string
	shell     bool

	comments   []canvas.Comment
	proposals  []canvas.Proposal
	bookmarks  []canvas.Bookmark
	footnotes  []canvas.FootnoteEntry
	suggesting bool
	notes      *components.NoteEditor
	section    int
	menuOpen   int
}

func newReviewState() reviewState {
	return reviewState{
		drafts: map[string]string{},
		filter: components.CommentsAll,
		title:  "Untitled report",
		comments: []canvas.Comment{
			{
				ID: "c1", Author: "Ada", Text: "Can we say this **more simply**?", Created: demoTime,
				Replies: []canvas.Reply{{Author: "Grace", Text: "Yes.", Created: demoTime}},
			},
			{ID: "c2", Author: "Linus", Text: "Done.", Created: demoTime, Resolved: true},
		},
		proposals:  []canvas.Proposal{{ID: "p1", Author: "Grace", Time: demoTime, Inserted: "clearly ", Deleted: "obviously "}},
		bookmarks:  []canvas.Bookmark{{Name: "summary", Start: 0, End: 12}},
		footnotes:  []canvas.FootnoteEntry{{N: 1, ID: "f1", Text: "Measured in March."}},
		suggesting: true,
		menuOpen:   -1,
	}
}

func reviewDemos(st *state, render func()) []xango.Node {
	r := &st.review
	note := func(v string) { r.last = v; render() }

	selectComment := func(id string) { r.selected = id; render() }
	draft := func(id, t string) { r.drafts[id] = t; render() }
	reply := func(id, t string) {
		for i := range r.comments {
			if r.comments[i].ID == id && t != "" {
				r.comments[i].Replies = append(r.comments[i].Replies, canvas.Reply{Author: "You", Text: t, Created: demoTime})
			}
		}
		r.drafts[id] = ""
		note("reply to " + id)
	}
	resolve := func(id string) {
		for i := range r.comments {
			if r.comments[i].ID == id {
				r.comments[i].Resolved = !r.comments[i].Resolved
			}
		}
		note("resolve " + id)
	}
	remove := func(id string) {
		r.comments = slices.DeleteFunc(r.comments, func(c canvas.Comment) bool { return c.ID == id })
		note("delete " + id)
	}
	settle := func(verb, id string) {
		r.proposals = slices.DeleteFunc(r.proposals, func(p canvas.Proposal) bool { return id == "" || p.ID == id })
		note(verb + " " + id)
	}

	card := text("No comments left.")
	if len(r.comments) > 0 {
		c := r.comments[0]
		card = components.CommentCard(components.CommentCardProps{
			Comment: c, Excerpt: "the old sentence", Selected: r.selected == c.ID,
			CanEdit: true, CanReply: true, ReplyDraft: r.drafts[c.ID],
			OnSelect: selectComment, OnResolve: resolve, OnDelete: remove,
			OnReplyDraft: draft, OnReply: reply,
		})
	}

	return []xango.Node{
		group("Review"),
		result("review-result", "last="+r.last),
		demo("CommentCard", card),
		demo("CommentList",
			components.CommentList(components.CommentListProps{
				Comments: r.comments,
				Filter:   r.filter, Selected: r.selected, CanEdit: true, CanReply: true, Drafts: r.drafts,
				OnSelect: selectComment, OnResolve: resolve, OnDelete: remove,
				OnReplyDraft: draft, OnReply: reply,
				OnFilter: func(f string) { r.filter = f; render() },
			}),
		),
		demo("BookmarkList",
			components.BookmarkList(components.BookmarksProps{
				Bookmarks: r.bookmarks,
				Excerpts:  map[string]string{"summary": "In short, it works."},
				CanEdit:   true,
				OnGoto:    func(n string) { note("go to " + n) },
				OnRemove: func(n string) {
					r.bookmarks = slices.DeleteFunc(r.bookmarks, func(b canvas.Bookmark) bool { return b.Name == n })
					note("remove " + n)
				},
			}),
		),
		demo("FootnoteList",
			components.FootnoteList(components.FootnoteListProps{
				Entries: r.footnotes,
				CanEdit: true,
				OnGoto:  func(canvas.FootnoteEntry) { note("go to footnote") },
				OnEdit: func(f canvas.FootnoteEntry) {
					r.notes.Edit("Footnote", f.Text, 200, func(v string, ok bool) {
						for i := range r.footnotes {
							if ok && r.footnotes[i].ID == f.ID {
								r.footnotes[i].Text = v
							}
						}
						render()
					})
				},
				OnDelete: func(f canvas.FootnoteEntry) {
					r.footnotes = slices.DeleteFunc(r.footnotes, func(x canvas.FootnoteEntry) bool { return x.ID == f.ID })
					note("delete footnote")
				},
			}),
		),
		demo("NoteEditor",
			components.Button(components.ButtonProps{Label: "Write a note", OnClick: func(xango.Event) {
				r.notes.Edit("Note", "", 200, func(v string, ok bool) {
					if ok {
						note("note " + v)
					}
				})
			}}),
			r.notes.Dialog(),
		),
		demo("Outline",
			components.Outline(components.OutlineProps{
				Entries: []canvas.OutlineEntry{
					{Level: 1, Text: "Method"}, {Level: 2, Text: "Samples"}, {Level: 1, Text: "Results"},
				},
				Current:   r.section,
				Collapsed: r.collapsed,
				OnSelect:  func(i int, e canvas.OutlineEntry) { r.section = i; note("section " + e.Text) },
				OnToggle: func(i int) {
					r.collapsed = toggle(r.collapsed, i, !slices.Contains(r.collapsed, i))
					render()
				},
				OnMove: func(from, before int) { note("move " + strconv.Itoa(from) + " before " + strconv.Itoa(before)) },
			}),
		),
		demo("ProposalPanel",
			components.ProposalPanel(components.ProposalPanelProps{
				ID:          "demo-proposals",
				Proposals:   r.proposals,
				Suggesting:  r.suggesting,
				OnMode:      func(on bool) { r.suggesting = on; note("suggesting " + strconv.FormatBool(on)) },
				OnAccept:    func(id string) { settle("accept", id) },
				OnReject:    func(id string) { settle("reject", id) },
				OnAcceptAll: func() { settle("accept", "") },
				OnRejectAll: func() { settle("reject", "") },
			}),
		),
		demo("VersionDiff",
			components.VersionDiff(components.VersionDiffProps{ID: "demo-diff", Label: "Since Monday", Changes: demoChanges}),
		),
		demo("Presence",
			components.Presence(components.PresenceProps{
				Self:    components.PresencePeer{Name: "Ada", Color: "#1d4ed8", Role: "owner"},
				Peers:   []components.PresencePeer{{Name: "Grace", Color: "#b45309", Role: "editor"}},
				Status:  "online",
				Role:    "owner",
				OnWhere: func(p components.PresencePeer) { note("where is " + p.Name) },
			}),
		),
		demo("DocumentView",
			components.Button(components.ButtonProps{Label: "Open DocumentView", OnClick: func(xango.Event) { r.shell = true; render() }}),
		),
	}
}

func documentShell(st *state, render func()) xango.Node {
	r := &st.review
	note := func(v string) { r.last = v; render() }
	sidebar := xango.Node(text("Side panel"))
	status := "Saved"
	if r.last == "print" {
		status = "Sent to the printer (demo)"
	}
	return components.DocumentView(components.DocumentViewProps{
		Title:   r.title,
		OnTitle: func(t string) { r.title = t; render() },
		MenuBar: components.MenuBar(components.MenuBarProps{
			Entries: []components.MenuBarEntry{{Label: "Edit", Items: []components.MenuItem{
				{Label: "Reset the title", OnSelect: func() { r.title, r.menuOpen = "Untitled report", -1; render() }},
			}}},
			Open:   r.menuOpen,
			OnOpen: func(i int) { r.menuOpen = i; render() },
		}),
		Toolbar: xango.Frag(
			components.Button(components.ButtonProps{Label: "Back to the gallery", OnClick: func(xango.Event) { r.shell = false; render() }}),
			components.Button(components.ButtonProps{Label: "Print", OnClick: func(xango.Event) { note("print") }}),
		),
		Canvas:  xango.Frag(xango.El("h1", nil, xango.Text("A document")), text("The page of the document.")),
		Sidebar: &sidebar,
		Status:  status,
	})
}
