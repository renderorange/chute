package tui

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/aymanbagabas/go-osc52/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/renderorange/chute/mail"
)

// TestJoinLinks is #107 stated as a table: a URL that a mailer wrapped across
// lines is put back together, and a complete URL followed by ordinary prose is
// left alone.
func TestJoinLinks(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "path split at a separator",
			in:   "see https://example.com/a/very/long\n/path now",
			want: "see https://example.com/a/very/long/path now",
		},
		{
			name: "query split at the ampersand",
			in:   "https://example.com/a?one=1\n&two=2",
			want: "https://example.com/a?one=1&two=2",
		},
		{
			name: "two continuations",
			in:   "https://example.com/a\n/b\n/c",
			want: "https://example.com/a/b/c",
		},
		{
			name: "crlf",
			in:   "https://example.com/a\r\n/b",
			want: "https://example.com/a/b",
		},
		{
			name: "a complete link followed by prose",
			in:   "https://example.com\nThanks",
			want: "https://example.com\nThanks",
		},
		{
			name: "a sentence-ending link followed by prose",
			in:   "https://example.com/a.\nThanks",
			want: "https://example.com/a.\nThanks",
		},
		{
			name: "a quote marker is not a continuation",
			in:   "> https://example.com/a\n> /b",
			want: "> https://example.com/a\n> /b",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := joinLinks(tc.in); got != tc.want {
				t.Errorf("joinLinks(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestLinksFromText pins the list the picker copies: wrapped links are joined,
// trailing sentence punctuation is not part of the URL, and a repeated link is
// listed once.
func TestLinksFromText(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []string
	}{
		{
			name: "two links, one wrapped",
			in:   "go to https://example.com/a\n/b?x=1 now, or https://other.example/x.",
			want: []string{"https://example.com/a/b?x=1", "https://other.example/x"},
		},
		{
			name: "deduplicated",
			in:   "https://a.example and https://a.example",
			want: []string{"https://a.example"},
		},
		{
			name: "scheme is case-insensitive",
			in:   "HTTPS://example.com/a",
			want: []string{"HTTPS://example.com/a"},
		},
		{
			name: "no links",
			in:   "plain text with no address",
			want: nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := linksFromText(tc.in)
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("linksFromText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// linksModel opens a message whose body carries the given text.
func linksModel(t *testing.T, text string) Model {
	t.Helper()

	return openSelectedBody(t, loadedBody(t, sampleMessages(1), &mail.Body{Text: text}))
}

// TestLinksKeyOpensThePicker proves l is the reader's way into the link list.
func TestLinksKeyOpensThePicker(t *testing.T) {
	m := linksModel(t, "one https://example.com/a and https://example.com/b")

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)

	if !m.linksOpen {
		t.Fatal("l did not open the link picker")
	}
	if len(m.links) != 2 {
		t.Fatalf("links = %q, want two", m.links)
	}
	if m.linksCursor != 0 {
		t.Errorf("cursor = %d, want 0", m.linksCursor)
	}
	view := m.View()
	for _, want := range []string{"links", "https://example.com/a", "https://example.com/b", "copy"} {
		if !strings.Contains(view, want) {
			t.Errorf("picker view missing %q:\n%s", want, view)
		}
	}
}

// TestLinksKeyWithoutALoadedBody refuses early instead of opening an empty list.
func TestLinksKeyWithoutALoadedBody(t *testing.T) {
	m := loadedBody(t, sampleMessages(1), &mail.Body{Text: "https://example.com"})

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)

	if m.linksOpen {
		t.Error("l opened the picker before the body was loaded")
	}
	if m.status == "" {
		t.Error("l produced no status message")
	}
}

// TestLinksKeyWithNoLinks says so rather than showing an empty modal.
func TestLinksKeyWithNoLinks(t *testing.T) {
	m := linksModel(t, "plain text with no address")

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)

	if m.linksOpen {
		t.Error("l opened the picker with no links")
	}
	if !strings.Contains(m.status, "no links") {
		t.Errorf("status = %q, want the no-links message", m.status)
	}
}

// TestLinksPickerCopiesTheSelectedLink proves enter hands the whole, joined URL
// to the clipboard command, whatever the pane width.
func TestLinksPickerCopiesTheSelectedLink(t *testing.T) {
	m := linksModel(t, "one https://example.com/a and https://example.com/b")

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)
	next, _ = m.Update(namedKey("down"))
	m = next.(Model)

	var copied bytes.Buffer
	m.clipboard = &copied

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	if m.linksOpen {
		t.Error("enter left the picker open")
	}
	if m.status != "link copied" {
		t.Errorf("status = %q, want %q", m.status, "link copied")
	}
	if cmd == nil {
		t.Fatal("enter returned no clipboard command")
	}
	cmd()

	want := osc52.New("https://example.com/b").String()
	if got := copied.String(); got != want {
		t.Errorf("clipboard sequence = %q, want %q", got, want)
	}
}

// TestLinksPickerEscCloses leaves the clipboard alone.
func TestLinksPickerEscCloses(t *testing.T) {
	m := linksModel(t, "https://example.com/a")

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)

	if m.linksOpen {
		t.Error("esc left the picker open")
	}
}

// failingWriter is a terminal stream that refuses the OSC 52 write.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no tty") }

// TestLinksPickerReportsACopyFailure makes the unchecked-error path visible: a failed
// write replaces the optimistic "link copied" with the reason.
func TestLinksPickerReportsACopyFailure(t *testing.T) {
	m := linksModel(t, "https://example.com/a")

	next, _ := m.Update(keyMsg("l"))
	m = next.(Model)
	m.clipboard = failingWriter{}

	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)

	if cmd == nil {
		t.Fatal("enter returned no clipboard command")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)

	if !strings.Contains(m.status, "copy failed") {
		t.Errorf("status = %q, want a copy failure", m.status)
	}
}

// TestReaderShowsAJoinedLink is the display half of the issue: the body the user
// selects from carries the URL as one line.
func TestReaderShowsAJoinedLink(t *testing.T) {
	m := linksModel(t, "see https://example.com/a/very/long\n/path now")

	view := m.View()
	if !strings.Contains(view, "https://example.com/a/very/long/path") {
		t.Errorf("reader does not show the joined link:\n%s", view)
	}
}
