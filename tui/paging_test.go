package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/renderorange/chute/config"
	"github.com/renderorange/chute/mail"
)

// ctrlF builds the keypress a terminal sends for ctrl+f: control-F is byte 0x06, which
// bubbletea types as KeyCtrlF, not as a rune.
func ctrlF() tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyCtrlF}
}

// ctrlB builds the keypress for ctrl+b, byte 0x02.
func ctrlB() tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyCtrlB}
}

// pressMouse sends one mouse event to the model, the way Update receives it.
func pressMouse(t *testing.T, m Model, msg tea.MouseMsg) Model {
	t.Helper()

	next, _ := m.Update(msg)

	return next.(Model)
}

// wheelUp and wheelDown build the mouse events a one-row scroll sends: a wheel press, no
// modifier, at a column and row.
func wheelUp(column, row int) tea.MouseMsg {
	return tea.MouseMsg{
		X:      column,
		Y:      row,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelUp,
	}
}

func wheelDown(column, row int) tea.MouseMsg {
	return tea.MouseMsg{
		X:      column,
		Y:      row,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonWheelDown,
	}
}

// pagingList opens an INBOX with n messages, ending on the newest message and the list
// scrolled to its top, which is what a fresh folder load looks like.
func pagingList(t *testing.T, n int) Model {
	t.Helper()

	m := openInbox(t, withInbox(t, sampleMessages(n), nil))
	m.messageCursor = 0
	m.messageScroll = 0
	m.focus = focusMessages

	return m
}

// pagingListAt is pagingList at a chosen terminal size, for a pane whose window is taller
// than the forty-row default. The listing is loaded through Init, and the folder is opened
// by name: the key path needs the folders pane, which a tall three-column frame has not
// focused yet, and enter there would open nothing.
func pagingListAt(t *testing.T, width, height, n int) Model {
	t.Helper()

	m := sized(width, height)
	m.loadFolders = fakeFolders([]mail.Folder{{Name: "INBOX", Delimiter: '/'}}, nil)
	m.loadMessages = fakeMessages(sampleMessages(n), nil)

	cmd := m.Init()
	if cmd == nil {
		t.Fatal("Init returned no command")
	}
	m = deliver(t, m, cmd)

	next, open := m.openFolderByName("INBOX", false)
	if open == nil {
		t.Fatal("opening INBOX returned no command")
	}
	m = deliver(t, next.(Model), open)

	m.messageCursor = 0
	m.messageScroll = 0
	m.focus = focusMessages

	return m
}

// bodyThread opens a conversation of three messages with the cursor and the reader on the
// oldest one, whose body is long enough to page through. The reader never leaves that
// message: a page scrolls its text and stops at either end of it.
func bodyThread(t *testing.T) Model {
	t.Helper()

	parent := threadMessage(1, "parent subject", "<p>", 1)
	reply := threadMessage(2, "reply subject", "<r>", 2, "<p>")
	reply2 := threadMessage(3, "reply two subject", "<r2>", 3, "<r>")

	long := strings.Repeat("line of the body that is long enough to scroll\n", 300)

	m := loadedBody(t, []mail.Message{parent, reply, reply2}, sampleBody())
	m.loadBody = fakeBody(&mail.Body{Text: long}, nil)
	m.focus = focusReader
	m.messageCursor = 0
	m.bodies = map[bodyKey]*mail.Body{m.selectedBodyKey(): {Text: long}}

	return m
}

