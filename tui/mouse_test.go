package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/emersion/go-imap/v2"
	"github.com/renderorange/chute/mail"
)

// mouseSurface builds a model whose message list is long enough to scroll at 140x60, with
// the focus set so the main view routes the wheel somewhere. The rows are newest first, as
// the list draws them.
func mouseSurface(t *testing.T, focus panelFocus) Model {
	t.Helper()

	m := pagingListAt(t, 140, 60, 120)
	m.focus = focus

	return m
}

// notch turns one wheel notch over the given column and row, as a wheel down when direction
// is negative. It is the geometry call a test makes when it wants the surface, not the event.
func notch(t *testing.T, m *Model, column, row, direction int) {
	t.Helper()

	m.wheel(wheelGeometry{column: column, row: row, direction: direction})
}

// TestHandleMouseTurnsWheelReportsIntoPages covers the event translation: each wheel button
// maps to a direction, and both move the pane under the pointer by one page.
func TestHandleMouseTurnsWheelReportsIntoPages(t *testing.T) {
	m := mouseSurface(t, focusMessages)
	at := m.layout().Messages.X + 1
	page := pageRows(m.messageRows())

	down := pressMouse(t, m, wheelDown(at, 1))
	if down.messageScroll != page {
		t.Errorf("a notch down scrolled the window to %d, want one page of %d", down.messageScroll, page)
	}

	up := pressMouse(t, down, wheelUp(at, 1))
	if up.messageScroll != 0 {
		t.Errorf("a notch up left the window at %d, want the top", up.messageScroll)
	}
}

// TestHandleMouseIgnoresEverythingButAWheelPress covers the events bubbletea reports on the
// same stream: a release, a motion, and a click. None may scroll a pane or consume the click
// the terminal uses for selection.
func TestHandleMouseIgnoresEverythingButAWheelPress(t *testing.T) {
	m := mouseSurface(t, focusMessages)

	events := []tea.MouseMsg{
		{X: 60, Y: 1, Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft},
		{X: 60, Y: 1, Action: tea.MouseActionMotion, Button: tea.MouseButtonNone},
		{X: 60, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft},
		{X: 60, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonMiddle},
		{X: 60, Y: 1, Action: tea.MouseActionPress, Button: tea.MouseButtonRight},
		// A key reported through the mouse channel, as terminals with keypad mode do: it
		// has its button on Type and none here, and it is not a notch.
		{X: 10, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonNone},
	}

	for i, event := range events {
		before := m.navState()
		after := pressMouse(t, m, event)

		if got := after.navState(); got != before {
			t.Errorf("event %d (%v) moved a cursor: %+v -> %+v", i, event, before, got)
		}
		if after.wheelSeen || after.status != "" {
			t.Errorf("event %d (%v) left status %q", i, event, after.status)
		}
	}
}

