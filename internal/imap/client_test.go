package imap_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"io"
	"log"
	"math/big"
	"net"
	"sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
)

const (
	testUser     = "ana@stint.dev"
	testPassword = "app-password"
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

	cert, pool := newCertificate(t)
	serverTLS := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}

	mem := imapmemserver.New()
	mem.AddUser(imapmemserver.NewUser(testUser, testPassword))

	caps := opts.caps
	if caps == nil {
		caps = goimap.CapSet{
			goimap.CapIMAP4rev1:    {},
			goimap.CapListExtended: {},
			goimap.CapSpecialUse:   {},
		}
	}

	ts := &testServer{mailboxes: gmailMailboxes}
	serverOpts := &imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &listSession{Session: mem.NewSession(), server: ts}, nil, nil
		},
		Caps:   caps,
		Logger: log.New(io.Discard, "", 0),
	}

	var ln net.Listener
	var err error
	switch opts.security {
	case domain.IMAPSecurityTLS:
		ln, err = tls.Listen("tcp", "127.0.0.1:0", serverTLS)
	case domain.IMAPSecuritySTARTTLS:
		serverOpts.TLSConfig = serverTLS
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	require.NoError(t, err)

	server := imapserver.New(serverOpts)
	go func() {
		_ = server.Serve(ln)
	}()
	t.Cleanup(func() {
		_ = server.Close()
	})

	ts.server = imap.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: opts.security}

	return ts, &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
}

func newCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "inbie test"},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)

	parsed, err := x509.ParseCertificate(der)
	require.NoError(t, err)

	pool := x509.NewCertPool()
	pool.AddCert(parsed)

	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, pool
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
	{Path: "INBOX", Role: role(domain.MailboxRoleInbox)},
	{Path: "[Gmail]"},
	{Path: "[Gmail]/All Mail", Role: role(domain.MailboxRoleAll)},
	{Path: "[Gmail]/Drafts", Role: role(domain.MailboxRoleDrafts)},
	{Path: "[Gmail]/Sent Mail", Role: role(domain.MailboxRoleSent)},
	{Path: "[Gmail]/Spam"},
	{Path: "[Gmail]/Trash", Role: role(domain.MailboxRoleTrash)},
	{Path: "Receipts"},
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
	assert.Equal(t, imap.Mailbox{Path: "INBOX", Role: role(domain.MailboxRoleInbox)}, mailboxes[0])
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