// TestPageKeysAreBoundToCtrlFAndCtrlB pins the keys the user asked for and the cursor
// keys they replace: PgDn and PgUp arrive as ctrl+f and ctrl+b in terminals that do not
// translate them, so binding those bytes covers both spellings.
func TestPageKeysAreBoundToCtrlFAndCtrlB(t *testing.T) {
	keys := config.KeyDefaults()
	b := defaultBindings()

	for name, want := range map[string][]string{"page_down": {"ctrl+f", "pgdown"}, "page_up": {"ctrl+b", "pgup"}} {
		if strings.Join(keys[name], " ") != strings.Join(want, " ") {
			t.Errorf("[keys] %s = %v, want %v", name, keys[name], want)
		}
	}

	if got := b.resolve("ctrl+f"); got != actionPageDown {
		t.Errorf("ctrl+f resolves to action %d, want page down", got)
	}
	if got := b.resolve("ctrl+b"); got != actionPageUp {
		t.Errorf("ctrl+b resolves to action %d, want page up", got)
	}
	if got := b.resolve(namedKey("pgdown").String()); got != actionPageDown {
		t.Errorf("pagedown keypress (%q) resolves to action %d, want page down", namedKey("pgdown").String(), got)
	}
	if got := b.resolve("ctrl+d"); got != actionNone {
		t.Errorf("ctrl+d is bound to action %d: the composer's send key must not page", got)
	}

	// bubbletea's String form must be the spelling [keys] uses, or a user who rebinds
	// page_down to another key would be writing a name the table cannot match.
	if got := namedKey("ctrl+f").String(); got != "ctrl+f" {
		t.Errorf("the ctrl+f keypress prints as %q, want \"ctrl+f\"", got)
	}
	if got := namedKey("ctrl+b").String(); got != "ctrl+b" {
		t.Errorf("the ctrl+b keypress prints as %q, want \"ctrl+b\"", got)
	}
}

// TestCtrlFPagesTheMessageList proves the list scrolls by almost a full window, not a row:
// the window moves a page and the highlighted row lands on the new last visible one, so the
// same key lands back where it started when paged up.
func TestCtrlFPagesTheMessageList(t *testing.T) {
	m := pagingListAt(t, 140, 60, 200)

	page := pageRows(m.messageRows())
	m = press(t, m, ctrlF())

	if m.messageScroll != page {
		t.Errorf("scroll after ctrl+f = %d, want the window one page down at %d", m.messageScroll, page)
	}
	if want := m.messageScroll + m.messageRows() - 1; m.messageCursor != want {
		t.Errorf("cursor after ctrl+f = %d, want the new last visible row %d", m.messageCursor, want)
	}
	if m.readerScroll != 0 {
		t.Errorf("readerScroll = %d after paging: the wheel would jump back to the top", m.readerScroll)
	}

	// A second page adds another page to the window, not another row.
	m = press(t, m, ctrlF())
	if m.messageScroll != 2*page {
		t.Errorf("scroll after two pages = %d, want %d", m.messageScroll, 2*page)
	}

	m = press(t, m, ctrlB())
	if m.messageScroll != page {
		t.Errorf("scroll after ctrl+b = %d, want back at %d", m.messageScroll, page)
	}

	m = press(t, m, ctrlB())
	if m.messageScroll != 0 || m.messageCursor != 0 {
		t.Errorf("ctrl+b left cursor/scroll at %d/%d, want the top", m.messageCursor, m.messageScroll)
	}
}

// TestPageDownStopsOnTheLastRows proves a page near the end lands on the last row with a
// full window, instead of the cursor stopping at the top of an empty tail.
func TestPageDownStopsOnTheLastRows(t *testing.T) {
	m := pagingList(t, 60)

	for i := 0; i < 20; i++ {
		m = press(t, m, ctrlF())
	}

	if want := len(m.rows) - 1; m.messageCursor != want {
		t.Errorf("cursor = %d after paging past the end, want the last row %d", m.messageCursor, want)
	}
	if want := len(m.rows) - m.messageRows(); m.messageScroll != want {
		t.Errorf("scroll = %d at the end, want %d so the window is full", m.messageScroll, want)
	}
}

// TestCtrlFPagesTheFolderPane covers the same key in the folder tree.
func TestCtrlFPagesTheFolderPane(t *testing.T) {
	m := loaded(t, 140, 40, sampleFolders(60), nil)
	m.focus = focusFolders

	m = press(t, m, ctrlF())

	page := pageRows(m.folderRows())
	if m.folderCursor != page {
		t.Errorf("folder cursor after ctrl+f = %d, want %d", m.folderCursor, page)
	}

	m = press(t, m, ctrlB())
	if m.folderCursor != 0 {
		t.Errorf("folder cursor after ctrl+b = %d, want 0", m.folderCursor)
	}
}

