package imap_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/imap/imaptest"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

const (
	testUser     = imaptest.User
	testPassword = imaptest.Password
)

var gmailMailboxes = []goimap.ListData{
	{Mailbox: "INBOX", Delim: '/'},
	{Mailbox: "[Gmail]", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrNoSelect}},
	{Mailbox: "[Gmail]/All Mail", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrAll}},
	{Mailbox: "[Gmail]/Drafts", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrDrafts}},
	{Mailbox: "[Gmail]/Sent Mail", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrSent}},
	{Mailbox: "[Gmail]/Spam", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrJunk}},
	{Mailbox: "[Gmail]/Trash", Delim: '/', Attrs: []goimap.MailboxAttr{goimap.MailboxAttrTrash}},
	{Mailbox: "Receipts", Delim: '/'},
}

// listSession logs in through the in-memory server and answers LIST with fixed
// mailboxes, because the in-memory server keeps no special-use attributes.
type listSession struct {
	imapserver.Session
	server *testServer
}

func (s *listSession) List(w *imapserver.ListWriter, _ string, _ []string, options *goimap.ListOptions) error {
	s.server.mu.Lock()
	s.server.listOptions = append(s.server.listOptions, *options)
	s.server.mu.Unlock()

	for _, data := range s.server.mailboxes {
		if !options.ReturnSpecialUse {
			data.Attrs = withoutSpecialUse(data.Attrs)
		}

		if err := w.WriteList(&data); err != nil {
			return err
		}
	}

	return nil
}

func withoutSpecialUse(attrs []goimap.MailboxAttr) []goimap.MailboxAttr {
	var kept []goimap.MailboxAttr
	for _, attr := range attrs {
		switch attr {
		case goimap.MailboxAttrAll, goimap.MailboxAttrDrafts, goimap.MailboxAttrSent,
			goimap.MailboxAttrJunk, goimap.MailboxAttrTrash, goimap.MailboxAttrArchive:
		default:
			kept = append(kept, attr)
		}
	}

	return kept
}

type testServer struct {
	server    imap.Server
	mailboxes []goimap.ListData

	mu          sync.Mutex
	listOptions []goimap.ListOptions
}

func (s *testServer) receivedListOptions() []goimap.ListOptions {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.listOptions
}

type serverOptions struct {
	security domain.IMAPSecurity
	caps     goimap.CapSet
}

// startServer serves IMAP on a local port until the test ends. Its certificate is
// trusted by the returned TLS config.
func startServer(t *testing.T, opts serverOptions) (*testServer, *tls.Config) {
	t.Helper()

	caps := opts.caps
	if caps == nil {
		caps = goimap.CapSet{
			goimap.CapIMAP4rev1:    {},
			goimap.CapListExtended: {},
			goimap.CapSpecialUse:   {},
		}
	}

	ts := &testServer{mailboxes: gmailMailboxes}
	server := imaptest.Start(t, imaptest.Options{
		Security: opts.security,
		Caps:     caps,
		WrapSession: func(session imapserver.Session) imapserver.Session {
			return &listSession{Session: session, server: ts}
		},
	})
	ts.server = server.Server

	return ts, server.TLSConfig
}

func newDialer(t *testing.T, opts ...imap.Option) *imap.Dialer {
	t.Helper()

	dialer, err := imap.NewDialer(opts...)
	require.NoError(t, err)

	return dialer
}

func role(r domain.MailboxRole) *domain.MailboxRole {
	return &r
}

var wantGmailMailboxes = []imap.Mailbox{
	{Path: "INBOX", Delimiter: "/", Role: role(domain.MailboxRoleInbox)},
	{Path: "[Gmail]", Delimiter: "/", NoSelect: true},
	{Path: "[Gmail]/All Mail", Delimiter: "/", Role: role(domain.MailboxRoleAll)},
	{Path: "[Gmail]/Drafts", Delimiter: "/", Role: role(domain.MailboxRoleDrafts)},
	{Path: "[Gmail]/Sent Mail", Delimiter: "/", Role: role(domain.MailboxRoleSent)},
	{Path: "[Gmail]/Spam", Delimiter: "/", Role: role(domain.MailboxRoleJunk)},
	{Path: "[Gmail]/Trash", Delimiter: "/", Role: role(domain.MailboxRoleTrash)},
	{Path: "Receipts", Delimiter: "/"},
}

