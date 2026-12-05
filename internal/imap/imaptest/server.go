package imaptest

import (
	"bytes"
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
	"slices"
	"sync"
	"testing"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
)

// The login of the test user.
const (
	User     = "ana@stint.dev"
	Password = "app-password"
)

// DefaultCaps are the capabilities a test server announces unless Options sets them.
var DefaultCaps = goimap.CapSet{
	goimap.CapIMAP4rev1:    {},
	goimap.CapListExtended: {},
	goimap.CapSpecialUse:   {},
	goimap.CapIdle:         {},
	goimap.CapESearch:      {},
	goimap.CapUIDPlus:      {},
}

// Options configure a test server.
type Options struct {
	// Security is TLS when empty.
	Security domain.IMAPSecurity
	Caps     goimap.CapSet
	// WrapSession changes what a session answers.
	WrapSession func(imapserver.Session) imapserver.Session
	// Mailboxes, when set, is what LIST answers, because the in-memory server keeps no
	// special-use attributes. SetMailboxes changes it.
	Mailboxes []goimap.ListData
}

// Server is an in-memory IMAP server on a local port, with one user.
type Server struct {
	Server imap.Server
	// TLSConfig trusts the server's certificate.
	TLSConfig *tls.Config
	User      *imapmemserver.User

	mu        sync.Mutex
	mailboxes []goimap.ListData
}

// SetMailboxes changes what LIST answers on a server started with Options.Mailboxes.
func (s *Server) SetMailboxes(mailboxes []goimap.ListData) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.mailboxes = mailboxes
}

func (s *Server) listed() []goimap.ListData {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.mailboxes)
}

// listSession answers LIST with the server's fixed mailboxes.
type listSession struct {
	imapserver.Session
	server *Server
}

func (l *listSession) List(w *imapserver.ListWriter, _ string, _ []string, options *goimap.ListOptions) error {
	for _, data := range l.server.listed() {
		if !options.ReturnSpecialUse {
			data.Attrs = slices.DeleteFunc(slices.Clone(data.Attrs), isSpecialUse)
		}

		if err := w.WriteList(&data); err != nil {
			return err
		}
	}

	return nil
}

func isSpecialUse(attr goimap.MailboxAttr) bool {
	switch attr {
	case goimap.MailboxAttrAll, goimap.MailboxAttrArchive, goimap.MailboxAttrDrafts, goimap.MailboxAttrFlagged,
		goimap.MailboxAttrJunk, goimap.MailboxAttrSent, goimap.MailboxAttrTrash:
		return true
	}

	return false
}

// Start serves IMAP on a local port until the test ends.
func Start(t testing.TB, opts Options) *Server {
	t.Helper()

	cert, pool := newCertificate(t)
	serverTLS := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}

	mem := imapmemserver.New()
	user := imapmemserver.NewUser(User, Password)
	require.NoError(t, user.Create("INBOX", nil))
	mem.AddUser(user)

	caps := opts.Caps
	if caps == nil {
		caps = DefaultCaps
	}

	ts := &Server{User: user, mailboxes: opts.Mailboxes}
	serverOpts := &imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			session := mem.NewSession()
			if opts.Mailboxes != nil {
				session = &listSession{Session: session, server: ts}
			}

			if opts.WrapSession != nil {
				session = opts.WrapSession(session)
			}

			return session, nil, nil
		},
		Caps:   caps,
		Logger: log.New(io.Discard, "", 0),
	}

	security := opts.Security
	if security == "" {
		security = domain.IMAPSecurityTLS
	}

	var ln net.Listener
	var err error
	switch security {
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

	ts.Server = imap.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: security}
	ts.TLSConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}

	return ts
}

// Append adds a raw message to the mailbox, with flags, received at date.
func (s *Server) Append(t testing.TB, mailbox string, raw []byte, date time.Time, flags ...goimap.Flag) goimap.UID {
	t.Helper()

	data, err := s.User.Append(mailbox, literal{Reader: bytes.NewReader(raw), size: int64(len(raw))}, &goimap.AppendOptions{
		Flags: flags,
		Time:  date,
	})
	require.NoError(t, err)

	return data.UID
}

type literal struct {
	*bytes.Reader
	size int64
}

func (l literal) Size() int64 {
	return l.size
}

// newCertificate returns a self-signed certificate for 127.0.0.1 and a pool that
// trusts it.
func newCertificate(t testing.TB) (tls.Certificate, *x509.CertPool) {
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

// Listen serves raw connections on a local TLS port with the server's certificate,
// for tests that script the server's answers. It returns the server address and a TLS
// config that trusts it.
func Listen(t testing.TB, serve func(net.Conn)) (imap.Server, *tls.Config) {
	t.Helper()

	cert, pool := newCertificate(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = ln.Close()
	})

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			go func() {
				defer conn.Close()
				serve(conn)
			}()
		}
	}()

	return imap.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: domain.IMAPSecurityTLS},
		&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
}
