package main

import (
	"encoding/base64"
	"fmt"
	"mime"
	"strings"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

// workFolders is intentionally nested and varied: chute draws the tree from the
// delimiter the server reports, and the seeded state expands Projects.
var workFolders = []string{
	"INBOX",
	"Archive",
	"Drafts",
	"Junk",
	"Sent",
	"Trash",
	"Newsletters",
	"Projects",
	"Projects/chute",
	"Projects/knowledge-mcp",
	"Receipts",
	"Travel",
}

var personalFolders = []string{
	"INBOX",
	"Archive",
	"Drafts",
	"Junk",
	"Sent",
	"Trash",
	"Receipts",
	"Travel",
}

// seed fills the backend with two accounts and enough mail to exercise every pane.
func seed(backend *imapmemserver.Server) error {
	if err := seedWork(backend); err != nil {
		return err
	}

	return seedPersonal(backend)
}

// seedWork creates the busy account: threads, unread and flagged rows, an HTML-only
// message, attachments, links, long subjects and a nested folder tree.
func seedWork(backend *imapmemserver.Server) error {
	user := imapmemserver.NewUser("blaine@chute.test", defaultPassword)
	if err := createFolders(user, workFolders); err != nil {
		return err
	}

	now := time.Now()

	messages := []struct {
		folder string
		flags  []imap.Flag
		msg    seedMessage
	}{
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Priya Raman", "priya@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Screenshots for the GitHub README",
			date:    now.Add(-52 * time.Hour),
			id:      "screens-1@mock.chute",
			text:    screensRoot,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:      name("Blaine Motsinger", "blaine@chute.test"),
			to:        []seedAddress{name("Priya Raman", "priya@chute.test")},
			subject:   "Re: Screenshots for the GitHub README",
			date:      now.Add(-50 * time.Hour),
			id:        "screens-2@mock.chute",
			inReplyTo: "screens-1@mock.chute",
			text:      screensReply,
		}},
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:       name("Priya Raman", "priya@chute.test"),
			to:         []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject:    "Re: Screenshots for the GitHub README",
			date:       now.Add(-45 * time.Minute),
			id:         "screens-3@mock.chute",
			inReplyTo:  "screens-2@mock.chute",
			references: []string{"screens-1@mock.chute", "screens-2@mock.chute"},
			text:       screensFollowUp,
		}},
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:    name("Ferrous Hosting Billing", "billing@ferrous.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Invoice 2026-0417 is ready",
			date:    now.Add(-20 * time.Hour),
			id:      "invoice-1@mock.chute",
			text:    invoiceBody,
			parts: []seedPart{{
				name:        "invoice-2026-0417.pdf",
				contentType: "application/pdf",
				data:        filler(12_400),
			}},
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen, imap.FlagFlagged}, msg: seedMessage{
			from:    name("Ade Okafor", "ade@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			cc:      []seedAddress{name("Priya Raman", "priya@chute.test")},
			subject: "Design review: folder tree keyboard model",
			date:    now.Add(-3 * time.Hour),
			id:      "review-1@mock.chute",
			text:    reviewBody,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("The Terminal Review", "hello@terminalreview.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "The Terminal Review — Issue 42",
			date:    now.Add(-8 * time.Hour),
			id:      "newsletter-1@mock.chute",
			html:    newsletterHTML,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Marisol Vega", "marisol@northwind.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Reading list for the offsite",
			date:    now.Add(-6 * time.Hour),
			id:      "links-1@mock.chute",
			text:    linksBody,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Dana Whitfield", "dana@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Design review assets",
			date:    now.Add(-30 * time.Hour),
			id:      "assets-1@mock.chute",
			text:    assetsBody,
			parts: []seedPart{
				{name: "mockup-folder-tree.png", contentType: "image/png", data: filler(4_800)},
				{name: "notes.txt", contentType: "text/plain", data: []byte(assetsNotes)},
			},
		}},
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:    name("Ünal Çelik", "unal@kargo.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Abholung Ihrer Bestellung — Sendungsnummer 88 12 44",
			date:    now.Add(-12 * time.Hour),
			id:      "unicode-1@mock.chute",
			text:    unicodeBody,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from: seedAddress{address: "ops@monitor.example"},
			to:   []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			date: now.Add(-70 * time.Hour),
			id:   "nosubject-1@mock.chute",
			text: "Node web-3 recovered at 03:14 UTC after a two-minute partition.\n\nNo action needed.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "builds@ci.example"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Nightly build 4117: all targets green",
			date:    now.Add(-5 * time.Hour),
			id:      "big-1@mock.chute",
			text:    buildLog(1200),
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Tomás Rivera", "tomas@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Meeting notes 2026-11-18",
			date:    now.Add(-100 * time.Hour),
			id:      "notes-1@mock.chute",
			text:    meetingNotes,
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:      name("Priya Raman", "priya@chute.test"),
			to:        []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject:   "Re: Meeting notes 2026-11-18",
			date:      now.Add(-96 * time.Hour),
			id:        "notes-2@mock.chute",
			inReplyTo: "notes-1@mock.chute",
			text:      "Added the two follow-ups we discussed. The screenshot pass is the only open item.\n\n— P\n",
		}},
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:       name("Ade Okafor", "ade@chute.test"),
			to:         []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject:    "Re: Meeting notes 2026-11-18",
			date:       now.Add(-2 * time.Hour),
			id:         "notes-3@mock.chute",
			references: []string{"notes-1@mock.chute", "notes-2@mock.chute"},
			text:       "One correction: the archive mailbox is Archive, not Archives. The notes say Archives.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Ferrous Hosting Billing", "billing@ferrous.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Payment received: invoice 2026-0392",
			date:    now.Add(-33 * time.Hour),
			id:      "receipt-1@mock.chute",
			text:    "Thank you. We received $48.00 for invoice 2026-0392.\n",
			parts: []seedPart{{
				name:        "receipt-2026-0392.txt",
				contentType: "text/plain",
				data:        []byte("Ferrous Hosting\nReceipt 2026-0392\nAmount: $48.00\n"),
			}},
		}},
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:    name("Release Engineering", "release@ci.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Release candidate 0.4.0-rc2 is signed and ready for the screenshot pass, please do not tag yet",
			date:    now.Add(-9 * time.Hour),
			id:      "release-1@mock.chute",
			text:    "The candidate is signed. Wait for the screenshot pass before tagging.\n\nThe changelog is frozen; only the README changes are expected.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Priya Raman", "priya@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Welcome to the project",
			date:    now.Add(-14 * 24 * time.Hour),
			id:      "old-1@mock.chute",
			text:    "Glad to have you aboard. Start with the README and the docs/errors.md note.\n",
		}},

		// Sent and Drafts exist so the special-use rows resolve without server support.
		{folder: "Sent", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Blaine Motsinger", "blaine@chute.test"),
			to:      []seedAddress{name("Priya Raman", "priya@chute.test")},
			subject: "Re: Screenshots for the GitHub README",
			date:    now.Add(-49 * time.Hour),
			id:      "sent-1@mock.chute",
			text:    "On it. I will take them at 140x42 this week.\n",
		}},
		{folder: "Sent", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Blaine Motsinger", "blaine@chute.test"),
			to:      []seedAddress{name("Ferrous Hosting Billing", "billing@ferrous.example")},
			subject: "Question about invoice 2026-0417",
			date:    now.Add(-19 * time.Hour),
			id:      "sent-2@mock.chute",
			text:    "Hello,\n\nIs the December invoice meant to include the second backup volume? It did not appear on the November one.\n\nThanks,\nBlaine\n",
		}},
		{folder: "Drafts", flags: []imap.Flag{imap.FlagDraft, imap.FlagSeen}, msg: seedMessage{
			from:    name("Blaine Motsinger", "blaine@chute.test"),
			to:      []seedAddress{name("Ade Okafor", "ade@chute.test")},
			subject: "Re: Design review: folder tree keyboard model",
			date:    now.Add(-40 * time.Minute),
			id:      "draft-1@mock.chute",
			text:    "Ade,\n\nThe right/left split reads well in practice. One thing to settle before the release: what happens when a folder is renamed while it is expanded?\n\n",
		}},

		// Triage destinations, so every role has something to show.
		{folder: "Archive", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Tomás Rivera", "tomas@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Archive: Q3 infrastructure notes",
			date:    now.Add(-40 * 24 * time.Hour),
			id:      "archive-1@mock.chute",
			text:    "Filing this for later.\n",
		}},
		{folder: "Archive", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "builds@ci.example"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Nightly build 3891: flaky test in mail/search",
			date:    now.Add(-35 * 24 * time.Hour),
			id:      "archive-2@mock.chute",
			text:    "The flake was a missing deadline. Fixed in 8c1f2a0.\n",
		}},
		{folder: "Trash", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "deals@loud.example"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Last chance: 70% off everything",
			date:    now.Add(-11 * 24 * time.Hour),
			id:      "trash-1@mock.chute",
			text:    "Unsubscribe.\n",
		}},
		{folder: "Trash", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "no-reply@example.test"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Your password expires in 3 days",
			date:    now.Add(-10 * 24 * time.Hour),
			id:      "trash-2@mock.chute",
			text:    "This is a rehearsal of the expiry notice.\n",
		}},
		{folder: "Junk", flags: nil, msg: seedMessage{
			from:    name("Account Security", "security@loud.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Unusual sign-in attempt",
			date:    now.Add(-7 * 24 * time.Hour),
			id:      "junk-1@mock.chute",
			text:    "Click here to verify your account: http://loud.example/verify\n",
		}},
		{folder: "Projects/chute", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "builds@ci.example"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "chute: main is green after GH-113",
			date:    now.Add(-26 * time.Hour),
			id:      "chute-1@mock.chute",
			text:    "gofmt clean, go vet clean, go test and go test -race pass.\n",
		}},
		{folder: "Projects/chute", flags: nil, msg: seedMessage{
			from:    name("Priya Raman", "priya@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "chute: README key table needs the new move filter note",
			date:    now.Add(-4 * time.Hour),
			id:      "chute-2@mock.chute",
			text:    "The move picker now types instead of acting on [keys]. The README says so under Modals; the List section could use one line too.\n",
		}},
		{folder: "Projects/knowledge-mcp", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Ade Okafor", "ade@chute.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "knowledge-mcp: plugin was written for the old API",
			date:    now.Add(-22 * time.Hour),
			id:      "knm-1@mock.chute",
			text:    "It exports the V1 hook object, so V2 refuses to load it: \"Plugin must export a default definition\".\n",
		}},
		{folder: "Newsletters", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("The Terminal Review", "hello@terminalreview.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "The Terminal Review — Issue 41",
			date:    now.Add(-8 * 24 * time.Hour),
			id:      "newsletter-2@mock.chute",
			text:    "Issue 41: a survey of table renderers, and why your status bar is too tall.\n",
		}},
		{folder: "Receipts", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Ferrous Hosting Billing", "billing@ferrous.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Payment received: invoice 2026-0392",
			date:    now.Add(-33 * time.Hour),
			id:      "receipt-2@mock.chute",
			text:    "Thank you. We received $48.00 for invoice 2026-0392.\n",
		}},
		{folder: "Travel", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Northwind Travel", "trips@northwind.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@chute.test")},
			subject: "Your itinerary for PDX → AMS",
			date:    now.Add(-16 * 24 * time.Hour),
			id:      "travel-1@mock.chute",
			text:    "Departure 09:40, arrival 06:15 the next morning. Check-in opens 24 hours before.\n",
			parts: []seedPart{{
				name:        "itinerary.txt",
				contentType: "text/plain",
				data:        []byte("PDX -> AMS\nDepart 09:40\nArrive 06:15 +1\n"),
			}},
		}},
	}

	for _, item := range messages {
		if err := appendTo(user, item.folder, item.msg, item.flags); err != nil {
			return err
		}
	}

	backend.AddUser(user)

	return nil
}

