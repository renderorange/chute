package tui

import (
	"io"
	"regexp"
	"strings"

	"github.com/aymanbagabas/go-osc52/v2"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// linkPattern finds an http(s) URL in body text. The class stops at whitespace and at
// the delimiters a mailer or a writer puts around a link, so "<https://...>" yields the
// bare address.
var linkPattern = regexp.MustCompile(`(?i)https?://[^\s<>"']+`)

// normalizeBodyText is the one place body text is cleaned before it is measured or
// searched: the terminal-width hazards are removed and every line break becomes \n.
func normalizeBodyText(text string) string {
	text = sanitizeText(text)
	text = strings.ReplaceAll(text, "\r\n", "\n")

	return strings.ReplaceAll(text, "\r", "\n")
}

// joinLinks puts back together a URL that a plain-text mailer wrapped across a line
// break (#107). Only a URL that reaches the end of its line is a candidate, and the next
// line's first word is joined only when it looks like a continuation, so a complete
// address followed by ordinary prose is left alone.
func joinLinks(text string) string {
	lines := strings.Split(normalizeBodyText(text), "\n")
	out := make([]string, 0, len(lines))

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		for i+1 < len(lines) {
			start, link, ok := trailingLink(line)
			if !ok {
				break
			}

			next := strings.TrimLeft(lines[i+1], " \t")
			if next == "" {
				break
			}

			token, rest := takeField(next)
			if !linkContinuation(link, token) {
				break
			}

			line = line[:start] + link + token

			// A partly consumed next line is now finished: its first word continued the
			// URL, and the rest of it is still prose on this logical line.
			if rest != "" {
				line += " " + rest
				i++
				break
			}

			// The whole next line was the continuation and may end in a URL itself, so
			// try the line after it too.
			i++
		}

		out = append(out, line)
	}

	return strings.Join(out, "\n")
}

// trailingLink returns the start and text of the URL that ends a line, if any. Trailing
// whitespace means the URL is not at the line's edge, so nothing is joined.
func trailingLink(line string) (int, string, bool) {
	if strings.TrimRight(line, " \t") != line {
		return 0, "", false
	}

	start := strings.LastIndexAny(line, " \t") + 1
	link := line[start:]
	if link == "" || linkPattern.FindString(link) != link {
		return 0, "", false
	}

	return start, link, true
}

// linkContinuation reports whether token plausibly continues the wrapped URL. A URL
// ending in a separator always continues; a token that itself carries URL syntax does
// too. An ordinary word after a complete address does not.
func linkContinuation(link, token string) bool {
	if link == "" || token == "" {
		return false
	}
	if strings.ContainsRune(".,;!", rune(link[len(link)-1])) {
		return false
	}
	if strings.ContainsRune("<>\"')]}", rune(token[0])) {
		return false
	}
	if strings.ContainsRune("/?#&=%._~+-:", rune(link[len(link)-1])) {
		return true
	}

	return strings.ContainsAny(token, "/?#&=%_~+.")
}

// takeField cuts a line at its first space or tab and trims the remainder. It is how a
// partly consumed continuation line keeps its prose for the next pass.
func takeField(line string) (string, string) {
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		return line[:i], strings.TrimLeft(line[i:], " \t")
	}

	return line, ""
}

// linksFromText is the list the picker offers: joined URLs in the order they appear,
// without trailing sentence punctuation, each once.
func linksFromText(text string) []string {
	joined := joinLinks(text)
	seen := make(map[string]bool)
	links := make([]string, 0, 4)

	for _, match := range linkPattern.FindAllString(joined, -1) {
		link := trimLinkTail(match)
		if link == "" || seen[link] {
			continue
		}

		seen[link] = true
		links = append(links, link)
	}

	return links
}

// trimLinkTail removes punctuation that belongs to the sentence rather than the URL,
// and a closing bracket the URL does not open.
func trimLinkTail(link string) string {
	link = strings.TrimRight(link, ".,;:!?")
	for _, pair := range [][2]string{{"(", ")"}, {"[", "]"}, {"{", "}"}} {
		for strings.HasSuffix(link, pair[1]) && strings.Count(link, pair[1]) > strings.Count(link, pair[0]) {
			link = strings.TrimSuffix(link, pair[1])
		}
	}

	return link
}

// openLinks shows the link picker for the selected message.
func (m Model) openLinks() (tea.Model, tea.Cmd) {
	body, ok := m.bodyFor(m.selectedBodyKey())
	if !ok {
		m.status = "load the message body first with enter"
		return m, nil
	}

	links := linksFromText(body.Text)
	if len(links) == 0 {
		m.status = "this message has no links"
		return m, nil
	}

	m.linksOpen = true
	m.linksCursor = 0
	m.links = links
	m.status = ""

	return m, nil
}

// handleLinksKey applies a keypress while the link picker is open.
func (m Model) handleLinksKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch m.keys.resolve(msg.String()) {
	case actionForceQuit:
		return m, tea.Quit

	case actionQuit, actionBack:
		m.closeLinks()

	case actionUp:
		m.linksCursor = max(0, m.linksCursor-1)

	case actionDown:
		m.linksCursor = min(m.linksCursor+1, len(m.links)-1)

	case actionOpen, actionLinks:
		return m.copySelectedLink()
	}

	return m, nil
}

// copySelectedLink hands the whole URL to the clipboard and closes the picker.
func (m Model) copySelectedLink() (tea.Model, tea.Cmd) {
	if m.linksCursor < 0 || m.linksCursor >= len(m.links) {
		m.closeLinks()
		return m, nil
	}

	link := m.links[m.linksCursor]
	m.closeLinks()
	m.status = "link copied"

	return m, copyLinkCmd(m.clipboard, link)
}

// closeLinks puts the picker back to its zero state.
func (m *Model) closeLinks() {
	m.linksOpen = false
	m.linksCursor = 0
	m.links = nil
}

// linkCopiedMsg reports the result of writing the OSC 52 sequence.
type linkCopiedMsg struct {
	err error
}

// copyLinkCmd writes the OSC 52 sequence to the terminal stream. The terminal owns the
// clipboard, so chute never learns whether the copy landed; the sequence is silent when
// the terminal does not support it.
func copyLinkCmd(out io.Writer, link string) tea.Cmd {
	if out == nil {
		return nil
	}

	return func() tea.Msg {
		if _, err := io.WriteString(out, osc52.New(link).String()); err != nil {
			return linkCopiedMsg{err: err}
		}

		return linkCopiedMsg{}
	}
}

// renderLinksModal centres the picker in the content area.
func (m Model) renderLinksModal(width, height int) string {
	inner := max(10, width-6)

	lines := []string{TitleStyle.Render("links")}
	for i, link := range m.links {
		label := TruncateDisplay(link, max(10, inner-2))
		if i == m.linksCursor {
			lines = append(lines, SelectedStyle.Render("> "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	lines = append(lines, "", MutedStyle.Render("enter:copy  esc:close"))

	modal := ModalStyle.Render(strings.Join(lines, "\n"))

	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, modal)
}