func TestLoginAndListMailboxes(t *testing.T) {
	for _, security := range []domain.IMAPSecurity{domain.IMAPSecurityTLS, domain.IMAPSecuritySTARTTLS} {
		t.Run(string(security), func(t *testing.T) {
			server, clientTLS := startServer(t, serverOptions{security: security})
			dialer := newDialer(t, imap.TLSConfig(clientTLS))

			mailboxes, err := dialer.LoginAndListMailboxes(t.Context(), imap.LoginAndListMailboxesParams{
				Server:   server.server,
				Username: testUser,
				Password: testPassword,
			})
			require.NoError(t, err)
			assert.Equal(t, wantGmailMailboxes, mailboxes)
			assert.Equal(t, []goimap.ListOptions{{ReturnSpecialUse: true}}, server.receivedListOptions())
		})
	}
}

func TestLoginAndListMailboxesWrongPassword(t *testing.T) {
	for _, security := range []domain.IMAPSecurity{domain.IMAPSecurityTLS, domain.IMAPSecuritySTARTTLS} {
		t.Run(string(security), func(t *testing.T) {
			server, clientTLS := startServer(t, serverOptions{security: security})
			dialer := newDialer(t, imap.TLSConfig(clientTLS))

			_, err := dialer.LoginAndListMailboxes(t.Context(), imap.LoginAndListMailboxesParams{
				Server:   server.server,
				Username: testUser,
				Password: "wrong",
			})

			var loginErr *imap.LoginError
			require.ErrorAs(t, err, &loginErr)
			assert.NotEmpty(t, loginErr.Text)
			assert.Empty(t, server.receivedListOptions())
		})
	}
}

func TestListMailboxesWithoutSpecialUse(t *testing.T) {
	server, clientTLS := startServer(t, serverOptions{
		security: domain.IMAPSecurityTLS,
		caps:     goimap.CapSet{goimap.CapIMAP4rev1: {}},
	})
	dialer := newDialer(t, imap.TLSConfig(clientTLS))

	mailboxes, err := dialer.LoginAndListMailboxes(t.Context(), imap.LoginAndListMailboxesParams{
		Server:   server.server,
		Username: testUser,
		Password: testPassword,
	})
	require.NoError(t, err)
	assert.Equal(t, []goimap.ListOptions{{}}, server.receivedListOptions(), "no RETURN options without LIST-EXTENDED")

	require.Len(t, mailboxes, len(gmailMailboxes))
	assert.Equal(t, imap.Mailbox{Path: "INBOX", Delimiter: "/", Role: role(domain.MailboxRoleInbox)}, mailboxes[0])
	for _, mailbox := range mailboxes[1:] {
		assert.Nil(t, mailbox.Role, mailbox.Path)
	}
}

func TestDialUntrustedCertificate(t *testing.T) {
	for _, security := range []domain.IMAPSecurity{domain.IMAPSecurityTLS, domain.IMAPSecuritySTARTTLS} {
		t.Run(string(security), func(t *testing.T) {
			server, _ := startServer(t, serverOptions{security: security})
			dialer := newDialer(t)

			_, err := dialer.Dial(t.Context(), server.server)
			require.ErrorIs(t, err, imap.ErrConnect)

			var certErr *tls.CertificateVerificationError
			assert.ErrorAs(t, err, &certErr)
		})
	}
}

func TestDialClosedPort(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())

	_, err = newDialer(t).Dial(t.Context(), imap.Server{Host: "127.0.0.1", Port: port, Security: domain.IMAPSecurityTLS})
	require.ErrorIs(t, err, imap.ErrConnect)
}