// TestCtrlFReadsPastTheEndOfTheReader is the behaviour that makes the reader scroll fast
// without skipping mail: while the body has more below, the page scrolls it and the
// TestCtrlFPagesTheReaderBody proves the reader page scrolls the text by almost a window and
// then stops: the last page is the last screen of the body, and pressing on does nothing.
func TestCtrlFPagesTheReaderBody(t *testing.T) {
	// A tall terminal, so the body opens with something below the fold to page through.
	m := bodyThread(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 60})
	m = next.(Model)

	if m.messageCursor != 0 {
		t.Fatalf("cursor = %d, want the oldest message expanded", m.messageCursor)
	}
	// The body has to be longer than its window, or there is nothing to page.
	lines, rows := len(m.readerLines(m.readerInnerWidth())), m.readerRows()
	if lines <= rows+pageRows(rows) {
		t.Fatalf("the body is %d lines in %d rows, too short to page twice", lines, rows)
	}

	firstPage := pageRows(rows)

	m = press(t, m, ctrlF())
	if m.readerScroll != firstPage {
		t.Fatalf("readerScroll = %d after one page, want %d", m.readerScroll, firstPage)
	}

	// Walk to the end of the body. The cursor never moves: a page presses on the same text.
	for m.readerScroll < lines-rows {
		before := m.readerScroll
		m = press(t, m, ctrlF())
		if m.messageCursor != 0 {
			t.Fatalf("the cursor left the body for message %d", m.messageCursor)
		}
		if m.readerScroll <= before {
			t.Fatalf("the reader stayed at %d with %d lines left to show", before, lines-rows-before)
		}
	}

	last := len(m.readerLines(m.readerInnerWidth())) - m.readerRows()
	if m.readerScroll != last {
		t.Fatalf("readerScroll = %d at the end, want the last page %d", m.readerScroll, last)
	}

	// At the end a page up read is nothing, not the next message.
	again := press(t, m, ctrlF())
	if again.messageCursor != 0 {
		t.Errorf("ctrl+f at the end of the body moved to message %d", again.messageCursor)
	}
	if again.readerScroll != last {
		t.Errorf("ctrl+f at the end of the body moved the reader to %d", again.readerScroll)
	}

	// Back up a page and to the top, and no further.
	m = press(t, m, ctrlB())
	if m.readerScroll != max(0, last-pageRows(m.readerRows())) {
		t.Errorf("readerScroll = %d after a page up, want %d", m.readerScroll, max(0, last-pageRows(m.readerRows())))
	}
	for m.readerScroll > 0 {
		m = press(t, m, ctrlB())
	}
	top := press(t, m, ctrlB())
	if top.readerScroll != 0 || top.messageCursor != 0 {
		t.Errorf("ctrl+b at the top went to scroll %d, message %d", top.readerScroll, top.messageCursor)
	}
}

// TestPagingStopsAtTheConversationEnds keeps the boundary honest in the other direction: a
// page in the reader never leaves the message, so neither end of the conversation is
// reachable through the reader pane's page keys.
func TestPagingStopsAtTheConversationEnds(t *testing.T) {
	m := bodyThread(t)
	m.messageCursor = len(m.rows) - 1
	m.readerScroll = 999

	m = press(t, m, ctrlF())
	if m.messageCursor != len(m.rows)-1 {
		t.Errorf("ctrl+f passed the last reply to row %d", m.messageCursor)
	}

	m.messageCursor = 0
	m.readerScroll = 0
	m = press(t, m, ctrlB())
	if m.messageCursor != 0 {
		t.Errorf("ctrl+b passed the first message to row %d", m.messageCursor)
	}
}

