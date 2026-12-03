package mail

import (
	"testing"
)

// TestFetchEnvelopesEmptyFolderSendsNoFetch is #119: a folder the server reports as
// 0 EXISTS must not trigger a FETCH. The whole-folder sequence set is "1:*", which a
// strict server expands to "1:0" and rejects with "BAD Invalid messageset" because
// message number 0 does not exist. Dovecot does exactly that; Gmail and Fastmail
// return an empty success, which is why an empty folder worked everywhere the client
// was developed.
func TestFetchEnvelopesEmptyFolderSendsNoFetch(t *testing.T) {
	server := newTestServer(t, testCaps())
	log := &syncBuffer{}

	client, err := connectWith(dialInsecure, server.account(), "secret", WithDebugWriter(log))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	// The folder exists and is selected, but holds nothing.
	if err := server.user.Create("Empty", nil); err != nil {
		t.Fatalf("create Empty: %v", err)
	}

	messages, err := client.FetchEnvelopes("Empty")
	if err != nil {
		t.Fatalf("FetchEnvelopes on an empty folder: %v", err)
	}

	if len(messages) != 0 {
		t.Errorf("got %d messages from an empty folder, want 0", len(messages))
	}

	if got := countClientFetches(log.String()); got != 0 {
		t.Errorf("the empty folder load sent %d FETCH commands, want 0:\n%s", got, log.String())
	}
}

// TestFetchEnvelopesNonEmptyFolderStillFetches guards the fix from over-reaching: a
// folder with mail must still produce its one FETCH.
func TestFetchEnvelopesNonEmptyFolderStillFetches(t *testing.T) {
	server := newTestServer(t, testCaps())
	log := &syncBuffer{}

	client, err := connectWith(dialInsecure, server.account(), "secret", WithDebugWriter(log))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer client.Close()

	server.appendReferencesMessage(t, "INBOX", "only", "only@example.com", "<only@example.com>")

	messages, err := client.FetchEnvelopes("INBOX")
	if err != nil {
		t.Fatalf("FetchEnvelopes: %v", err)
	}

	if len(messages) != 1 {
		t.Fatalf("got %d messages, want 1", len(messages))
	}

	if got := countClientFetches(log.String()); got != 1 {
		t.Errorf("the folder load sent %d FETCH commands, want 1", got)
	}
}