func TestDialStopsWhenContextEnds(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ln.Close()
	})

	// The listener accepts and never greets.
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	t.Cleanup(func() {
		select {
		case conn := <-accepted:
			_ = conn.Close()
		default:
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	port := ln.Addr().(*net.TCPAddr).Port
	_, err = newDialer(t).Dial(ctx, imap.Server{Host: "127.0.0.1", Port: port, Security: domain.IMAPSecuritySTARTTLS})
	require.ErrorIs(t, err, imap.ErrConnect)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestDialUnknownSecurity(t *testing.T) {
	_, err := newDialer(t).Dial(t.Context(), imap.Server{Host: "127.0.0.1", Port: 993, Security: "none"})
	require.EqualError(t, err, `unknown security "none"`)
}

func TestNewDialerRejectsZeroTimeout(t *testing.T) {
	_, err := imap.NewDialer(imap.DialTimeout(0))
	require.EqualError(t, err, "new dialer: dial timeout must be positive")
}

func dialAndLogin(t *testing.T, server imap.Server, tlsConfig *tls.Config) *imap.Client {
	t.Helper()

	client, err := newDialer(t, imap.TLSConfig(tlsConfig)).Dial(t.Context(), server)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = client.Close()
	})

	require.NoError(t, client.Login(t.Context(), imaptest.User, imaptest.Password))

	return client
}

const multipartMessage = "From: Lena Hoffmann <lena@nordicstudio.co>\r\n" +
	"To: ana@stint.dev\r\n" +
	"Delivered-To: support@stint.dev\r\n" +
	"Subject: =?UTF-8?Q?R=C3=A9sum=C3=A9?=\r\n" +
	"Date: Wed, 03 Dec 2026 09:41:00 +0000\r\n" +
	"Message-ID: <b2@nordicstudio.co>\r\n" +
	"In-Reply-To: <a1@stint.dev>\r\n" +
	"References: <a0@stint.dev> <a1@stint.dev>\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=b\r\n" +
	"\r\n" +
	"--b\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"The resume is attached.\r\n" +
	"--b\r\n" +
	"Content-Type: application/pdf; name=cv.pdf\r\n" +
	"Content-Disposition: attachment; filename=cv.pdf\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	"JVBERi0xLjQK\r\n" +
	"--b--\r\n"

func plainMessage(subject string) []byte {
	return []byte("From: ops@stint.dev\r\nTo: ana@stint.dev\r\nSubject: " + subject + "\r\n\r\nHello there.\r\n")
}

func TestExamineSearchAndFetch(t *testing.T) {
	server := imaptest.Start(t, imaptest.Options{})
	received := time.Date(2026, 12, 3, 9, 42, 0, 0, time.UTC)
	server.Append(t, "INBOX", []byte(multipartMessage), received, goimap.FlagSeen)
	server.Append(t, "INBOX", plainMessage("two"), received.Add(time.Minute), goimap.FlagFlagged)
	server.Append(t, "INBOX", plainMessage("three"), received.Add(2*time.Minute))

	client := dialAndLogin(t, server.Server, server.TLSConfig)
	assert.False(t, client.SupportsCondStore())
	assert.False(t, client.SupportsGmail())

	state, err := client.ExamineMailbox(t.Context(), "INBOX")
	require.NoError(t, err)
	assert.NotZero(t, state.UIDValidity)
	assert.Equal(t, imap.MailboxState{UIDValidity: state.UIDValidity, UIDNext: 4, NumMessages: 3}, state)

	uids, err := client.SearchUIDs(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, []uint32{1, 2, 3}, uids)

	uids, err = client.SearchUIDs(t.Context(), 3)
	require.NoError(t, err)
	assert.Equal(t, []uint32{3}, uids)

	uids, err = client.SearchUIDs(t.Context(), 10)
	require.NoError(t, err)
	assert.Empty(t, uids, "the last message is not above 10")

	headers, err := client.FetchHeaders(t.Context(), []uint32{1, 3, 99})
	require.NoError(t, err)
	require.Len(t, headers, 2)

	first := headers[0]
	assert.Equal(t, uint32(1), first.UID)
	assert.Equal(t, domain.MessageFlags{Seen: true}, first.Flags)
	assert.True(t, received.Equal(first.InternalDate))
	assert.Equal(t, int64(len(multipartMessage)), first.Size)
	assert.Equal(t, "Résumé", first.Envelope.Subject)
	assert.Equal(t, []mime.Address{{Name: "Lena Hoffmann", Email: "lena@nordicstudio.co"}}, first.Envelope.From)
	assert.Equal(t, "b2@nordicstudio.co", first.Envelope.MessageID)
	assert.Equal(t, []string{"a1@stint.dev"}, first.Envelope.InReplyTo)
	assert.Contains(t, string(first.HeaderFields), "Delivered-To: support@stint.dev")
	assert.Contains(t, string(first.HeaderFields), "References: <a0@stint.dev> <a1@stint.dev>")
	assert.NotContains(t, string(first.HeaderFields), "Subject")
	assert.Nil(t, first.Gmail)

	assert.Equal(t, "multipart/mixed", first.Structure.MediaType)
	require.Len(t, first.Structure.Parts, 2)
	assert.Equal(t, []int{1}, first.Structure.Parts[0].Path)
	assert.Equal(t, "text/plain", first.Structure.Parts[0].MediaType)
	assert.Equal(t, "utf-8", first.Structure.Parts[0].Params["charset"])
	assert.Equal(t, []string{"cv.pdf"}, domain.MessageBody{Attachments: first.Structure.Attachments()}.AttachmentNames())
	assert.Equal(t, "base64", first.Structure.Parts[1].Encoding)

	assert.Equal(t, uint32(3), headers[1].UID)
	assert.Equal(t, []int{1}, headers[1].Structure.Path)
	assert.Equal(t, "text/plain", headers[1].Structure.MediaType)

	flags, err := client.FetchFlags(t.Context(), 0)
	require.NoError(t, err)
	assert.Equal(t, []imap.MessageFlags{
		{UID: 1, Flags: domain.MessageFlags{Seen: true}},
		{UID: 2, Flags: domain.MessageFlags{Flagged: true}},
		{UID: 3},
	}, flags)

	structures, err := client.FetchStructures(t.Context(), []uint32{1, 2})
	require.NoError(t, err)
	assert.Len(t, structures, 2)
	assert.Equal(t, first.Structure, structures[1])

	parts, err := client.FetchParts(t.Context(), imap.FetchPartsParams{
		UIDs:     []uint32{1},
		Paths:    [][]int{{1}, {2}},
		MaxBytes: 8,
	})
	require.NoError(t, err)
	assert.Equal(t, map[uint32][][]byte{1: {[]byte("The resu"), []byte("JVBERi0x")}}, parts)

	parts, err = client.FetchParts(t.Context(), imap.FetchPartsParams{UIDs: []uint32{3}, Paths: [][]int{{1}}, MaxBytes: 1 << 20})
	require.NoError(t, err)
	assert.Equal(t, "Hello there.\r\n", string(parts[3][0]))

	var part bytes.Buffer
	require.NoError(t, client.WritePart(t.Context(), imap.WritePartParams{UID: 1, Path: []int{2}, Writer: &part}))
	assert.Equal(t, "JVBERi0xLjQK", part.String(), "the part comes in its transfer encoding")

	err = client.WritePart(t.Context(), imap.WritePartParams{UID: 99, Path: []int{2}, Writer: io.Discard})
	require.ErrorIs(t, err, imap.ErrPartNotFound)

	state, err = client.ExamineMailbox(t.Context(), "INBOX")
	require.NoError(t, err)
	flags, err = client.FetchFlags(t.Context(), 0)
	require.NoError(t, err)
	assert.False(t, flags[2].Flags.Seen, "fetching never marks mail read")
}

func TestIdle(t *testing.T) {
	server := imaptest.Start(t, imaptest.Options{})
	client := dialAndLogin(t, server.Server, server.TLSConfig)

	_, err := client.ExamineMailbox(t.Context(), "INBOX")
	require.NoError(t, err)

	start := time.Now()
	require.NoError(t, client.Idle(t.Context(), 50*time.Millisecond))
	assert.GreaterOrEqual(t, time.Since(start), 50*time.Millisecond, "nothing changed, so it waits until the timeout")

	done := make(chan error, 1)
	go func() {
		done <- client.Idle(t.Context(), time.Minute)
	}()

	time.Sleep(50 * time.Millisecond)
	server.Append(t, "INBOX", plainMessage("new"), time.Now())

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("idle did not return after new mail")
	}

	uids, err := client.SearchUIDs(t.Context(), 1)
	require.NoError(t, err)
	assert.Equal(t, []uint32{1}, uids, "the connection works after idle")
}

