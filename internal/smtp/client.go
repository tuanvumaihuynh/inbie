package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/emersion/go-sasl"
	gosmtp "github.com/emersion/go-smtp"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// ErrConnect is returned when the server cannot be reached or its TLS handshake fails.
var ErrConnect = errors.New("connect to the SMTP server")

// LoginError is the server's refusal of a username and password.
type LoginError struct {
	// Text is what the server said, such as a hint to use an app password.
	Text string
}

func (e *LoginError) Error() string {
	return "the SMTP server refused the login: " + e.Text
}

// RefusedError is the server's refusal of a message for good, a 5xx reply, such as an
// unknown recipient. Sending it again fails the same way.
type RefusedError struct {
	Code int
	Text string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("the SMTP server refused the message: %d %s", e.Code, e.Text)
}

// Server is where an SMTP server listens and how the connection is encrypted.
type Server struct {
	Host     string
	Port     int
	Security domain.SMTPSecurity
}

func (s Server) address() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

const (
	defaultDialTimeout = 30 * time.Second
	// sendTimeout limits a whole send, so a server that stops answering does not hold
	// the outbox.
	sendTimeout = 5 * time.Minute
)

// Option configures a Dialer in NewDialer.
type Option func(*cfg)

type cfg struct {
	tlsConfig   *tls.Config
	dialTimeout time.Duration
}

// TLSConfig sets the TLS configuration of the connections; the server name is filled in
// from the host. Tests use it to trust their own certificate.
func TLSConfig(c *tls.Config) Option {
	return func(cfg *cfg) {
		cfg.tlsConfig = c
	}
}

func (c *cfg) validate() error {
	if c.dialTimeout <= 0 {
		return errors.New("dial timeout must be positive")
	}

	return nil
}

// Dialer opens connections to SMTP servers.
type Dialer struct {
	cfg cfg
}

// NewDialer returns a Dialer.
func NewDialer(opts ...Option) (*Dialer, error) {
	c := cfg{dialTimeout: defaultDialTimeout}
	for _, opt := range opts {
		opt(&c)
	}

	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("new dialer: %w", err)
	}

	return &Dialer{cfg: c}, nil
}

func (d *Dialer) tlsConfig(host string) *tls.Config {
	c := &tls.Config{MinVersion: tls.VersionTLS12}
	if d.cfg.tlsConfig != nil {
		c = d.cfg.tlsConfig.Clone()
	}

	if c.ServerName == "" {
		c.ServerName = host
	}

	return c
}

// LoginParams is a login to check.
type LoginParams struct {
	Server   Server
	Username string
	Password string
}

// CheckLogin connects to a server, logs in, and quits. A refused login is a
// *LoginError.
func (d *Dialer) CheckLogin(ctx context.Context, params LoginParams) error {
	return d.session(ctx, params, func(*gosmtp.Client) error { return nil })
}

// SendParams is a message to send.
type SendParams struct {
	Login LoginParams
	// From is the envelope sender.
	From string
	// Recipients are every address the message goes to, Bcc included.
	Recipients []string
	// Message is the whole message, headers and body, without a Bcc header.
	Message []byte
}

// Send logs in and sends a message. A refused login is a *LoginError, and a message the
// server refuses for good a *RefusedError; any other error may pass with a retry.
func (d *Dialer) Send(ctx context.Context, params SendParams) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()

	return d.session(ctx, params.Login, func(c *gosmtp.Client) error {
		if err := c.SendMail(params.From, params.Recipients, bytes.NewReader(params.Message)); err != nil {
			return refusal(fmt.Errorf("send mail: %w", err))
		}

		return nil
	})
}

// session connects, logs in, runs f, and quits. The connection closes when ctx ends.
func (d *Dialer) session(ctx context.Context, params LoginParams, f func(*gosmtp.Client) error) (err error) {
	client, err := d.dial(ctx, params.Server)
	if err != nil {
		return err
	}
	defer client.Close()

	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer func() {
		if !stop() {
			err = errors.Join(err, ctx.Err())
		}
	}()

	if err := client.Auth(sasl.NewPlainClient("", params.Username, params.Password)); err != nil {
		if smtpErr, ok := errors.AsType[*gosmtp.SMTPError](err); ok && smtpErr.Code >= 500 {
			return &LoginError{Text: smtpErr.Message}
		}

		return fmt.Errorf("log in: %w", err)
	}

	if err := f(client); err != nil {
		return err
	}

	if err := client.Quit(); err != nil {
		return fmt.Errorf("quit: %w", err)
	}

	return nil
}

func (d *Dialer) dial(ctx context.Context, server Server) (*gosmtp.Client, error) {
	dialCtx, cancel := context.WithTimeout(ctx, d.cfg.dialTimeout)
	defer cancel()

	address := server.address()
	netDialer := &net.Dialer{}

	switch server.Security {
	case domain.SMTPSecurityTLS:
		conn, err := (&tls.Dialer{NetDialer: netDialer, Config: d.tlsConfig(server.Host)}).DialContext(dialCtx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrConnect, address, err)
		}

		return gosmtp.NewClient(conn), nil
	case domain.SMTPSecuritySTARTTLS:
		conn, err := netDialer.DialContext(dialCtx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrConnect, address, err)
		}

		stop := context.AfterFunc(dialCtx, func() { conn.Close() })
		client, err := gosmtp.NewClientStartTLS(conn, d.tlsConfig(server.Host))
		if err == nil {
			// The TLS handshake waits for the next command; EHLO runs it here, so a bad
			// certificate fails the connection rather than the login.
			if err = client.Hello("localhost"); err != nil {
				client.Close()
			}
		}

		if !stop() {
			err = errors.Join(err, dialCtx.Err())
		}

		if err != nil {
			conn.Close()

			return nil, fmt.Errorf("%w %s: start tls: %w", ErrConnect, address, err)
		}

		return client, nil
	default:
		return nil, fmt.Errorf("unknown security %q", server.Security)
	}
}

// refusal turns a 5xx reply in err into a *RefusedError.
func refusal(err error) error {
	if smtpErr, ok := errors.AsType[*gosmtp.SMTPError](err); ok && smtpErr.Code >= 500 {
		return &RefusedError{Code: smtpErr.Code, Text: smtpErr.Message}
	}

	return err
}
