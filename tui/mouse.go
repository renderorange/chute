package tui

import tea "github.com/charmbracelet/bubbletea"

// wheelGlyph names the paging keys, for the one-time hint the first scroll leaves in the
// status bar. The footer deliberately stays at its five mistake-preventing hints, and ?
// is only useful if the user thinks to press it; a gesture nobody can discover any other
// way says once where the rest of the map is.
const wheelGlyph = "ctrl+f/ctrl+b:page  ?:keys"

// wheelGeometry is the part of a mouse event scrolling needs: the wheel's direction, and
// the column the pointer is over. Keeping it a value rather than tea.MouseMsg lets a test
// scroll a pane without a terminal.
type wheelGeometry struct {
	column int
	row    int

	// fromKeyboard marks a page the keys sent, which has no pointer column and goes to the
	// focused pane.
	fromKeyboard bool
	// direction is -1 for a notch down and 1 for a notch up, the same sense pageFocus
	// uses, so the wheel and the page keys cannot scroll opposite ways.
	direction int
}

// scrolled is what one wheel notch did, for deciding what the status bar should say.
type scrolled int

const (
	// scrollIdle is a click or a release, or a text field that owns the wheel. They are
	// ordinary events, so they leave the status alone.
	scrollIdle scrolled = iota

	scrollPaged

	// scrollBlocked is a notch that moved nothing because the surface is already at
	// that end, or has nothing to scroll. It cannot be ignored: a user whose wheel
	// sends events gets no feedback at all from a page that cannot move, which is why
	// this one status names the keys and the first-time hint.
	scrollBlocked
)

// pageScrolled maps a panel helper's "did it move" onto the wheel's three outcomes.
func pageScrolled(moved bool) scrolled {
	if moved {
		return scrollPaged
	}

	return scrollBlocked
}

// handleMouse scrolls the pane under the wheel.
//
// A dialog is a single scrolling surface, so the wheel scrolls it wherever the pointer
// is: routing it to a pane hidden under the dialog would move something the user cannot
// see. The main view routes by column, because the three panes are side by side and the
// pointer is the only thing that says which one the user means.
//
// A click is not a wheel event and is passed over, so the terminal's own click-to-select
// keeps working.
func (m Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if pointerIgnored(msg) {
		return m, nil
	}

	var direction int

	switch msg.Button {
	case tea.MouseButtonWheelUp:
		direction = 1
	case tea.MouseButtonWheelDown:
		direction = -1
	default:
		// Any other press is the terminal's to handle, but it says the pointer has moved
		// on to something else, so the wheel's hint is no longer what the user is reading.
		if msg.Action == tea.MouseActionPress && m.status == wheelGlyph {
			m.status = ""
		}

		return m, nil
	}

	m.wheel(wheelGeometry{column: msg.X, row: msg.Y, direction: direction})

	return m, nil
}

// pointerIgnored reports a mouse event that is not the pointer doing something: a keypad or
// keyboard pseudo-key reported through the mouse channel, which arrives with its own key
// type and no button of its own. A terminal sending those must not lose a keypress to the
// wheel, and worse, must not have the event move a pane.
func pointerIgnored(msg tea.MouseMsg) bool {
	switch msg.Button {
	case tea.MouseButtonWheelUp, tea.MouseButtonWheelDown,
		tea.MouseButtonWheelLeft, tea.MouseButtonWheelRight,
		tea.MouseButtonLeft, tea.MouseButtonMiddle, tea.MouseButtonRight,
		tea.MouseButtonBackward, tea.MouseButtonForward:
		return false
	}

	return true
}

// wheel applies one notch to the surface it names and returns what it did.
func (m *Model) wheel(wheel wheelGeometry) scrolled {
	// The splash consumes the first keypress, so the wheel dismisses it too rather than
	// scrolling a pane the user cannot see yet.
	if m.splash {
		m.splash = false

		return scrollIdle
	}

	did := m.scroll(wheel)

	switch did {
	case scrollPaged:
		m.rememberWheel()
	case scrollBlocked:
		// A page that cannot move has nothing else to show the user, so it says which
		// keys do the job.
		m.status = wheelGlyph
		m.rememberWheel()
	}

	return did
}