// TestPagingInSingleModeStillMovesTheReader covers the one-row reader: there the keyboard
// must still make progress, or the page key would look dead.
func TestPagingInSingleModeStillMovesTheReader(t *testing.T) {
	m := bodyThread(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 50, Height: 40})
	m = next.(Model)

	if m.focus != focusReader {
		t.Fatalf("focus = %v, want the reader kept through the resize", m.focus)
	}
	if m.layout().Mode != ModeSingle {
		t.Fatalf("layout mode = %v, want single column", m.layout().Mode)
	}

	m = press(t, m, ctrlF())
	if m.readerScroll == 0 {
		t.Error("ctrl+f did not move the reader in single-column mode")
	}

	m = press(t, m, ctrlB())
	if m.readerScroll != 0 {
		t.Errorf("readerScroll = %d after ctrl+b, want 0", m.readerScroll)
	}
}

// TestHelpPagesWithTheSameKeys proves the overlay honours the page keys as well. It is
// drawn at a height where the whole map is taller than the body it opens with, so there is
// always one page to turn.
func TestHelpPagesWithTheSameKeys(t *testing.T) {
	m := openHelp(t, sized(60, 44))

	if m.helpMaxScroll() == 0 {
		t.Fatalf("help at 60x44 has nothing to page: %d lines in %d rows", len(m.helpLines()), m.helpBodyHeight())
	}

	m = press(t, m, ctrlF())
	if m.helpScroll == 0 {
		t.Fatal("ctrl+f did not page the help overlay")
	}

	if again := press(t, m, ctrlB()); again.helpScroll != 0 {
		t.Errorf("helpScroll = %d after ctrl+b, want 0", again.helpScroll)
	}
}

// TestSettingsPagesWithTheSameKeys covers the report modal.
func TestSettingsPagesWithTheSameKeys(t *testing.T) {
	m := loaded(t, 60, 24, []mail.Folder{{Name: "INBOX", Delimiter: '/'}}, nil)
	m = openInboxAnyMode(t, m)
	m = press(t, m, keyMsg(","))

	m = press(t, m, ctrlF())
	if m.settingsScroll == 0 {
		t.Fatal("ctrl+f did not page the settings report")
	}
	if m.settingsScroll > m.settingsMaxScroll() {
		t.Errorf("settingsScroll = %d, past the last page %d", m.settingsScroll, m.settingsMaxScroll())
	}

	m = press(t, m, ctrlB())
	if m.settingsScroll != 0 {
		t.Errorf("settingsScroll = %d after ctrl+b, want 0", m.settingsScroll)
	}
}

// TestWheelPicksThePaneUnderThePointer proves the wheel routes by column: a notch in one
// pane's columns moves that pane and leaves the others alone. The message list focused
// point is a scroll, not a cursor, so its window is what moves.
func TestWheelPicksThePaneUnderThePointer(t *testing.T) {
	m := pagingListAt(t, 140, 60, 120)
	layout := m.layout()

	if layout.Mode != ModeThree {
		t.Fatalf("layout mode = %v, want three panes", layout.Mode)
	}

	// Over the list: it scrolls.
	m = pressMouse(t, m, wheelDown(layout.Messages.X+1, 1))
	if m.messageScroll == 0 {
		t.Fatal("a notch over the list did not scroll it")
	}

	// Over the reader: the list holds still.
	messageBefore, scrollBefore := m.messageCursor, m.messageScroll
	m = pressMouse(t, m, wheelDown(layout.Reader.X+1, 1))
	if m.messageCursor != messageBefore || m.messageScroll != scrollBefore {
		t.Errorf("a notch over the reader moved the list: %d/%d -> %d/%d",
			messageBefore, scrollBefore, m.messageCursor, m.messageScroll)
	}
}

// TestWheelMovesTheFoldersPane covers the wheel's two surfaces under the two dialogs that are
// open in ordinary use: the folder column reaches the folder picker, and the list column
// reaches the message list under it. The accounts dialog is checked first in the routing, so
// a picker is moved here with that dialog switched off.
func TestWheelMovesTheFoldersPane(t *testing.T) {
	m := loaded(t, 140, 40, sampleFolders(40), nil)
	m.focus = focusMessages
	m.foldersOpen = true
	m.folderOverlayCursor = 0
	m.accountsOpen = false

	m.wheel(wheelGeometry{column: m.layout().Folders.X, row: 1, direction: -1})
	if m.folderOverlayCursor != WheelRows {
		t.Fatalf("folder picker cursor = %d after a notch over the folder column, want %d", m.folderOverlayCursor, WheelRows)
	}
	if m.messageScroll != 0 {
		t.Error("a notch over the folders column also moved the message list")
	}

	// Over the list's column, the list scrolls.
	p := pagingListAt(t, 140, 60, 120)
	p = pressMouse(t, p, wheelDown(m.layout().Messages.X+1, 1))
	if p.messageScroll == 0 {
		t.Error("a notch over the list column did not scroll the list")
	}
}