// seedPersonal creates the second account, so the account dialog and the account cycle
// have two honest rows.
func seedPersonal(backend *imapmemserver.Server) error {
	user := imapmemserver.NewUser("blaine@home.test", defaultPassword)
	if err := createFolders(user, personalFolders); err != nil {
		return err
	}

	now := time.Now()

	messages := []struct {
		folder string
		flags  []imap.Flag
		msg    seedMessage
	}{
		{folder: "INBOX", flags: nil, msg: seedMessage{
			from:    name("Marta Motsinger", "marta@home.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Sunday dinner?",
			date:    now.Add(-4 * time.Hour),
			id:      "home-1@mock.chute",
			text:    "We are thinking 6pm. Bring the good bread.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Northside Dental", "front@northside.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Appointment reminder: 9 December, 08:30",
			date:    now.Add(-2 * 24 * time.Hour),
			id:      "home-2@mock.chute",
			text:    "Reply to this message to reschedule. Please arrive ten minutes early.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen, imap.FlagFlagged}, msg: seedMessage{
			from:    name("Book Club", "club@home.test"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "December pick: The Soul of a New Machine",
			date:    now.Add(-3 * 24 * time.Hour),
			id:      "home-3@mock.chute",
			text:    "Short one this month. Meeting at the usual place.\n",
		}},
		{folder: "INBOX", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Parcel Post", "tracking@parcel.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Delivered: 2 items",
			date:    now.Add(-30 * time.Hour),
			id:      "home-4@mock.chute",
			text:    "Left at the front door at 14:22.\n",
		}},
		{folder: "Sent", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Blaine Motsinger", "blaine@home.test"),
			to:      []seedAddress{name("Marta Motsinger", "marta@home.test")},
			subject: "Re: Sunday dinner?",
			date:    now.Add(-3 * time.Hour),
			id:      "home-sent-1@mock.chute",
			text:    "See you at 6.\n",
		}},
		{folder: "Trash", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    seedAddress{address: "news@loud.example"},
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Five easy dinners",
			date:    now.Add(-9 * 24 * time.Hour),
			id:      "home-trash-1@mock.chute",
			text:    "Number four will surprise you.\n",
		}},
		{folder: "Archive", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("City Library", "hello@library.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Your hold is ready",
			date:    now.Add(-20 * 24 * time.Hour),
			id:      "home-archive-1@mock.chute",
			text:    "Pick it up within seven days.\n",
		}},
		{folder: "Travel", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Rail Co", "tickets@rail.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Ticket: Portland → Seattle, 14 December",
			date:    now.Add(-6 * 24 * time.Hour),
			id:      "home-travel-1@mock.chute",
			text:    "Coach, window seat, departure 08:05.\n",
		}},
		{folder: "Receipts", flags: []imap.Flag{imap.FlagSeen}, msg: seedMessage{
			from:    name("Bookshop", "orders@bookshop.example"),
			to:      []seedAddress{name("Blaine Motsinger", "blaine@home.test")},
			subject: "Order 5512 shipped",
			date:    now.Add(-12 * 24 * time.Hour),
			id:      "home-receipt-1@mock.chute",
			text:    "Two paperbacks, tracked.\n",
		}},
	}

	for _, item := range messages {
		if err := appendTo(user, item.folder, item.msg, item.flags); err != nil {
			return err
		}
	}

	backend.AddUser(user)

	return nil
}

