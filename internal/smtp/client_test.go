package smtp_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	gosync "sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/smtp"
)

const (
	user     = "ana@stint.dev"
	password = "app-password"
)

type received struct {
	from       string
	recipients []string
	data       string
}

// backend is an SMTP server that takes one login and refuses mail to unknown@stint.dev.
type backend struct {
	mu       gosync.Mutex
	received []received
}

func (b *backend) NewSession(*gosmtp.Conn) (gosmtp.Session, error) {
	return &session{b: b}, nil
}

func (b *backend) messages() []received {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]received(nil), b.received...)
}

type session struct {
	b      *backend
	authed bool
	msg    received
}

func (s *session) AuthMechanisms() []string {
	return []string{sasl.Plain}
}

func (s *session) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, username, pass string) error {
		if username != user || pass != password {
			return gosmtp.ErrAuthFailed
		}

		s.authed = true

		return nil
	}), nil
}

func (s *session) Mail(from string, _ *gosmtp.MailOptions) error {
	if !s.authed {
		return gosmtp.ErrAuthRequired
	}

	s.msg.from = from

	return nil
}

func (s *session) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	if to == "unknown@stint.dev" {
		return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 1, 1}, Message: "No such user"}
	}

	s.msg.recipients = append(s.msg.recipients, to)

	return nil
}

func (s *session) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}

	s.msg.data = string(data)
	s.b.mu.Lock()
	s.b.received = append(s.b.received, s.msg)
	s.b.mu.Unlock()

	return nil
}

func (s *session) Reset()        { s.msg = received{} }
func (s *session) Logout() error { return nil }

func certificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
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

// start serves b on a local port, with TLS from the start or after STARTTLS, and returns
// the server and a dialer that trusts it.
func start(t *testing.T, b *backend, security domain.SMTPSecurity) (smtp.Server, *smtp.Dialer) {
	t.Helper()

	cert, pool := certificate(t)
	tlsConfig := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}

	server := gosmtp.NewServer(b)
	server.Domain = "localhost"
	server.TLSConfig = tlsConfig

	var ln net.Listener
	var err error
	if security == domain.SMTPSecurityTLS {
		ln, err = tls.Listen("tcp", "127.0.0.1:0", tlsConfig)
	} else {
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	require.NoError(t, err)

	go func() { _ = server.Serve(ln) }()
	t.Cleanup(func() { _ = server.Close() })

	dialer, err := smtp.NewDialer(smtp.TLSConfig(&tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}))
	require.NoError(t, err)

	return smtp.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: security}, dialer
}

const message = "From: ana@stint.dev\r\nTo: bo@stint.dev\r\nSubject: Hi\r\n\r\nHello\r\n"

func TestSend(t *testing.T) {
	for _, security := range []domain.SMTPSecurity{domain.SMTPSecurityTLS, domain.SMTPSecuritySTARTTLS} {
		t.Run(string(security), func(t *testing.T) {
			b := &backend{}
			server, dialer := start(t, b, security)
			login := smtp.LoginParams{Server: server, Username: user, Password: password}

			require.NoError(t, dialer.CheckLogin(t.Context(), login))

			err := dialer.Send(t.Context(), smtp.SendParams{
				Login:      login,
				From:       user,
				Recipients: []string{"bo@stint.dev", "cy@stint.dev"},
				Message:    []byte(message),
			})
			require.NoError(t, err)
			assert.Equal(t, []received{{
				from:       user,
				recipients: []string{"bo@stint.dev", "cy@stint.dev"},
				data:       message,
			}}, b.messages())
		})
	}
}

func TestSendRefusedLogin(t *testing.T) {
	server, dialer := start(t, &backend{}, domain.SMTPSecurityTLS)
	login := smtp.LoginParams{Server: server, Username: user, Password: "wrong"}

	err := dialer.CheckLogin(t.Context(), login)
	loginErr, ok := errors.AsType[*smtp.LoginError](err)
	require.True(t, ok, err)
	assert.Equal(t, "Authentication failed", loginErr.Text)

	err = dialer.Send(t.Context(), smtp.SendParams{Login: login, From: user, Recipients: []string{"bo@stint.dev"}, Message: []byte(message)})
	_, ok = errors.AsType[*smtp.LoginError](err)
	assert.True(t, ok, err)
}

func TestSendRefusedRecipient(t *testing.T) {
	b := &backend{}
	server, dialer := start(t, b, domain.SMTPSecurityTLS)

	err := dialer.Send(t.Context(), smtp.SendParams{
		Login:      smtp.LoginParams{Server: server, Username: user, Password: password},
		From:       user,
		Recipients: []string{"unknown@stint.dev"},
		Message:    []byte(message),
	})
	refused, ok := errors.AsType[*smtp.RefusedError](err)
	require.True(t, ok, err)
	assert.Equal(t, 550, refused.Code)
	assert.Equal(t, "No such user", refused.Text)
	assert.Empty(t, b.messages())
}

func TestSendUnreachable(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())

	dialer, err := smtp.NewDialer()
	require.NoError(t, err)

	err = dialer.CheckLogin(t.Context(), smtp.LoginParams{
		Server: smtp.Server{Host: "127.0.0.1", Port: port, Security: domain.SMTPSecurityTLS},
	})
	require.ErrorIs(t, err, smtp.ErrConnect)
}

func TestSendUntrustedCertificate(t *testing.T) {
	server, _ := start(t, &backend{}, domain.SMTPSecuritySTARTTLS)

	dialer, err := smtp.NewDialer()
	require.NoError(t, err)

	err = dialer.CheckLogin(t.Context(), smtp.LoginParams{Server: server, Username: user, Password: password})
	require.ErrorIs(t, err, smtp.ErrConnect)
}

func TestSendStopsWithTheContext(t *testing.T) {
	// The server accepts the connection and never greets.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}

			t.Cleanup(func() { _ = conn.Close() })
		}
	}()

	dialer, err := smtp.NewDialer()
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	err = dialer.CheckLogin(ctx, smtp.LoginParams{
		Server: smtp.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: domain.SMTPSecuritySTARTTLS},
	})
	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
}