// TestWheelPagesTheList proves one notch is a page, not a row: it reuses the page the keys
// scroll, so the two gestures stay together.
func TestWheelPagesTheList(t *testing.T) {
	m := pagingListAt(t, 140, 60, 120)
	layout := m.layout()

	m = pressMouse(t, m, wheelDown(layout.Messages.X+1, 1))

	page := pageRows(m.messageRows())
	if m.messageScroll != page {
		t.Errorf("one notch scrolled the window to %d, want a page of %d", m.messageScroll, page)
	}

	m = pressMouse(t, m, wheelUp(layout.Messages.X+1, 1))
	if m.messageScroll != 0 || m.messageCursor != 0 {
		t.Errorf("the notch back left cursor/scroll at %d/%d, want 0/0", m.messageCursor, m.messageScroll)
	}
}

// TestWheelStepsPickersByRows covers the pickers: a cursor is not a window, so a notch
// steps WheelRows rather than a page. The accounts dialog is checked first in the routing,
// so this moves the folder picker with that dialog switched off.
func TestWheelStepsPickersByRows(t *testing.T) {
	m := loaded(t, 140, 60, sampleFolders(30), nil)
	m.focus = focusMessages
	m.foldersOpen = true
	m.folderOverlayCursor = 0
	m.accountsOpen = false

	m.wheel(wheelGeometry{column: 70, row: 50, direction: -1})
	if m.folderOverlayCursor != WheelRows {
		t.Fatalf("folder picker cursor = %d after a notch, want %d", m.folderOverlayCursor, WheelRows)
	}

	m.wheel(wheelGeometry{column: 70, row: 50, direction: 1})
	if m.folderOverlayCursor != 0 {
		t.Errorf("folder picker cursor = %d after the notch back, want 0", m.folderOverlayCursor)
	}
}

// TestWheelDismissesTheSplash covers the startup screen: a key dismisses it, so the wheel
// must too rather than scrolling a pane the user cannot see.
func TestWheelDismissesTheSplash(t *testing.T) {
	m := sized(140, 40)
	m.splash = true

	m = pressMouse(t, m, wheelDown(5, 5))
	if m.splash {
		t.Error("the wheel did not dismiss the splash")
	}
	if m.wheelSeen {
		t.Error("dismissing the splash showed the paging hint")
	}
}

// TestWheelScrollsDialogsWhereverThePointerIs proves a dialog is one scrolling surface: the
// wheel scrolls the dialog, not the pane hidden beneath, wherever the pointer is over it.
func TestWheelScrollsDialogsWhereverThePointerIs(t *testing.T) {
	// Tall enough for the whole dialog: the wheel must aim at the dialog, not at whatever
	// column it happens to land in.
	m := openHelp(t, sized(60, 44))

	m = pressMouse(t, m, wheelDown(ContentWidth(m.width)/2, 1))
	if m.helpScroll == 0 {
		t.Fatal("a notch did not page the help overlay")
	}
	if m.helpScroll > m.helpMaxScroll() {
		t.Errorf("helpScroll = %d, past the last page %d", m.helpScroll, m.helpMaxScroll())
	}
	if m.folderCursor != 0 || m.messageCursor != 0 {
		t.Errorf("the notch moved a pane under the dialog: folder %d, message %d", m.folderCursor, m.messageCursor)
	}
}