// createFolders creates mailboxes in the order given. The memory server does not create
// missing parents, so callers list a parent before its children.
func createFolders(user *imapmemserver.User, names []string) error {
	for _, name := range names {
		if err := user.Create(name, nil); err != nil {
			return fmt.Errorf("creating %q: %w", name, err)
		}
	}

	return nil
}

// appendTo stores one seeded message in a folder.
func appendTo(user *imapmemserver.User, folder string, msg seedMessage, flags []imap.Flag) error {
	options := &imap.AppendOptions{Flags: flags, Time: msg.date}
	if _, err := user.Append(folder, strings.NewReader(string(msg.raw())), options); err != nil {
		return fmt.Errorf("appending %q to %q: %w", msg.subject, folder, err)
	}

	return nil
}

// seedAddress is one From/To/Cc entry. A blank name renders as a bare address, which the
// list shows by falling back to the address itself.
type seedAddress struct {
	name    string
	address string
}

func name(display, address string) seedAddress {
	return seedAddress{name: display, address: address}
}

// String renders the address and RFC 2047-encodes a non-ASCII display name.
func (a seedAddress) String() string {
	if a.name == "" {
		return a.address
	}

	return mime.QEncoding.Encode("utf-8", a.name) + " <" + a.address + ">"
}

// seedPart is one attachment.
type seedPart struct {
	name        string
	contentType string
	data        []byte
}