// TestScrollReachesEveryDialogThatTakesTheWheel covers the routing table for the dialogs that
// scroll, one case each, so a new dialog added ahead of them in the switch is caught.
func TestScrollReachesEveryDialogThatTakesTheWheel(t *testing.T) {
	t.Run("help", func(t *testing.T) {
		m := openHelp(t, sized(60, 30))
		notch(t, &m, 30, 5, -1)
		if m.helpScroll == 0 {
			t.Error("the notches did not page the help")
		}
	})

	t.Run("settings", func(t *testing.T) {
		m := loaded(t, 60, 24, []mail.Folder{{Name: "INBOX", Delimiter: '/'}}, nil)
		m = openInboxAnyMode(t, m)
		m.settingsOpen = true
		m.settingsScroll = 0

		notch(t, &m, 30, 5, -1)
		if m.settingsScroll == 0 {
			t.Error("the notch did not page the settings report")
		}
	})

	t.Run("accounts", func(t *testing.T) {
		m := sized(140, 60)
		m.accountsOpen = true
		m.accountCursor = 0

		// The shared config has two accounts: a notch down lands on the second, which is
		// the clamp at the end of the list rather than the full step.
		notch(t, &m, 70, 5, -1)
		if m.accountCursor != 1 {
			t.Errorf("the accounts cursor = %d, want the last of two", m.accountCursor)
		}
	})

	t.Run("folders overlay", func(t *testing.T) {
		m := loaded(t, 140, 60, sampleFolders(30), nil)
		m.foldersOpen = true
		m.folderOverlayCursor = 0

		notch(t, &m, 70, 5, -1)
		if m.folderOverlayCursor != WheelRows {
			t.Errorf("the folder picker cursor = %d, want %d", m.folderOverlayCursor, WheelRows)
		}
	})

	t.Run("attachments", func(t *testing.T) {
		m := openSelectedBody(t, loadedBody(t, sampleMessages(1), sampleBody()))
		m = press(t, m, keyMsg("s"))
		if !m.attachOpen {
			t.Fatal("s did not open the attachment picker")
		}
		m.attachCursor = 0

		notch(t, &m, 70, 5, -1)
		// sampleBody has two attachments: down from the first lands on the last.
		if m.attachCursor != 1 {
			t.Errorf("the attachment cursor = %d, want the last of two", m.attachCursor)
		}
	})

	t.Run("links", func(t *testing.T) {
		m := mouseSurface(t, focusReader)
		m.linksOpen = true
		m.links = []string{"https://a.example", "https://b.example", "https://c.example", "https://d.example", "https://e.example", "https://f.example", "https://g.example"}
		m.linksCursor = 0

		notch(t, &m, 70, 5, -1)
		if m.linksCursor != WheelRows {
			t.Errorf("the link cursor = %d, want %d", m.linksCursor, WheelRows)
		}
	})
}

// TestScrollLeavesTextPromptsAndTheComposerAlone covers the dialogs where a notch must do
// nothing, because their content is not a list a wheel can walk.
func TestScrollLeavesTextPromptsAndTheComposerAlone(t *testing.T) {
	cases := []struct {
		name string
		m    Model
	}{
		{"compose", func() Model {
			m, _ := withComposeModel(t)
			next, _ := m.beginCompose()
			return next.(Model)
		}()},
		{"search", func() Model {
			m := openInbox(t, withInbox(t, sampleMessages(3), nil))
			next, _ := m.beginSearch()
			return next.(Model)
		}()},
		{"filter", withFilterNearFull(t)},
		{"new folder", func() Model {
			m := loaded(t, 140, 40, sampleFolders(5), nil)
			next, _ := m.beginNewFolder()
			return next.(Model)
		}()},
		{"folder move", func() Model {
			// The folder pane owns this key. The target needs somewhere to move to, so the
			// tree is opened with an expanded parent.
			m := loaded(t, 140, 40, []mail.Folder{
				{Name: "INBOX", Delimiter: '/'},
				{Name: "Work", Delimiter: '/'},
				{Name: "Work/2026", Delimiter: '/'},
			}, nil)
			m.focus = focusFolders
			m.moveFolderCursorTo(m.folders[2])
			next, _ := m.beginMoveFolder()
			return next.(Model)
		}()},
		{"move", func() Model {
			// The picker needs a destination, which means a folder besides the open one.
			m := loaded(t, 140, 40, []mail.Folder{
				{Name: "INBOX", Delimiter: '/'},
				{Name: "Archive", Delimiter: '/', Attrs: []imap.MailboxAttr{imap.MailboxAttrArchive}},
			}, nil)
			m.loadMessages = fakeMessages(sampleMessages(3), nil)
			m = openInbox(t, m)
			next, _ := m.beginMove()
			return next.(Model)
		}()},
		{"confirm", func() Model {
			m := openInbox(t, withInbox(t, sampleMessages(3), nil))
			next, _ := m.beginDelete()
			return next.(Model)
		}()},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.m.navState()
			status := tc.m.status

			did := tc.m.scroll(wheelGeometry{column: 70, row: 5, direction: -1})

			if did != scrollIdle {
				t.Errorf("a notch in the %s prompt reported %v, want idle", tc.name, did)
			}
			if got := tc.m.navState(); got != before {
				t.Errorf("a notch in the %s prompt moved something: %+v -> %+v", tc.name, before, got)
			}
			if tc.m.status != status {
				t.Errorf("a notch in the %s prompt set status %q", tc.name, tc.m.status)
			}
		})
	}
}

