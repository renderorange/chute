# Screenshots with a mock mail server

`mockimap` is a throwaway IMAP and SMTP server with invented mail, so the README and
release notes can show the real client without anyone's inbox in the picture.

It keeps everything in memory, listens only on `127.0.0.1`, delivers nothing, and
persists nothing. Stopping it resets the mail. It writes a ready-to-run config, a
certificate, and a state file so the folder tree opens the way the screenshots expect.

## Run it

From the repository root:

```sh
go run ./mockimap
```

It prints the addresses, the accounts, and the exact command to launch chute. That
command looks like this:

```sh
go build .
SSL_CERT_FILE=tmp/mock-mail/cert/cert.pem \
XDG_STATE_HOME=tmp/mock-mail/state \
    ./chute -config tmp/mock-mail/config.toml
```

Both environment variables matter:

- `SSL_CERT_FILE` makes the self-signed certificate a trusted root for this process
  only. chute verifies the certificate normally; no code change relaxes TLS.
- `XDG_STATE_HOME` points the state file at the generated one, so the `Projects` folder
  is expanded on start and the work account is active. Without it, chute reads the real
  state file under `~/.local/state`.

Use a terminal of at least **140x42** for the main shot. The layout is tested at 60x20,
but the footer hints and the size column both need the wider frame.

Stop the server with `ctrl+c` and delete `tmp/mock-mail` whenever you like.

## What is in the mailbox

Two accounts, both with the password `demo`:

| Account | Login | Contents |
|---|---|---|
| `work` (default) | `blaine@chute.test` | 17 INBOX messages, nested project folders, every special-use folder |
| `personal` | `blaine@home.test` | 4 INBOX messages, a small tree, a sent and a trashed message |

The `work` INBOX carries, in date order:

- a three-message screenshot thread with a new unread reply
- an invoice with a PDF attachment and a receipt with a text attachment
- a message with two attachments, one image and one text file
- an HTML-only newsletter, to show the stripped-text fallback
- a message with three links and a mailto address
- a flagged design review
- an unread message with a non-ASCII display name and subject
- a message with no subject, to show the placeholder
- a 30 KB build report, so the size column has range
- a long subject, to show truncation
- a two-message meeting-notes thread whose newest reply threads by `References` alone
  (no `In-Reply-To`)

Folders: `Archive`, `Drafts` (one draft), `Sent` (two), `Trash` (two), `Junk` (one),
`Projects/chute` (two), `Projects/knowledge-mcp` (one), `Newsletters`, `Receipts`,
`Travel` (an attachment).

## Screenshot checklist

| Screen | How to get there |
|---|---|
| Three-pane, threaded list | Start it. The seeded state opens INBOX with `Projects` expanded. |
| Reader | `enter` on the build report or the design review. |
| Attachments | `enter` on "Design review assets", then `s`. |
| Links | `enter` on "Reading list for the offsite", then `l`. |
| Compose | `c`, type a subject and a line. |
| Reply, quoted | `enter` on a message, then `r`. |
| Filter | `/`, type `priya`. |
| Server-side search | `S`, type `subject:invoice`, or `from:priya`. |
| Move picker | Select a message, `m`, type `arch`. |
| Folder overlay | `\`. |
| Help | `?`. |
| Settings | `,`. |
| Account dialog | `a`; unread counts differ per account. |
| Folder tree keyboard model | Focus the folder pane, `right` on `Projects`, then `left`. |
| Confirmation | Open `Trash`, press `d`; open `Trash`, press `X`. |
| Empty state | Open `Drafts` on the personal account (no drafts). |

A send from the composer reaches the mock SMTP server, which prints the byte count and
recipient count in the server terminal; it does not deliver anywhere. chute then files
its own copy in `Sent`, so the Sent folder grows and the shot stays honest.

## Reset

The mail is in memory. Restart `mockimap` and the mailbox is back to the seeded state.
Regenerate the config and certificate by deleting `tmp/mock-mail` first.