// seedMessage is a message described by its headers and content, rendered on demand.
type seedMessage struct {
	from       seedAddress
	to         []seedAddress
	cc         []seedAddress
	subject    string
	date       time.Time
	text       string
	html       string
	parts      []seedPart
	id         string
	inReplyTo  string
	references []string
}

// raw renders the message as RFC 5322 bytes with CRLF line endings.
func (m seedMessage) raw() []byte {
	var b strings.Builder

	header := func(key, value string) {
		if value == "" {
			return
		}

		b.WriteString(key + ": " + value + "\r\n")
	}

	header("From", m.from.String())
	header("To", addressList(m.to))
	header("Cc", addressList(m.cc))
	header("Subject", mime.QEncoding.Encode("utf-8", m.subject))
	header("Date", m.date.Format(time.RFC1123Z))

	if m.id != "" {
		header("Message-ID", "<"+m.id+">")
	}
	if m.inReplyTo != "" {
		header("In-Reply-To", "<"+m.inReplyTo+">")
	}
	if len(m.references) > 0 {
		ids := make([]string, len(m.references))
		for i, id := range m.references {
			ids[i] = "<" + id + ">"
		}

		header("References", strings.Join(ids, " "))
	}

	b.WriteString("MIME-Version: 1.0\r\n")

	switch {
	case len(m.parts) > 0:
		boundary := "mock-boundary-" + strings.NewReplacer("@", "-", ".", "-").Replace(m.id)
		b.WriteString("Content-Type: multipart/mixed; boundary=\"" + boundary + "\"\r\n\r\n")
		writeTextPart(&b, boundary, m.body())
		for _, part := range m.parts {
			writeAttachment(&b, boundary, part)
		}
		b.WriteString("--" + boundary + "--\r\n")
	case m.html != "":
		b.WriteString("Content-Type: text/html; charset=utf-8\r\n")
		b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
		b.WriteString(crlf(m.html))
	default:
		b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
		b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
		b.WriteString(crlf(m.text))
	}

	return []byte(b.String())
}

