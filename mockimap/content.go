package main

// The seeded bodies live here so seed.go reads as the shape of the mailbox rather than
// a wall of prose. Every name and address is invented; the domains are .test or .example.

const screensRoot = `Hi Blaine,

The README reads well now, but the repository still has no picture of the thing
running. I think four shots would do it:

  - the three-pane view with a few threads open
  - the reader on a long message
  - the compose window
  - the help overlay

Could you take them at 140x42? That size keeps the footer hints on one line, and
the panes still get enough room to look like themselves.

Thanks,
Priya
`

const screensReply = `Good call. I am building a mock IMAP server so the screenshots do not need
anyone's real inbox. Two accounts, a nested folder tree, attachments, an HTML-only
newsletter and a few threads.

I will take the shots this week.

Blaine
`

const screensFollowUp = `Perfect. One more idea: a shot of the folder tree with a nested folder expanded
would show off the keyboard model, since that is the part that changed.

Also, do not use the light theme for the main shot. The dim unread style barely
reads on white.

- P
`

const invoiceBody = `Hello,

Your invoice for the December cycle is attached.

  Invoice   2026-0417
  Amount    $48.00 USD
  Due       15 December 2026

The second backup volume is included this month. If you did not order it, reply
to this message and we will remove it before the charge runs.

Ferrous Hosting
`

const reviewBody = `Blaine,

I read through the folder tree keyboard model twice. The split is right:

  right   expands without opening
  enter   expands when collapsed, opens when expanded
  left    folds

That matches what people expect from every file tree they already use. Two notes:

1. When a folder is folded, the cursor should stay on the folder, not jump to its
   parent. The current build does the right thing; keep it.
2. A folder with no children should not draw a marker. An empty Archive with a
   marker invites a keypress that does nothing.

The rest reads clean. Ship it.

Ade
`

const newsletterHTML = `<html>
<body>
<h1>The Terminal Review</h1>
<p>Issue 42 &mdash; tables, status bars, and the cost of one more row</p>
<h2>In this issue</h2>
<ul>
  <li>Why a table renderer is never as simple as it looks</li>
  <li>Status bars: the row you will miss at 60 columns</li>
  <li>Reader mail: <a href="https://terminalreview.example/letters">letters</a></li>
</ul>
<p>This message is HTML only, which is exactly why chute strips it to text instead
of pretending to render a page.</p>
</body>
</html>
`

const linksBody = `The offsite reading list, in the order I would read them:

  1. https://github.com/renderorange/chute
     The README and the key table. Short.

  2. https://opencode.ai/docs/build/plugins
     Plugin hooks and the V2 shape. Read the migrate-v1 page after it.

  3. https://example.test/notes/keyboard-model
     My notes on the tree model, including the two cases we argued about.

If the third link 404s, mail me at marisol@northwind.example and I will paste it.

Marisol
`

const assetsBody = `Attached are the folder-tree mockups from Tuesday. The first is the state with
Projects expanded; the second is the same tree after folding everything.

Ignore the colors. We are only deciding the markers.
`

const assetsNotes = `Folder tree mockups
- state 1: Projects expanded, cursor on Projects/chute
- state 2: everything folded, cursor on INBOX
- markers: filled triangle open, empty triangle closed, no marker for leaf folders
`

const unicodeBody = `Guten Tag,

Ihre Bestellung ist abholbereit.

  Sendungsnummer   88 12 44
  Abholung         Montag bis Freitag, 08:00 bis 18:00
  Standort         Kargo Filiale 7

Bitte bringen Sie diese Nachricht mit.

Mit freundlichen Grüßen
Ünal Çelik
`

const meetingNotes = `Meeting notes, 18 November 2026

Present: Priya, Ade, Blaine, Tomás

Decisions
  - The move picker types instead of resolving [keys]. Same rule as the filter.
  - The footer keeps the next/prev pair together; nothing goes between them.
  - Archive is spelled Archive, not Archives.

Follow-ups
  - Screenshot pass for the README (Blaine)
  - Note the picker rule in the README's Modals section (Blaine)
  - Re-run the race detector on main (Priya)
`
