package sync_test

import (
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/sync"
)

func (h *harness) serverCount(t *testing.T, mailbox string) uint32 {
	t.Helper()

	status, err := h.server.User.Status(mailbox, &goimap.StatusOptions{NumMessages: true})
	require.NoError(t, err)

	return *status.NumMessages
}

func TestFoldersMoveAndJunk(t *testing.T) {
	h := newHarness(t, []goimap.ListData{
		{Mailbox: "INBOX", Delim: '/'},
		{Mailbox: "Junk", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrJunk}},
		{Mailbox: "Parent", Delim: '/'},
		{Mailbox: "Parent/Projects", Delim: '/'},
	})
	appendMessages(t, h.server, "INBOX", 0, 2)
	appendMessages(t, h.server, "Parent/Projects", 10, 11)
	appendMessages(t, h.server, "Junk", 20, 21)

	service, _ := h.start(t, t.Context(), testConfig(t), h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	summaries, err := h.mailboxes.ListMailboxSummaries(t.Context())
	require.NoError(t, err)
	require.Len(t, summaries, 4)

	var paths []string
	for _, s := range summaries {
		paths = append(paths, s.Mailbox.Path)
	}

	assert.Equal(t, []string{"INBOX", "Junk", "Parent", "Parent/Projects"}, paths)
	assert.Equal(t, 1, summaries[0].Threads, "a reply shares its thread")
	assert.Equal(t, 1, summaries[0].Unread)
	assert.Equal(t, 1, summaries[1].Threads)
	assert.Equal(t, &summaries[2].Mailbox.ID, summaries[3].ParentID)
	assert.Equal(t, "Projects", summaries[3].Mailbox.Name())
	assert.Equal(t, "/", summaries[3].Mailbox.Delimiter)

	projects := h.mailbox(t, "Parent/Projects")
	matches, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{MailboxID: &projects.ID, Limit: 10})
	require.NoError(t, err)
	require.Len(t, matches, 1)

	plain, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Words: []string{"bodyword20"}, Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, plain, "a plain search leaves junk out")

	inbox, err := h.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleInbox), Limit: 10})
	require.NoError(t, err)
	require.Len(t, inbox, 2)
	thread := inbox[0].ThreadID

	// Move to a folder, then undo.
	moved, err := h.messages.MoveThreads(t.Context(), []domain.ThreadID{thread}, projects.ID)
	require.NoError(t, err)
	service.ChangesQueued(moved.Accounts)

	require.Eventually(t, func() bool {
		return h.serverCount(t, "Parent/Projects") == 3 && h.serverCount(t, "INBOX") == 0 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	undo, err := h.messages.UndoMove(t.Context(), moved.Move)
	require.NoError(t, err)
	service.ChangesQueued(undo.Accounts)

	require.Eventually(t, func() bool {
		return h.serverCount(t, "Parent/Projects") == 1 && h.serverCount(t, "INBOX") == 2 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	// Junk, then not junk.
	junked, err := h.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{thread}, true)
	require.NoError(t, err)
	service.ChangesQueued(junked.Accounts)

	require.Eventually(t, func() bool {
		return h.serverCount(t, "Junk") == 3 && h.serverCount(t, "INBOX") == 0 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)

	inbox, err = h.search.SearchMessages(t.Context(), domain.SearchFilter{Role: new(domain.MailboxRoleInbox), Limit: 10})
	require.NoError(t, err)
	assert.Empty(t, inbox)

	unjunked, err := h.messages.SetThreadsJunk(t.Context(), []domain.ThreadID{thread}, false)
	require.NoError(t, err)
	service.ChangesQueued(unjunked.Accounts)

	require.Eventually(t, func() bool {
		return h.serverCount(t, "Junk") == 1 && h.serverCount(t, "INBOX") == 2 && h.pendingChanges(t) == 0
	}, waitFor, 10*time.Millisecond)
	assert.Equal(t, 0, h.count(t, `SELECT count(*) FROM locations WHERE uid < 0`))
}

const pdfBytes = "%PDF-1.7 a small file that spans more than one base64 line once it is encoded, " +
	"so the decoder has to join the lines again\n"

var pngBytes = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 13, 'I', 'H', 'D', 'R'}

// wrap breaks s into lines of 76 characters, as mail does.
func wrap(s string) string {
	var b strings.Builder
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}

	b.WriteString(s + "\r\n")

	return b.String()
}

func attachmentMessage() []byte {
	return []byte("From: lena@nordicstudio.co\r\nTo: ana@stint.dev\r\nSubject: Plans\r\nMessage-ID: <plans@stint.dev>\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\nContent-Type: multipart/related; boundary=inner\r\n\r\n" +
		"--inner\r\nContent-Type: text/html; charset=utf-8\r\n\r\n<p>See the plan</p><img src=\"cid:logo@stint.dev\">\r\n" +
		"--inner\r\nContent-Type: image/png\r\nContent-ID: <logo@stint.dev>\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		wrap(base64.StdEncoding.EncodeToString(pngBytes)) +
		"--inner--\r\n" +
		"--outer\r\nContent-Type: application/pdf; name=\"plan.pdf\"\r\nContent-Disposition: attachment; filename=\"plan.pdf\"\r\n" +
		"Content-Transfer-Encoding: base64\r\n\r\n" +
		wrap(base64.StdEncoding.EncodeToString([]byte(pdfBytes))) +
		"--outer--\r\n")
}

func readAttachment(t *testing.T, service *sync.Service, attachment domain.Attachment) []byte {
	t.Helper()

	f, err := service.OpenAttachment(t.Context(), attachment)
	require.NoError(t, err)
	defer f.Close()

	data, err := io.ReadAll(f)
	require.NoError(t, err)

	return data
}

func TestStartDeletesCachedFilesOfMissingMessages(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	cfg := testConfig(t)
	stale := filepath.Join(cfg.AttachmentDir, strconv.FormatInt(int64(h.account.ID), 10), "12345", "2")
	require.NoError(t, os.MkdirAll(filepath.Dir(stale), 0o700))
	require.NoError(t, os.WriteFile(stale, []byte("left by a crash"), 0o600))

	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	_, err := os.Stat(filepath.Dir(stale))
	assert.True(t, os.IsNotExist(err))
}

func TestOpenAttachmentFetchesAndCaches(t *testing.T) {
	h := newHarness(t, []goimap.ListData{{Mailbox: "INBOX", Delim: '/'}})
	h.server.Append(t, "INBOX", attachmentMessage(), receivedBase)

	cfg := testConfig(t)
	cfg.PollInterval = 200 * time.Millisecond
	service, _ := h.start(t, t.Context(), cfg, h.messages)
	sub := service.Subscribe(t.Context())
	waitForPhase(t, sub, sync.PhaseIdle)

	m, ok := h.messageAt(t, "INBOX", 1)
	require.True(t, ok)
	body, err := h.messages.GetMessageBody(t.Context(), m.ID)
	require.NoError(t, err)
	require.Len(t, body.Attachments, 2)
	assert.Equal(t, []string{"plan.pdf"}, body.AttachmentNames())

	pdf, err := h.messages.GetAttachment(t.Context(), m.ID, "2")
	require.NoError(t, err)
	assert.Equal(t, "application/pdf", pdf.MIMEType)
	assert.False(t, pdf.Inline)

	assert.Equal(t, []byte(pdfBytes), readAttachment(t, service, pdf), "the base64 part is decoded")

	cached := filepath.Join(cfg.AttachmentDir, strconv.FormatInt(int64(h.account.ID), 10), strconv.FormatInt(int64(m.ID), 10), "2")
	require.NoError(t, os.WriteFile(cached, []byte("cached"), 0o600))
	assert.Equal(t, []byte("cached"), readAttachment(t, service, pdf), "a second read comes from the cache")

	logo, err := h.messages.GetAttachmentByContentID(t.Context(), m.ID, "logo@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, "1.2", logo.Part)
	assert.True(t, logo.Inline)
	assert.Equal(t, pngBytes, readAttachment(t, service, logo))

	// The cache goes with the message.
	modify(t, h, "INBOX", func(c *imapclient.Client) {
		require.NoError(t, c.Store(goimap.UIDSetNum(1), &goimap.StoreFlags{Op: goimap.StoreFlagsAdd, Flags: []goimap.Flag{goimap.FlagDeleted}}, nil).Close())
		require.NoError(t, c.Expunge().Close())
	})

	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Dir(cached))
		return os.IsNotExist(err)
	}, waitFor, 20*time.Millisecond)

	_, err = service.OpenAttachment(t.Context(), pdf)
	require.ErrorIs(t, err, domain.ErrMessageNotFound)
}