// body is the readable text of a multipart message: plain when present, else the HTML.
func (m seedMessage) body() string {
	if m.text != "" {
		return m.text
	}

	return m.html
}

// writeTextPart writes the first part of a multipart message.
func writeTextPart(b *strings.Builder, boundary, body string) {
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	b.WriteString(crlf(body))
	b.WriteString("\r\n")
}

// writeAttachment writes one base64-encoded part with a filename.
func writeAttachment(b *strings.Builder, boundary string, part seedPart) {
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: " + part.contentType + "; name=\"" + part.name + "\"\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("Content-Disposition: attachment; filename=\"" + part.name + "\"\r\n\r\n")
	b.WriteString(wrapBase64(part.data))
	b.WriteString("\r\n")
}

// addressList joins addresses with commas.
func addressList(list []seedAddress) string {
	if len(list) == 0 {
		return ""
	}

	rendered := make([]string, len(list))
	for i, addr := range list {
		rendered[i] = addr.String()
	}

	return strings.Join(rendered, ", ")
}

// crlf converts the authored body's newlines to the CRLF the wire wants.
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}

// wrapBase64 encodes data and folds it at 76 columns.
func wrapBase64(data []byte) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	var b strings.Builder

	for len(encoded) > 76 {
		b.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}

	b.WriteString(encoded)

	return b.String()
}

// filler returns n deterministic bytes, so attachment and message sizes stay stable.
func filler(n int) []byte {
	pattern := []byte("chute mock attachment payload. ")

	out := make([]byte, n)
	for i := range out {
		out[i] = pattern[i%len(pattern)]
	}

	return out
}

// buildLog renders a long, repetitive build report so one row shows a real size.
func buildLog(lines int) string {
	var b strings.Builder

	b.WriteString("Build 4117 finished all targets.\n\n")

	for i := 1; i <= lines; i++ {
		fmt.Fprintf(&b, "  ok  pkg/%03d  %5.2fs\n", i, float64(i%97)/10)
	}

	b.WriteString("\nAll 1200 packages passed.\n")

	return b.String()
}
