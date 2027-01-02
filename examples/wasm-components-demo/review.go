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
}

func newReviewState() reviewState {
	return reviewState{drafts: map[string]string{}, filter: components.CommentsAll, title: "Untitled report"}
}

func reviewDemos(st *state, render func()) []xango.Node {
	r := &st.review
	note := func(v string) { r.last = v; render() }

	comment := canvas.Comment{
		ID: "c1", Author: "Ada", Text: "Can we say this **more simply**?", Created: demoTime,
		Replies: []canvas.Reply{{Author: "Grace", Text: "Yes.", Created: demoTime}},
	}
	second := canvas.Comment{ID: "c2", Author: "Linus", Text: "Done.", Created: demoTime, Resolved: true}
	selectComment := func(id string) { r.selected = id; render() }
	draft := func(id, t string) { r.drafts[id] = t; render() }
	reply := func(id, t string) { r.drafts[id] = ""; note("reply to " + id) }

	return []xango.Node{
		group("Review"),
		result("review-result", "last="+r.last),
		demo("CommentCard",
			components.CommentCard(components.CommentCardProps{
				Comment: comment, Excerpt: "the old sentence", Selected: r.selected == "c1",
				CanEdit: true, CanReply: true, ReplyDraft: r.drafts["c1"],
				OnSelect: selectComment, OnResolve: func(string) { note("resolve") }, OnDelete: func(string) { note("delete") },
				OnReplyDraft: draft, OnReply: reply,
			}),
		),
		demo("CommentList",
			components.CommentList(components.CommentListProps{
				Comments: []canvas.Comment{{ID: "c3", Author: comment.Author, Text: comment.Text, Created: demoTime}, second},
				Filter:   r.filter, Selected: r.selected, CanEdit: true, CanReply: true, Drafts: r.drafts,
				OnSelect: selectComment, OnResolve: func(string) { note("resolve") }, OnDelete: func(string) { note("delete") },
				OnReplyDraft: draft, OnReply: reply,
				OnFilter: func(f string) { r.filter = f; render() },
			}),
		),
		demo("BookmarkList",
			components.BookmarkList(components.BookmarksProps{
				Bookmarks: []canvas.Bookmark{{Name: "summary", Start: 0, End: 12}},
				Excerpts:  map[string]string{"summary": "In short, it works."},
				CanEdit:   true,
				OnGoto:    func(n string) { note("go to " + n) },
				OnRemove:  func(n string) { note("remove " + n) },
			}),
		),
		demo("FootnoteList",
			components.FootnoteList(components.FootnoteListProps{
				Entries:  []canvas.FootnoteEntry{{N: 1, ID: "f1", Text: "Measured in March."}},
				CanEdit:  true,
				OnGoto:   func(canvas.FootnoteEntry) { note("go to footnote") },
				OnEdit:   func(canvas.FootnoteEntry) { note("edit footnote") },
				OnDelete: func(canvas.FootnoteEntry) { note("delete footnote") },
			}),
		),
		demo("Outline",
			components.Outline(components.OutlineProps{
				Entries: []canvas.OutlineEntry{
					{Level: 1, Text: "Method"}, {Level: 2, Text: "Samples"}, {Level: 1, Text: "Results"},
				},
				Collapsed: r.collapsed,
				OnSelect:  func(i int, e canvas.OutlineEntry) { note("section " + e.Text) },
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
				Proposals:   []canvas.Proposal{{ID: "p1", Author: "Grace", Time: demoTime, Inserted: "clearly ", Deleted: "obviously "}},
				Suggesting:  true,
				OnMode:      func(on bool) { note("suggesting " + strconv.FormatBool(on)) },
				OnAccept:    func(id string) { note("accept " + id) },
				OnReject:    func(id string) { note("reject " + id) },
				OnAcceptAll: func() { note("accept all") },
				OnRejectAll: func() { note("reject all") },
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
	return components.DocumentView(components.DocumentViewProps{
		Title:   r.title,
		OnTitle: func(t string) { r.title = t; render() },
		MenuBar: components.MenuBar(components.MenuBarProps{
			Entries: []components.MenuBarEntry{{Label: "Edit"}}, Open: -1, OnOpen: func(int) {},
		}),
		Toolbar: xango.Frag(
			components.Button(components.ButtonProps{Label: "Back to the gallery", OnClick: func(xango.Event) { r.shell = false; render() }}),
			components.Button(components.ButtonProps{Label: "Print", OnClick: func(xango.Event) { note("print") }}),
		),
		Canvas:  xango.Frag(xango.El("h1", nil, xango.Text("A document")), text("The page of the document.")),
		Sidebar: &sidebar,
		Status:  "Saved",
	})
}
