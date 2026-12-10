package tui

import tea "github.com/charmbracelet/bubbletea"

// PageThrough is the share of a pane's height that page_down, ctrl+f, page_up, ctrl+b and
// one mouse-wheel notch scroll. The list panes round it to whole rows; the reader keeps
// the same share, so its step depends on the terminal. A little under one window is what
// leaves context on screen between two pages.
const PageThrough = 5.0 / 6.0

// WheelRows is how many rows one mouse-wheel notch scrolls in a picker, which is a cursor
// rather than a window. Five rows is what makes a wheel feel like a wheel and not like a row
// per click. A notch in the list, the folder tree or the reader scrolls a page instead.
const WheelRows = 5

// pageRows turns a pane height into the rows one list page scrolls, rounded to nearest so
// five sixths of 14 rows is 12 and of 3 rows is 3. Every pane height is at least 1 (see
// messageRows, folderRows and readerRows), so the step is never 0.
func pageRows(rows int) int {
	return max(1, int(float64(rows)*PageThrough+0.5))
}

// pageFocus moves the focused pane one page in direction: negative down, positive up. It
// is the keyboard's half of "scroll quickly through the pane content"; the wheel routes to
// the same panel helpers, so the two gestures cannot drift apart.
func (m Model) pageFocus(direction int) (tea.Model, tea.Cmd) {
	// The page keys go through the wheel's own path, so the two cannot scroll different
	// distances or disagree about the edges, and so a page key the terminal reports through
	// the mouse channel lands on the focused pane rather than on the folders column.
	m.wheel(wheelGeometry{direction: direction, fromKeyboard: true})

	return m, nil
}

// pageFolders moves the folder cursor a page. A pane with nothing to scroll leaves the
// cursor alone rather than jumping to its last row.
func (m *Model) pageFolders(direction int) {
	m.moveFolderCursorAt(m.folderCursor - direction*pageRows(m.folderRows()))
}

// pageMessages moves the list a page. The page scrolls the window, not only the cursor,
// which is what makes it faster than pressing down repeatedly.
//
// The window moves most of a page, and the cursor stays inside it: the new last visible row
// going down, the new first row coming up. The reader keeps its place, because a scroll step
// is not a change of message. A page never lands on a row it has not scrolled into view, so
// the same key that moved it down moves it back up.
func (m *Model) pageMessages(direction int) {
	// An empty list is a folder that is loading or holds no mail: a page has no row to
	// land on, and moving the cursor would point at a message that is not there.
	if len(m.rows) == 0 {
		return
	}

	rows := len(m.rows)
	visible := m.messageRows()
	page := pageRows(visible)

	if direction < 0 {
		m.messageScroll = min(m.messageScroll+page, max(0, rows-visible))
		m.messageCursor = min(m.messageScroll+visible-1, rows-1)

		return
	}

	m.messageScroll = max(m.messageScroll-page, 0)
	m.messageCursor = m.messageScroll
}

// pageReader pages the reader body in direction: negative down, positive up. It stops at
// the body's first and last page, like the arrow keys stop at its lines: a page presses on
// the same text, it does not decide the reader has finished and pick another message. Moving
// on is n, p or enter, which say so. moveReaderScroll does the clamping, so a page at an end
// simply leaves the offset where it is.
func (m *Model) pageReader(direction int) {
	m.moveReaderScroll(-direction * max(pageRows(m.readerRows()), 1))
}

// readerCanPage reports whether a page in direction reveals more of the reader body. A
// body shorter than its window cannot, and neither can a body already at that end.
func (m Model) readerCanPage(direction int) bool {
	total := len(m.readerLines(m.readerInnerWidth()))

	last := max(0, total-m.readerRows())
	if direction < 0 {
		return m.readerScroll < last
	}

	return m.readerScroll > 0
}