func TestIdleStopsWhenContextEnds(t *testing.T) {
	server := imaptest.Start(t, imaptest.Options{})
	client := dialAndLogin(t, server.Server, server.TLSConfig)

	_, err := client.ExamineMailbox(t.Context(), "INBOX")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	err = client.Idle(ctx, time.Minute)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestSearchMessages(t *testing.T) {
	server := imaptest.Start(t, imaptest.Options{})
	received := time.Date(2026, 12, 3, 9, 42, 0, 0, time.UTC)
	message := func(headers, body string) []byte {
		return []byte(headers + "Content-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n")
	}
	server.Append(t, "INBOX", message("From: Lena <lena@nordicstudio.co>\r\nTo: ana@stint.dev\r\nSubject: Invoice\r\n", "The license key."), received, goimap.FlagSeen)
	server.Append(t, "INBOX", message("From: ops@stint.dev\r\nTo: ana@stint.dev\r\nCc: lena@nordicstudio.co\r\nSubject: Deploy\r\n", "Shipped."), received.Add(24*time.Hour), goimap.FlagFlagged)
	server.Append(t, "INBOX", message("From: ops@stint.dev\r\nTo: ana@stint.dev\r\nSubject: Weekly\r\nMessage-ID: <zebra@stint.dev>\r\nX-Note: license\r\n", "Nothing here."), received.Add(48*time.Hour))

	client := dialAndLogin(t, server.Server, server.TLSConfig)
	_, err := client.ExamineMailbox(t.Context(), "INBOX")
	require.NoError(t, err)

	search := func(filter domain.SearchFilter) []uint32 {
		uids, err := client.SearchMessages(t.Context(), imap.SearchQuery{Raw: "ignored", Filter: filter})
		require.NoError(t, err)

		return uids
	}
	day := func(d int) *time.Time { return new(received.Add(time.Duration(d) * 24 * time.Hour)) }

	assert.Equal(t, []uint32{1}, search(domain.SearchFilter{Words: []string{"license"}}), "the body counts, other headers do not")
	assert.Empty(t, search(domain.SearchFilter{Words: []string{"zebra"}}), "the Message-ID is not searched")
	assert.Equal(t, []uint32{1, 2}, search(domain.SearchFilter{Words: []string{"lena"}}), "From and Cc")
	assert.Equal(t, []uint32{2}, search(domain.SearchFilter{Words: []string{"deploy", "shipped"}}))
	assert.Equal(t, []uint32{1}, search(domain.SearchFilter{Phrases: []string{"license key"}}))
	assert.Equal(t, []uint32{2, 3}, search(domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnFrom, Word: "ops"}}}))
	assert.Equal(t, []uint32{1}, search(domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnSubject, Word: "invoice"}}}))
	assert.Equal(t, []uint32{2}, search(domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnTo, Word: "lena"}}}))
	assert.Equal(t, []uint32{1, 2, 3}, search(domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnAttachments, Word: "pdf"}}}), "attachment names are left to the local search")
	assert.Equal(t, []uint32{1}, search(domain.SearchFilter{From: []string{"lena@nordicstudio.co"}}))
	assert.Equal(t, []uint32{2}, search(domain.SearchFilter{To: []string{"lena@nordicstudio.co"}}))
	assert.Equal(t, []uint32{2}, search(domain.SearchFilter{Words: []string{"lena"}, NotWords: []string{"license"}}))
	assert.Equal(t, []uint32{1, 3}, search(domain.SearchFilter{NotColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnSubject, Word: "deploy"}}}))
	assert.Equal(t, []uint32{1}, search(domain.SearchFilter{Seen: new(true)}))
	assert.Equal(t, []uint32{2, 3}, search(domain.SearchFilter{Seen: new(false)}))
	assert.Equal(t, []uint32{2}, search(domain.SearchFilter{Flagged: true}))
	assert.Equal(t, []uint32{2, 3}, search(domain.SearchFilter{After: day(1)}))
	assert.Equal(t, []uint32{1, 2}, search(domain.SearchFilter{Before: day(2)}))
	assert.Empty(t, search(domain.SearchFilter{Words: []string{"nowhere"}}))
}