// TestWheelLeavesTextPromptsAlone covers the guards: a prompt taking text owns the wheel.
func TestWheelLeavesTextPromptsAlone(t *testing.T) {
	m := typeQuery(t, withFilter(t), "abc")

	before := m.navState()
	m = pressMouse(t, m, wheelDown(1, 1))

	if got := m.navState(); got != before {
		t.Errorf("the wheel moved something in the filter prompt: %+v -> %+v", before, got)
	}
	if m.filter != "abc" {
		t.Errorf("filter = %q after a notch, want the query untouched", m.filter)
	}
	if m.wheelSeen || m.status != "" {
		t.Errorf("the wheel in a text prompt left status %q, want none", m.status)
	}
}

// TestWheelClickIsNotAScroll proves a plain click is left alone: the terminal's own
// click-to-select and the wheel share one reporting mode, and a click must not move a
// pane or be swallowed.
func TestWheelClickIsNotAScroll(t *testing.T) {
	m := pagingList(t, 60)

	before := m.navState()
	click := tea.MouseMsg{X: 60, Y: 3, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}
	m = pressMouse(t, m, click)

	if got := m.navState(); got != before {
		t.Errorf("a click moved a pane: %+v -> %+v", before, got)
	}
}

// TestBlockedWheelSaysWhichKeysPage is the discoverability repair for a wheel the app
// sees but cannot move: instead of a silent no-op the status names the page keys.
func TestBlockedWheelSaysWhichKeysPage(t *testing.T) {
	m := loaded(t, 140, 40, sampleFolders(5), nil)
	m.focus = focusFolders
	m.folderCursor = 0

	m = pressMouse(t, m, wheelUp(1, 1))
	if m.status != wheelGlyph {
		t.Errorf("status = %q after a notch at the top, want the paging hint", m.status)
	}
	if !strings.Contains(m.status, "ctrl+f") {
		t.Errorf("status = %q does not name the page key", m.status)
	}
}

// TestWheelHintIsShownOnce proves the hint does not keep replacing the status bar: the
// first scroll of the session says it, and later scrolls stay quiet. A blocked notch
// still says it every time: a wheel that cannot move has nothing else to show the user.
func TestWheelHintIsShownOnce(t *testing.T) {
	m := pagingListAt(t, 140, 60, 120)
	at := m.layout().Messages.X + 1

	m = pressMouse(t, m, wheelDown(at, 1))
	if m.status != wheelGlyph {
		t.Fatalf("status = %q after the first notch, want the paging hint", m.status)
	}

	m.status = "moved"
	m = pressMouse(t, m, wheelDown(at, 1))
	if m.status != "moved" {
		t.Errorf("status = %q after a second notch, want the hint shown once only", m.status)
	}

	// At the bottom every notch is blocked, and every one says why.
	for m.messageScroll != len(m.rows)-m.messageRows() {
		m = pressMouse(t, m, wheelDown(at, 1))
	}
	m = pressMouse(t, m, wheelDown(at, 1))
	if m.status != wheelGlyph {
		t.Errorf("status = %q for a blocked notch, want the key hint", m.status)
	}
}

// TestPageKeysHintThePagingKeys proves the keyboard gesture earns the same one-time hint:
// where the terminal reads the wheel itself, ctrl+f is the only way in.
func TestPageKeysHintThePagingKeys(t *testing.T) {
	m := pagingList(t, 60)

	m = press(t, m, ctrlF())
	if m.status != wheelGlyph {
		t.Errorf("status = %q after the first page, want the paging hint", m.status)
	}
}

// TestPageThroughLeavesTwoRowsOfContext keeps the page distance honest: almost a window,
// so the reader can still see where the next screen starts.
func TestPageThroughLeavesTwoRowsOfContext(t *testing.T) {
	for _, rows := range []int{10, 14, 20, 40} {
		if got, want := pageRows(rows), rows*5/6; got < want {
			t.Errorf("pageRows(%d) = %d, want at least %d", rows, got, want)
		}
		if got := pageRows(rows); got >= rows {
			t.Errorf("pageRows(%d) = %d, a page must be shorter than the window", rows, got)
		}
	}

	if got := pageRows(1); got != 1 {
		t.Errorf("pageRows(1) = %d, want 1 so a one-row pane still moves", got)
	}
}
