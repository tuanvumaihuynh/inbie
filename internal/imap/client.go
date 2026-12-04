package imap

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// ErrConnect is returned when the server cannot be reached or its TLS handshake fails.
var ErrConnect = errors.New("connect to the IMAP server")

// LoginError is the server's refusal of a username and password.
type LoginError struct {
	// Text is what the server said, such as a hint to use an app password.
	Text string
}

func (e *LoginError) Error() string {
	return "the IMAP server refused the login: " + e.Text
}

// Server is where an IMAP server listens and how the connection is encrypted.
type Server struct {
	Host     string
	Port     int
	Security domain.IMAPSecurity
}

func (s Server) address() string {
	return net.JoinHostPort(s.Host, strconv.Itoa(s.Port))
}

// Mailbox is a mailbox the server lists.
type Mailbox struct {
	Path string
	// Role is nil for a mailbox with no special use the core keeps.
	Role *domain.MailboxRole
}

const defaultDialTimeout = 30 * time.Second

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

// DialTimeout limits how long opening a connection takes, TLS handshake included.
func DialTimeout(d time.Duration) Option {
	return func(cfg *cfg) {
		cfg.dialTimeout = d
	}
}

func (c *cfg) validate() error {
	if c.dialTimeout <= 0 {
		return errors.New("dial timeout must be positive")
	}

	return nil
}

// Dialer opens connections to IMAP servers.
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

// Dial connects to server and reads its greeting. A failure to reach the server or to
// set up TLS wraps ErrConnect.
func (d *Dialer) Dial(ctx context.Context, server Server) (*Client, error) {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.dialTimeout)
	defer cancel()

	address := server.address()
	netDialer := &net.Dialer{}

	var client *imapclient.Client
	switch server.Security {
	case domain.IMAPSecurityTLS:
		tlsConfig := d.tlsConfig(server.Host)
		if tlsConfig.NextProtos == nil {
			tlsConfig.NextProtos = []string{"imap"}
		}

		conn, err := (&tls.Dialer{NetDialer: netDialer, Config: tlsConfig}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrConnect, address, err)
		}

		client = imapclient.New(conn, nil)
	case domain.IMAPSecuritySTARTTLS:
		conn, err := netDialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrConnect, address, err)
		}

		stop := context.AfterFunc(ctx, func() { conn.Close() })
		client, err = imapclient.NewStartTLS(conn, &imapclient.Options{TLSConfig: d.tlsConfig(server.Host)})
		if !stop() {
			err = errors.Join(err, ctx.Err())
		}

		if err != nil {
			if client != nil {
				client.Close()
			}

			return nil, fmt.Errorf("%w %s: start tls: %w", ErrConnect, address, err)
		}
	default:
		return nil, fmt.Errorf("unknown security %q", server.Security)
	}

	c := &Client{client: client}
	if err := c.run(ctx, client.WaitGreeting); err != nil {
		client.Close()
		return nil, fmt.Errorf("%w %s: read greeting: %w", ErrConnect, address, err)
	}

	return c, nil
}

// LoginAndListMailboxesParams is what LoginAndListMailboxes needs.
type LoginAndListMailboxesParams struct {
	Server   Server
	Username string
	Password string
}

// LoginAndListMailboxes connects to a server, logs in, lists the mailboxes, and logs out.
// It checks a login before an account is saved.
func (d *Dialer) LoginAndListMailboxes(ctx context.Context, params LoginAndListMailboxesParams) (_ []Mailbox, err error) {
	client, err := d.Dial(ctx, params.Server)
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := client.Close(); closeErr != nil && err == nil {
			err = fmt.Errorf("close connection: %w", closeErr)
		}
	}()

	if err := client.Login(ctx, params.Username, params.Password); err != nil {
		return nil, err
	}

	mailboxes, err := client.ListMailboxes(ctx)
	if err != nil {
		return nil, err
	}

	if err := client.Logout(ctx); err != nil {
		return nil, err
	}

	return mailboxes, nil
}

// Client is a connection to an IMAP server. A command waits until it ends or ctx ends;
// when ctx ends first, the connection is closed.
type Client struct {
	client *imapclient.Client
}

// run runs f, closing the connection when ctx ends first.
func (c *Client) run(ctx context.Context, f func() error) error {
	stop := context.AfterFunc(ctx, func() { c.client.Close() })
	err := f()
	if !stop() {
		return errors.Join(err, ctx.Err())
	}

	return err
}

// Login logs in with a username and password. A refusal is a *LoginError.
func (c *Client) Login(ctx context.Context, username, password string) error {
	err := c.run(ctx, c.client.Login(username, password).Wait)
	if err != nil {
		var imapErr *goimap.Error
		if errors.As(err, &imapErr) && imapErr.Type == goimap.StatusResponseTypeNo {
			return &LoginError{Text: imapErr.Text}
		}

		return fmt.Errorf("log in: %w", err)
	}

	return nil
}

// ListMailboxes lists every mailbox with its role. The roles come from SPECIAL-USE
// attributes, which are asked for when the server supports them.
func (c *Client) ListMailboxes(ctx context.Context) ([]Mailbox, error) {
	var list []*goimap.ListData
	err := c.run(ctx, func() error {
		var options *goimap.ListOptions
		caps := c.client.Caps()
		if caps.Has(goimap.CapSpecialUse) && (caps.Has(goimap.CapListExtended) || caps.Has(goimap.CapIMAP4rev2)) {
			options = &goimap.ListOptions{ReturnSpecialUse: true}
		}

		var err error
		list, err = c.client.List("", "*", options).Collect()

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list mailboxes: %w", err)
	}

	mailboxes := make([]Mailbox, len(list))
	for i, data := range list {
		mailboxes[i] = mailboxFromList(data)
	}

	return mailboxes, nil
}

// Logout tells the server the client is done. Close still has to be called.
func (c *Client) Logout(ctx context.Context) error {
	if err := c.run(ctx, c.client.Logout().Wait); err != nil {
		return fmt.Errorf("log out: %w", err)
	}

	return nil
}

// Close closes the connection.
func (c *Client) Close() error {
	return c.client.Close()
}

var roles = map[goimap.MailboxAttr]domain.MailboxRole{
	goimap.MailboxAttrSent:    domain.MailboxRoleSent,
	goimap.MailboxAttrDrafts:  domain.MailboxRoleDrafts,
	goimap.MailboxAttrArchive: domain.MailboxRoleArchive,
	goimap.MailboxAttrTrash:   domain.MailboxRoleTrash,
	goimap.MailboxAttrAll:     domain.MailboxRoleAll,
}

func mailboxFromList(data *goimap.ListData) Mailbox {
	mailbox := Mailbox{Path: data.Mailbox}
	if strings.EqualFold(data.Mailbox, "INBOX") {
		role := domain.MailboxRoleInbox
		mailbox.Role = &role

		return mailbox
	}

	for _, attr := range data.Attrs {
		if role, ok := roles[attr]; ok {
			mailbox.Role = &role
			break
		}
	}

	return mailbox
}