func TestAppendFindAndExpunge(t *testing.T) {
	server := imaptest.Start(t, imaptest.Options{})
	require.NoError(t, server.User.Create("Drafts", nil))
	client := dialAndLogin(t, server.Server, server.TLSConfig)
	ctx := t.Context()

	draft := func(id string) []byte {
		return []byte("From: ana@stint.dev\r\nSubject: Plan\r\nMessage-ID: <" + id + ">\r\n\r\nWords\r\n")
	}

	var uids []uint32
	for _, id := range []string{"v1@stint.dev", "v2@stint.dev"} {
		res, err := client.AppendMessage(ctx, imap.AppendParams{
			Path:  "Drafts",
			Raw:   draft(id),
			Flags: []goimap.Flag{goimap.FlagDraft},
			Date:  time.Now(),
		})
		require.NoError(t, err)
		assert.NotZero(t, res.UIDValidity, "the server names the UID")
		uids = append(uids, res.UID)
	}
	assert.Equal(t, []uint32{1, 2}, uids)

	require.NoError(t, client.SelectMailbox(ctx, "Drafts"))
	found, err := client.SearchMessageID(ctx, "v1@stint.dev")
	require.NoError(t, err)
	assert.Equal(t, []uint32{1}, found)

	require.NoError(t, client.ExpungeMessages(ctx, found))

	found, err = client.SearchMessageID(ctx, "v1@stint.dev")
	require.NoError(t, err)
	assert.Empty(t, found)

	all, err := client.SearchUIDs(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint32{2}, all, "only the expunged draft is gone")
}