// withFilterNearFull opens the filter over a list that fills its window, which is the state a
// stray notch would scroll if the prompt did not own the wheel.
func withFilterNearFull(t *testing.T) Model {
	t.Helper()

	m := openInbox(t, withInbox(t, sampleMessages(200), nil))
	next, _ := m.openFilter()

	return next.(Model)
}

// TestScrollAttachmentPickerWithNoBodyIsSilent covers the one guard inside the attachment
// offer, where there is nothing to list and so nothing the wheel could move.
func TestScrollAttachmentPickerWithNoBodyIsSilent(t *testing.T) {
	m := mouseSurface(t, focusReader)
	m.attachOpen = true
	m.bodies = nil

	if did := m.scroll(wheelGeometry{column: 70, row: 5, direction: -1}); did != scrollIdle {
		t.Errorf("a notch with no body reported %v, want idle", did)
	}
}

// TestWheelColumnFollowsTheLayout proves the column is the whole choice, in each layout: the
// panes are side by side, and single column has one pane, which is the focused one.
func TestWheelColumnFollowsTheLayout(t *testing.T) {
	three := sized(140, 40)

	tests := []struct {
		name   string
		m      Model
		column int
		want   panelFocus
	}{
		{"three: folders", three, 0, focusFolders},
		{"three: last folder column", three, three.layout().Folders.Width - 1, focusFolders},
		{"three: first message column", three, three.layout().Folders.Width + 1, focusMessages},
		{"three: reader", three, three.layout().Reader.X + 1, focusReader},
		{"three: past the edge", three, 1000, focusReader},
	}

	for _, tc := range tests {
		if got := tc.m.wheelColumn(tc.column); got != tc.want {
			t.Errorf("%s: column %d routes to %v, want %v", tc.name, tc.column, got, tc.want)
		}
	}

	two := sized(110, 40)
	if two.layout().Mode != ModeTwo {
		t.Fatalf("110 columns is mode %v, want two", two.layout().Mode)
	}
	if got := two.wheelColumn(5); got != focusMessages {
		t.Errorf("two columns: first column routes to %v, want messages", got)
	}
	if got := two.wheelColumn(1000); got != focusReader {
		t.Errorf("two columns: last column routes to %v, want the reader", got)
	}

	single := sized(50, 20)
	single.focus = focusReader
	if got := single.wheelColumn(10); got != focusReader {
		t.Errorf("single column: column 10 routes to %v, want the focused reader", got)
	}
	single.focus = focusMessages
	if got := single.wheelColumn(10); got != focusMessages {
		t.Errorf("single column: column 10 routes to %v, want the focused list", got)
	}
}

// TestWheelIgnoresTheRowAndUsesTheColumn pins what the wheel does with the row: nothing. A
// notch over a pane scrolls it wherever the pointer is down the shared height.
func TestWheelIgnoresTheRowAndUsesTheColumn(t *testing.T) {
	m := mouseSurface(t, focusMessages)
	at := m.layout().Messages.X + 1

	for i, row := range []int{0, 10, 22} {
		before := m.messageScroll
		m = pressMouse(t, m, wheelDown(at, row))

		if i == 0 && m.messageScroll == before {
			t.Errorf("a notch at row %d did not scroll the list", row)
		}
		if m.messageScroll > len(m.rows)-m.messageRows() {
			t.Errorf("row %d scrolled past the last full window", row)
		}
	}

	// By the third notch the window is at its last full position, which is where a list of
	// this length ends: every row below it is a valid place for the pointer.
	if m.messageScroll != len(m.rows)-m.messageRows() {
		t.Fatalf("the list stopped at %d, want its last window %d", m.messageScroll, len(m.rows)-m.messageRows())
	}
}