// scroll routes one wheel notch to the surface that owns the wheel. The surface is the
// same one the page keys act on, so the wheel and ctrl+f cannot disagree about what a page
// is.
//
// A geometry with no column is the keyboard's: the page keys arrive this way when the
// terminal reports a key through the mouse channel, and they go to the focused pane. Zero is
// a real column otherwise, and the folders live there, so the two can share one struct only
// because the keyboard is the only caller with no pointer.
func (m *Model) scroll(wheel wheelGeometry) scrolled {
	switch {
	case m.helpOpen:
		return pageScrolled(m.scrollHelp(wheel.direction))
	case m.settingsOpen:
		return pageScrolled(m.scrollSettings(wheel.direction))
	case m.compose != nil, m.searchOpen, m.filterOpen,
		m.newFolderOpen, m.folderMoveOpen, m.moveOpen, m.confirmOpen:
		// A text field, a prompt or an answer owns these: the wheel must not move a
		// draft, a dialog the user cannot see a change in, or an answer.
		return scrollIdle
	case m.accountsOpen:
		return pageScrolled(m.scrollCursor(len(m.cfg.Accounts), &m.accountCursor, wheel.direction))
	case m.foldersOpen:
		return pageScrolled(m.scrollCursor(len(m.folders), &m.folderOverlayCursor, wheel.direction))
	case m.attachOpen:
		body, ok := m.bodyFor(m.selectedBodyKey())
		if !ok {
			// Nothing is open to attach from: the picker has nothing to move either, and
			// the wheel stays silent rather than naming a key that does not apply.
			return scrollIdle
		}

		return pageScrolled(m.scrollCursor(len(body.Attachments), &m.attachCursor, wheel.direction))
	case m.linksOpen:
		return pageScrolled(m.scrollCursor(len(m.links), &m.linksCursor, wheel.direction))
	}

	column := wheel.column
	if wheel.fromKeyboard {
		return pageScrolled(m.scrollPane(m.focus, wheel.direction))
	}

	return pageScrolled(m.scrollPane(m.wheelColumn(column), wheel.direction))
}

// scrollPane pages one pane and reports whether it moved.
func (m *Model) scrollPane(focus panelFocus, direction int) bool {
	switch focus {
	case focusFolders:
		return m.scrollFolders(direction)
	case focusMessages:
		return m.scrollMessages(direction)
	default:
		return m.scrollReader(direction)
	}
}

// scrollCursor moves a picker cursor and reports whether it moved. A picker is a cursor,
// not a window, so one notch steps WheelRows rows.
func (m *Model) scrollCursor(count int, cursor *int, direction int) bool {
	if count == 0 {
		return false
	}

	// The step is towards the larger index on a notch down, whatever sign callers use for
	// "down", so one arrow value here cannot silently turn the wheel round.
	step := WheelRows
	if direction > 0 {
		step = -WheelRows
	}

	before := *cursor
	*cursor = clamp(*cursor+step, 0, count-1)

	return *cursor != before
}

// scrollFolders moves the folder selection a page and reports whether it moved.
func (m *Model) scrollFolders(direction int) bool {
	before := m.folderCursor
	m.pageFolders(direction)

	return m.folderCursor != before
}

// scrollMessages moves the list a page and reports whether it moved.
func (m *Model) scrollMessages(direction int) bool {
	before := m.messageCursor
	m.pageMessages(direction)

	return m.messageCursor != before
}

// scrollReader scrolls the body a page and reports whether the reader moved.
func (m *Model) scrollReader(direction int) bool {
	before := m.readerScroll
	m.pageReader(direction)

	return m.readerScroll != before
}

// rememberWheel shows the paging hint once, on the first scroll of a session.
func (m *Model) rememberWheel() {
	if m.wheelSeen {
		return
	}

	m.wheelSeen = true
	m.status = wheelGlyph
}

// wheelColumn is the pane the pointer is over, or the focused pane when the column is in
// no pane. The column is the whole choice: the panes are side by side and the row only
// says how far down the shared height the pointer is.
func (m Model) wheelColumn(column int) panelFocus {
	layout := m.layout()

	switch layout.Mode {
	case ModeThree:
		switch {
		case column < layout.Folders.X+layout.Folders.Width:
			return focusFolders
		case column < layout.Messages.X+layout.Messages.Width:
			return focusMessages
		default:
			return focusReader
		}
	case ModeTwo:
		switch {
		case column < layout.Messages.Width:
			return focusMessages
		default:
			return focusReader
		}
	}

	// Single column: one pane is on screen, and it is the focused one.
	return m.focus
}