func TestExpungeWithoutUIDPlusKeepsTheMailbox(t *testing.T) {
	caps := goimap.CapSet{}
	for c := range imaptest.DefaultCaps {
		if c != goimap.CapUIDPlus {
			caps[c] = struct{}{}
		}
	}

	server := imaptest.Start(t, imaptest.Options{Caps: caps})
	require.NoError(t, server.User.Create("Drafts", nil))
	client := dialAndLogin(t, server.Server, server.TLSConfig)
	ctx := t.Context()

	for _, id := range []string{"v1@stint.dev", "other@stint.dev"} {
		_, err := client.AppendMessage(ctx, imap.AppendParams{
			Path: "Drafts",
			Raw:  []byte("From: ana@stint.dev\r\nMessage-ID: <" + id + ">\r\n\r\nWords\r\n"),
			Date: time.Now(),
		})
		require.NoError(t, err)
	}

	require.NoError(t, client.SelectMailbox(ctx, "Drafts"))
	other, err := client.SearchMessageID(ctx, "other@stint.dev")
	require.NoError(t, err)
	require.NoError(t, client.StoreFlag(ctx, imap.StoreFlagParams{UIDs: other, Flag: goimap.FlagDeleted, Value: true}))

	found, err := client.SearchMessageID(ctx, "v1@stint.dev")
	require.NoError(t, err)
	require.ErrorIs(t, client.ExpungeMessages(ctx, found), imap.ErrNoUIDPlus)

	all, err := client.SearchUIDs(ctx, 1)
	require.NoError(t, err)
	assert.Equal(t, []uint32{1, 2}, all, "another app's deleted message stays")
}