// TestWheelReleasesTheHintWhenThePointerIsUsedElsewhere covers the idle arm of the status
// handling: a click after the hint has been shown clears it, because the hint belongs to the
// scroll that showed it.
func TestWheelReleasesTheHintWhenThePointerIsUsedElsewhere(t *testing.T) {
	m := mouseSurface(t, focusMessages)

	// A notch that scrolls something shows the hint, and a second one keeps it.
	m = pressMouse(t, m, wheelDown(60, 2))
	if m.status != wheelGlyph {
		t.Fatalf("status = %q, want the hint first", m.status)
	}

	m = pressMouse(t, m, wheelDown(60, 2))
	if m.status != wheelGlyph {
		t.Errorf("status = %q after a second scroll, want the hint kept", m.status)
	}

	// A click says the pointer has moved on, so the hint goes, and a scroll that still works
	// does not bring it back: it has been shown once.
	click := tea.MouseMsg{X: 60, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	m = pressMouse(t, m, click)

	if m.status != "" {
		t.Errorf("status = %q after a click, want the hint cleared", m.status)
	}

	m = pressMouse(t, m, wheelUp(60, 2))
	if m.status != "" {
		t.Errorf("status = %q after scrolling past a cleared hint, want it shown once only", m.status)
	}
}

// TestWheelKeepsAnUnrelatedStatus proves the click arm only clears the wheel's own hint: a
// delete's status is not the wheel's to remove.
func TestWheelKeepsAnUnrelatedStatus(t *testing.T) {
	m := mouseSurface(t, focusMessages)
	m.status = "no message selected"

	click := tea.MouseMsg{X: 60, Y: 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	m = pressMouse(t, m, click)

	if m.status != "no message selected" {
		t.Errorf("status = %q after a click, want it untouched", m.status)
	}
}

// TestScrollCursorStepsAndReports covers the picker step on its own: five rows towards the
// larger index on a notch down, clamped at both ends, and a step that moves nothing reports
// so.
func TestScrollCursorStepsAndReports(t *testing.T) {
	cursor := 0

	if !(&Model{}).scrollCursor(20, &cursor, -1) {
		t.Error("a notch down from the first row reported no movement")
	}
	if cursor != WheelRows {
		t.Errorf("cursor = %d after a notch down, want %d", cursor, WheelRows)
	}

	if !(&Model{}).scrollCursor(20, &cursor, 1) {
		t.Error("a notch up reported no movement")
	}
	if cursor != 0 {
		t.Errorf("cursor = %d after a notch back up, want 0", cursor)
	}

	if (&Model{}).scrollCursor(20, &cursor, 1) {
		t.Error("a notch up at the first row reported movement")
	}

	cursor = 19
	if (&Model{}).scrollCursor(20, &cursor, -1) {
		t.Error("a notch down at the last row reported movement")
	}

	cursor = 0
	if (&Model{}).scrollCursor(0, &cursor, -1) {
		t.Error("a picker with no rows reported movement")
	}
}

// TestWheelDirectionMatchesThePageKeys proves the wheel and the keyboard scroll the same way:
// a notch down and ctrl+f both go towards larger indexes, a notch up and ctrl+b back.
func TestWheelDirectionMatchesThePageKeys(t *testing.T) {
	wheel := mouseSurface(t, focusMessages)
	wheel = pressMouse(t, wheel, wheelDown(wheel.layout().Messages.X+1, 1))

	keys := mouseSurface(t, focusMessages)
	keys = press(t, keys, ctrlF())

	if wheel.messageScroll != keys.messageScroll {
		t.Errorf("a notch scrolled to %d and ctrl+f to %d", wheel.messageScroll, keys.messageScroll)
	}

	wheel = pressMouse(t, wheel, wheelUp(wheel.layout().Messages.X+1, 1))
	keys = press(t, keys, ctrlB())

	if wheel.messageScroll != keys.messageScroll || wheel.messageCursor != keys.messageCursor {
		t.Errorf("the gestures disagree going back up: %d/%d vs %d/%d",
			wheel.messageScroll, wheel.messageCursor, keys.messageScroll, keys.messageCursor)
	}
}

// TestScrollReportsABlockedReaderBody covers the reader's page on a message short enough not
// to scroll: the wheel reports that it moved nothing rather than pretending it did.
func TestScrollReportsABlockedReaderBody(t *testing.T) {
	m := openSelectedBody(t, loadedBody(t, sampleMessages(1), sampleBody()))
	m.focus = focusReader

	lines, rows := len(m.readerLines(m.readerInnerWidth())), m.readerRows()
	if lines > rows {
		t.Skipf("the sample body is %d lines in %d rows, this case needs one that fits", lines, rows)
	}

	if did := m.wheel(wheelGeometry{column: 120, row: 5, direction: -1}); did != scrollBlocked {
		t.Errorf("a notch on a short body reported %v, want blocked", did)
	}
	if m.status != wheelGlyph {
		t.Errorf("status = %q after a blocked notch, want the hint", m.status)
	}
}

// TestPageKeysDoNotTypeInTheFilterPrompt is the mirror of the composer rule: the page keys are
// bindings, so a printable override types as text instead of scrolling. The prompt reads key
// types, but a rune it does not type falls through to the binding table, so the override has
// to be live on the model for this to prove anything.
func TestPageKeysDoNotTypeInTheFilterPrompt(t *testing.T) {
	m := openInbox(t, withInbox(t, sampleMessages(120), nil))

	// p ships as the mailbox's previous-thread key, so the override is a collision unless
	// it takes the key off that action first.
	keys := defaultBindings()
	keys[actionPrevThreadMessage] = []string{"["}
	keys[actionPageDown] = []string{"p"}
	m.keys = keys

	m = press(t, m, keyMsg("/"))

	if got := m.keys.resolve("p"); got != actionPageDown {
		t.Fatalf("the model resolves p to action %d, want the rebound page down", got)
	}

	before := m.messageScroll
	m = press(t, m, keyMsg("p"))

	if m.messageScroll != before {
		t.Error("a printable page_down binding scrolled the list while the filter was taking text")
	}
	if !strings.HasSuffix(m.filter, "p") {
		t.Errorf("filter = %q, want the typed p", m.filter)
	}

	// The same key with the prompt closed does page: what the check above proved was the
	// filter prompt's doing, not a binding that never took.
	m = press(t, m, namedKey("esc"))
	before = m.messageScroll
	m = press(t, m, keyMsg("p"))

	if m.messageScroll == before {
		t.Error("p did not page the list with the prompt closed, so the override is not live")
	}
}

// TestWheelPagesOnlyTheFocusedPaneInSingleColumn proves the wheel has one pane to choose in
// single-column mode, and that it is the focused one.
func TestWheelPagesOnlyTheFocusedPaneInSingleColumn(t *testing.T) {
	m := bodyThread(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 20})
	m = next.(Model)

	if m.layout().Mode != ModeSingle {
		t.Fatalf("layout mode = %v, want single column", m.layout().Mode)
	}
	m.focus = focusMessages
	m.messages = sampleMessages(100)
	m.rows = m.visibleRows()
	m.messageCursor = 0
	m.messageScroll = 0

	m.wheel(wheelGeometry{column: 10, row: 5, direction: -1})
	if m.messageScroll == 0 {
		t.Error("a notch in single-column list mode did not scroll the list")
	}
	if m.readerScroll != 0 {
		t.Errorf("a notch in single-column list mode moved the hidden reader to %d", m.readerScroll)
	}
}

// TestPageKeysDoNothingOnAnEmptyList proves a page key in a loading or empty folder leaves
// the cursor where it is, rather than pointing it at a message that is not there.
func TestPageKeysDoNothingOnAnEmptyList(t *testing.T) {
	// INBOX with no mail: the list is open and empty.
	m := openInbox(t, withInbox(t, nil, nil))
	m.focus = focusMessages
	m.messageCursor = 0
	m.messageScroll = 0

	for _, key := range []tea.KeyMsg{ctrlF(), ctrlB()} {
		after := press(t, m, key)
		if after.messageCursor != 0 || after.messageScroll != 0 {
			t.Errorf("%q on an empty list left cursor/scroll at %d/%d, want 0/0",
				key.String(), after.messageCursor, after.messageScroll)
		}
	}
}
