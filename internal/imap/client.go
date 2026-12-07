package imap

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	gomime "mime"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	goimap "github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-message/charset"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

// ErrConnect is returned when the server cannot be reached or its TLS handshake fails.
var ErrConnect = errors.New("connect to the IMAP server")

// ErrServerClosed is returned when the server closed the connection while the client
// waited, as servers do to IDLE connections after a while.
var ErrServerClosed = errors.New("the IMAP server closed the connection")

// ErrPartNotFound is returned when the server sends no data for a message part, as when
// the message is gone.
var ErrPartNotFound = errors.New("the server sent no such message part")

// ErrNoUIDPlus is returned when deleting single messages needs UIDPLUS and the server
// lacks it.
var ErrNoUIDPlus = errors.New("the IMAP server cannot expunge single messages without UIDPLUS")

// IsRefused reports whether err is the server's refusal of a command, a NO or BAD
// answer, rather than a lost connection.
func IsRefused(err error) bool {
	var imapErr *goimap.Error

	return errors.As(err, &imapErr)
}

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
	// Delimiter separates the levels of Path, empty when the server keeps a flat list.
	Delimiter string
	// Role is nil for a mailbox with no special use the core keeps.
	Role *domain.MailboxRole
	// NoSelect is set for a name that holds no mail, such as a parent folder.
	NoSelect bool
	// Virtual is set for a mailbox that holds copies of mail from other mailboxes: the
	// flagged mail, or Gmail's Important.
	Virtual bool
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

	c := &Client{changed: make(chan struct{}, 1)}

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

		client = imapclient.New(conn, c.clientOptions(nil))
	case domain.IMAPSecuritySTARTTLS:
		conn, err := netDialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("%w %s: %w", ErrConnect, address, err)
		}

		stop := context.AfterFunc(ctx, func() { conn.Close() })
		client, err = imapclient.NewStartTLS(conn, c.clientOptions(d.tlsConfig(server.Host)))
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

	c.client = client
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
// when ctx ends first, the connection is closed. A Client runs one command at a time.
type Client struct {
	client *imapclient.Client
	// changed holds a value when the server reported new, removed or changed mail
	// outside a command's own answer.
	changed chan struct{}
	// selected is the path of the open mailbox, and writable is set when SelectMailbox
	// opened it.
	selected string
	writable bool
}

func (c *Client) clientOptions(tlsConfig *tls.Config) *imapclient.Options {
	return &imapclient.Options{
		TLSConfig:   tlsConfig,
		WordDecoder: &gomime.WordDecoder{CharsetReader: charset.Reader},
		UnilateralDataHandler: &imapclient.UnilateralDataHandler{
			Expunge: func(uint32) { c.markChanged() },
			Mailbox: func(data *imapclient.UnilateralDataMailbox) {
				if data.NumMessages != nil {
					c.markChanged()
				}
			},
			Fetch: func(msg *imapclient.FetchMessageData) {
				_, _ = msg.Collect()
				c.markChanged()
			},
		},
	}
}

// Wake ends a running Idle, or the next one, as if the server reported a change. It is
// safe to call from any goroutine.
func (c *Client) Wake() {
	c.markChanged()
}

func (c *Client) markChanged() {
	select {
	case c.changed <- struct{}{}:
	default:
	}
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
	goimap.MailboxAttrJunk:    domain.MailboxRoleJunk,
}

func mailboxFromList(data *goimap.ListData) Mailbox {
	mailbox := Mailbox{Path: data.Mailbox}
	if data.Delim != 0 {
		mailbox.Delimiter = string(data.Delim)
	}

	for _, attr := range data.Attrs {
		switch attr {
		case goimap.MailboxAttrNoSelect, goimap.MailboxAttrNonExistent:
			mailbox.NoSelect = true
		case goimap.MailboxAttrFlagged, goimap.MailboxAttrImportant:
			mailbox.Virtual = true
		}
	}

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

// SupportsCondStore reports whether the server keeps a modification sequence per
// message, so FetchFlags can ask for changed flags only.
func (c *Client) SupportsCondStore() bool {
	return c.client.Caps().Has(goimap.CapCondStore)
}

// SupportsIdle reports whether the server can tell the client about new mail while it
// waits.
func (c *Client) SupportsIdle() bool {
	return c.client.Caps().Has(goimap.CapIdle)
}

// MailboxState is how far a mailbox on the server has come.
type MailboxState struct {
	UIDValidity uint32
	// UIDNext is the UID the next message will get, 0 when the server does not say.
	UIDNext uint32
	// HighestModSeq is 0 when the server keeps no modification sequences.
	HighestModSeq uint64
	NumMessages   uint32
}

// ExamineMailbox opens the mailbox at path read-only, so fetching never marks mail
// read, and returns its state. Later fetches and searches read this mailbox.
func (c *Client) ExamineMailbox(ctx context.Context, path string) (MailboxState, error) {
	var data *goimap.SelectData
	err := c.run(ctx, func() error {
		var err error
		data, err = c.client.Select(path, &goimap.SelectOptions{
			ReadOnly:  true,
			CondStore: c.SupportsCondStore(),
		}).Wait()

		return err
	})
	if err != nil {
		c.selected = ""

		return MailboxState{}, fmt.Errorf("examine mailbox %q: %w", path, err)
	}

	c.selected, c.writable = path, false

	return MailboxState{
		UIDValidity:   data.UIDValidity,
		UIDNext:       uint32(data.UIDNext),
		HighestModSeq: data.HighestModSeq,
		NumMessages:   data.NumMessages,
	}, nil
}

// SearchUIDs returns the UIDs from from up in the open mailbox, in ascending order.
func (c *Client) SearchUIDs(ctx context.Context, from uint32) ([]uint32, error) {
	if from == 0 {
		from = 1
	}

	var data *goimap.SearchData
	err := c.run(ctx, func() error {
		var options *goimap.SearchOptions
		if caps := c.client.Caps(); caps.Has(goimap.CapESearch) || caps.Has(goimap.CapIMAP4rev2) {
			options = &goimap.SearchOptions{ReturnAll: true}
		}

		var err error
		data, err = c.client.UIDSearch(&goimap.SearchCriteria{
			UID: []goimap.UIDSet{{{Start: goimap.UID(from), Stop: 0}}},
		}, options).Wait()

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("search uids: %w", err)
	}

	// "from:*" also matches the last message when its UID is below from.
	all := data.AllUIDs()
	uids := make([]uint32, 0, len(all))
	for _, uid := range all {
		if uint32(uid) >= from {
			uids = append(uids, uint32(uid))
		}
	}

	slices.Sort(uids)

	return uids, nil
}

// SearchQuery is a search the server runs in the open mailbox. Gmail gets Raw as
// X-GM-RAW, so Gmail's own operators work. Other servers get Filter: each word or phrase
// must be in From, To, Cc, the subject or the body, never searched with TEXT, which
// also matches Received headers and Message-IDs.
type SearchQuery struct {
	Raw    string
	Filter domain.SearchFilter
}

// SearchMessages returns the UIDs of the messages in the open mailbox that query
// matches, in ascending order.
func (c *Client) SearchMessages(ctx context.Context, query SearchQuery) ([]uint32, error) {
	criteria := searchCriteria(query.Filter)
	if c.SupportsGmail() {
		criteria = goimap.SearchCriteria{GmailRaw: []string{query.Raw}}
	}

	var data *goimap.SearchData
	err := c.run(ctx, func() error {
		var options *goimap.SearchOptions
		if caps := c.client.Caps(); caps.Has(goimap.CapESearch) || caps.Has(goimap.CapIMAP4rev2) {
			options = &goimap.SearchOptions{ReturnAll: true}
		}

		var err error
		data, err = c.client.UIDSearch(&criteria, options).Wait()

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("search messages: %w", err)
	}

	all := data.AllUIDs()
	uids := make([]uint32, len(all))
	for i, uid := range all {
		uids[i] = uint32(uid)
	}

	slices.Sort(uids)

	return uids, nil
}

// searchCriteria turns the parts of filter a server can check into search keys. The
// attachment and mailbox parts are left to the local search.
func searchCriteria(filter domain.SearchFilter) goimap.SearchCriteria {
	var criteria goimap.SearchCriteria
	for _, text := range slices.Concat(filter.Words, filter.Phrases) {
		criteria.And(new(anyField(text)))
	}

	for _, cw := range filter.ColumnWords {
		if c, ok := columnCriteria(cw); ok {
			criteria.And(&c)
		}
	}

	for _, email := range filter.From {
		criteria.Header = append(criteria.Header, goimap.SearchCriteriaHeaderField{Key: "From", Value: email})
	}

	for _, email := range filter.To {
		criteria.And(new(eitherHeader(email, "To", "Cc")))
	}

	for _, text := range filter.NotWords {
		criteria.Not = append(criteria.Not, anyField(text))
	}

	for _, cw := range filter.NotColumnWords {
		if c, ok := columnCriteria(cw); ok {
			criteria.Not = append(criteria.Not, c)
		}
	}

	switch {
	case filter.Seen == nil:
	case *filter.Seen:
		criteria.Flag = append(criteria.Flag, goimap.FlagSeen)
	default:
		criteria.NotFlag = append(criteria.NotFlag, goimap.FlagSeen)
	}

	if filter.Flagged {
		criteria.Flag = append(criteria.Flag, goimap.FlagFlagged)
	}

	if filter.After != nil {
		criteria.Since = *filter.After
	}

	if filter.Before != nil {
		criteria.Before = *filter.Before
	}

	return criteria
}

// anyField matches text in From, To, Cc, the subject or the body.
func anyField(text string) goimap.SearchCriteria {
	return goimap.SearchCriteria{Or: [][2]goimap.SearchCriteria{{
		eitherHeader(text, "From", "To"),
		{Or: [][2]goimap.SearchCriteria{{
			eitherHeader(text, "Cc", "Subject"),
			{Body: []string{text}},
		}}},
	}}}
}

func eitherHeader(text, a, b string) goimap.SearchCriteria {
	return goimap.SearchCriteria{Or: [][2]goimap.SearchCriteria{{
		{Header: []goimap.SearchCriteriaHeaderField{{Key: a, Value: text}}},
		{Header: []goimap.SearchCriteriaHeaderField{{Key: b, Value: text}}},
	}}}
}

func columnCriteria(cw domain.ColumnWord) (goimap.SearchCriteria, bool) {
	switch cw.Column {
	case domain.SearchColumnSubject:
		return goimap.SearchCriteria{Header: []goimap.SearchCriteriaHeaderField{{Key: "Subject", Value: cw.Word}}}, true
	case domain.SearchColumnFrom:
		return goimap.SearchCriteria{Header: []goimap.SearchCriteriaHeaderField{{Key: "From", Value: cw.Word}}}, true
	case domain.SearchColumnTo:
		return eitherHeader(cw.Word, "To", "Cc"), true
	default:
		return goimap.SearchCriteria{}, false
	}
}

// MessageHeader is what the core keeps of a message before its body: its flags,
// envelope, size and structure.
type MessageHeader struct {
	UID          uint32
	Flags        domain.MessageFlags
	InternalDate time.Time
	Size         int64
	Envelope     mime.Envelope
	// HeaderFields are the raw mime.HeaderFields of the header.
	HeaderFields []byte
	Structure    mime.Part
	// Gmail is nil on servers without Gmail's extensions.
	Gmail *GmailItems
}

// FetchHeaders fetches the headers of the messages with uids in the open mailbox. A
// UID the server no longer has is left out.
func (c *Client) FetchHeaders(ctx context.Context, uids []uint32) ([]MessageHeader, error) {
	if len(uids) == 0 {
		return nil, nil
	}

	options := &goimap.FetchOptions{
		UID:           true,
		Flags:         true,
		InternalDate:  true,
		RFC822Size:    true,
		Envelope:      true,
		BodyStructure: &goimap.FetchItemBodyStructure{Extended: true},
		BodySection: []*goimap.FetchItemBodySection{{
			Specifier:    goimap.PartSpecifierHeader,
			HeaderFields: mime.HeaderFields,
			Peek:         true,
		}},
	}
	gmail := c.SupportsGmail()
	if gmail {
		options.GmailMsgID = true
		options.GmailThrID = true
		options.GmailLabels = true
	}

	bufs, err := c.fetch(ctx, uidSet(uids), options)
	if err != nil {
		return nil, fmt.Errorf("fetch headers: %w", err)
	}

	headers := make([]MessageHeader, 0, len(bufs))
	for _, buf := range bufs {
		if buf.UID == 0 {
			continue
		}

		header := MessageHeader{
			UID:          uint32(buf.UID),
			Flags:        flagsFromIMAP(buf.Flags),
			InternalDate: buf.InternalDate,
			Size:         buf.RFC822Size,
			Structure:    partFromIMAP(buf.BodyStructure),
		}
		if buf.Envelope != nil {
			header.Envelope = envelopeFromIMAP(buf.Envelope)
		}

		for _, section := range buf.BodySection {
			if section.Section != nil && section.Section.Specifier == goimap.PartSpecifierHeader {
				header.HeaderFields = section.Bytes
			}
		}

		if gmail {
			header.Gmail, err = gmailItemsFromBuffer(buf)
			if err != nil {
				return nil, fmt.Errorf("fetch headers: %w", err)
			}
		}

		headers = append(headers, header)
	}

	return headers, nil
}

// MessageFlags are the flags of one message, and its Gmail labels on Gmail.
type MessageFlags struct {
	UID   uint32
	Flags domain.MessageFlags
	// GmailLabels is nil on servers without Gmail's extensions.
	GmailLabels []string
}

// FetchFlags fetches the flags of every message in the open mailbox, or, when
// changedSince is not 0 and the server supports CONDSTORE, of the messages whose flags
// changed after that modification sequence.
func (c *Client) FetchFlags(ctx context.Context, changedSince uint64) ([]MessageFlags, error) {
	options := &goimap.FetchOptions{UID: true, Flags: true}
	if changedSince != 0 && c.SupportsCondStore() {
		options.ChangedSince = changedSince
	}

	gmail := c.SupportsGmail()
	if gmail {
		options.GmailLabels = true
	}

	bufs, err := c.fetch(ctx, goimap.UIDSet{{Start: 1, Stop: 0}}, options)
	if err != nil {
		return nil, fmt.Errorf("fetch flags: %w", err)
	}

	flags := make([]MessageFlags, 0, len(bufs))
	for _, buf := range bufs {
		if buf.UID == 0 {
			continue
		}

		f := MessageFlags{UID: uint32(buf.UID), Flags: flagsFromIMAP(buf.Flags)}
		if gmail {
			f.GmailLabels = buf.GmailLabels
			if f.GmailLabels == nil {
				f.GmailLabels = []string{}
			}
		}

		flags = append(flags, f)
	}

	return flags, nil
}

// FetchStructures fetches the MIME structure of the messages with uids in the open
// mailbox, by UID.
func (c *Client) FetchStructures(ctx context.Context, uids []uint32) (map[uint32]mime.Part, error) {
	if len(uids) == 0 {
		return map[uint32]mime.Part{}, nil
	}

	bufs, err := c.fetch(ctx, uidSet(uids), &goimap.FetchOptions{
		UID:           true,
		BodyStructure: &goimap.FetchItemBodyStructure{Extended: true},
	})
	if err != nil {
		return nil, fmt.Errorf("fetch structures: %w", err)
	}

	structures := make(map[uint32]mime.Part, len(bufs))
	for _, buf := range bufs {
		if buf.UID != 0 && buf.BodyStructure != nil {
			structures[uint32(buf.UID)] = partFromIMAP(buf.BodyStructure)
		}
	}

	return structures, nil
}

// FetchPartsParams names the parts to fetch: the same parts of each message.
type FetchPartsParams struct {
	UIDs  []uint32
	Paths [][]int
	// MaxBytes cuts each part short after that many bytes.
	MaxBytes int64
}

// FetchParts fetches parts of messages in the open mailbox without marking them read,
// still in their transfer encoding. The result maps each UID to the data of each path,
// in the order of params.Paths; a part the server did not send is nil.
func (c *Client) FetchParts(ctx context.Context, params FetchPartsParams) (map[uint32][][]byte, error) {
	if len(params.UIDs) == 0 || len(params.Paths) == 0 {
		return map[uint32][][]byte{}, nil
	}

	options := &goimap.FetchOptions{UID: true}
	for _, path := range params.Paths {
		options.BodySection = append(options.BodySection, &goimap.FetchItemBodySection{
			Part:    path,
			Peek:    true,
			Partial: &goimap.SectionPartial{Offset: 0, Size: params.MaxBytes},
		})
	}

	bufs, err := c.fetch(ctx, uidSet(params.UIDs), options)
	if err != nil {
		return nil, fmt.Errorf("fetch parts: %w", err)
	}

	parts := make(map[uint32][][]byte, len(bufs))
	for _, buf := range bufs {
		if buf.UID == 0 {
			continue
		}

		data := make([][]byte, len(params.Paths))
		for _, section := range buf.BodySection {
			if section.Section == nil || section.Section.Specifier != goimap.PartSpecifierNone {
				continue
			}

			for i, path := range params.Paths {
				if slices.Equal(path, section.Section.Part) {
					data[i] = section.Bytes
				}
			}
		}

		parts[uint32(buf.UID)] = data
	}

	return parts, nil
}

// WritePartParams names one part of a message in the open mailbox and where its data
// goes.
type WritePartParams struct {
	UID    uint32
	Path   []int
	Writer io.Writer
}

// WritePart copies a part of a message in the open mailbox to params.Writer without
// marking the message read, still in its transfer encoding. It returns
// ErrPartNotFound when the server sends no such part.
func (c *Client) WritePart(ctx context.Context, params WritePartParams) error {
	err := c.run(ctx, func() error {
		cmd := c.client.Fetch(uidSet([]uint32{params.UID}), &goimap.FetchOptions{
			UID:         true,
			BodySection: []*goimap.FetchItemBodySection{{Part: params.Path, Peek: true}},
		})

		found := false
		for msg := cmd.Next(); msg != nil; msg = cmd.Next() {
			for item := msg.Next(); item != nil; item = msg.Next() {
				section, ok := item.(imapclient.FetchItemDataBodySection)
				if !ok || found || section.Literal == nil {
					continue
				}

				found = true
				if _, err := io.Copy(params.Writer, section.Literal); err != nil {
					_ = cmd.Close()

					return fmt.Errorf("copy part: %w", err)
				}
			}
		}

		if err := cmd.Close(); err != nil {
			return err
		}

		if !found {
			return ErrPartNotFound
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("fetch part %v of uid %d: %w", params.Path, params.UID, err)
	}

	return nil
}

func (c *Client) fetch(ctx context.Context, uids goimap.UIDSet, options *goimap.FetchOptions) ([]*imapclient.FetchMessageBuffer, error) {
	var bufs []*imapclient.FetchMessageBuffer
	err := c.run(ctx, func() error {
		var err error
		bufs, err = c.client.Fetch(uids, options).Collect()

		return err
	})

	return bufs, err
}

// idleDoneTimeout limits how long the server may take to end IDLE.
const idleDoneTimeout = 30 * time.Second

// Idle waits in the open mailbox until the server reports new, removed or changed mail,
// Wake is called, or timeout passes, and returns nil. It returns at once when either
// happened since the last Idle. When ctx ends, the connection is closed; when the server
// closes it, Idle returns ErrServerClosed.
func (c *Client) Idle(ctx context.Context, timeout time.Duration) error {
	select {
	case <-c.changed:
		return nil
	default:
	}

	var idle *imapclient.IdleCommand
	err := c.run(ctx, func() error {
		var err error
		idle, err = c.client.Idle()

		return err
	})
	if err != nil {
		return fmt.Errorf("start idle: %w", err)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-ctx.Done():
	case <-c.changed:
	case <-timer.C:
	case <-c.client.Closed():
		if ctx.Err() == nil {
			return ErrServerClosed
		}
	}

	if err := idle.Close(); err != nil {
		return fmt.Errorf("stop idle: %w", err)
	}

	waitCtx, cancel := context.WithTimeout(ctx, idleDoneTimeout)
	defer cancel()

	if err := c.run(waitCtx, idle.Wait); err != nil {
		return fmt.Errorf("stop idle: %w", err)
	}

	return nil
}

func uidSet(uids []uint32) goimap.UIDSet {
	var set goimap.UIDSet
	for _, uid := range uids {
		set.AddNum(goimap.UID(uid))
	}

	return set
}

func flagsFromIMAP(flags []goimap.Flag) domain.MessageFlags {
	var f domain.MessageFlags
	for _, flag := range flags {
		switch {
		case strings.EqualFold(string(flag), string(goimap.FlagSeen)):
			f.Seen = true
		case strings.EqualFold(string(flag), string(goimap.FlagFlagged)):
			f.Flagged = true
		case strings.EqualFold(string(flag), string(goimap.FlagAnswered)):
			f.Answered = true
		}
	}

	return f
}

func envelopeFromIMAP(e *goimap.Envelope) mime.Envelope {
	return mime.Envelope{
		Date:      e.Date,
		Subject:   e.Subject,
		From:      addressesFromIMAP(e.From),
		To:        addressesFromIMAP(e.To),
		Cc:        addressesFromIMAP(e.Cc),
		Bcc:       addressesFromIMAP(e.Bcc),
		InReplyTo: e.InReplyTo,
		MessageID: e.MessageID,
	}
}

func addressesFromIMAP(list []goimap.Address) []mime.Address {
	var addresses []mime.Address
	for _, a := range list {
		if email := a.Addr(); email != "" {
			addresses = append(addresses, mime.Address{Name: a.Name, Email: email})
		}
	}

	return addresses
}

// partFromIMAP turns a BODYSTRUCTURE into a mime.Part, numbering the parts as IMAP
// does: a message that is not multipart has one part, 1.
func partFromIMAP(bs goimap.BodyStructure) mime.Part {
	if single, ok := bs.(*goimap.BodyStructureSinglePart); ok {
		return singlePartFromIMAP(single, []int{1})
	}

	return multiPartFromIMAP(bs, nil)
}

func multiPartFromIMAP(bs goimap.BodyStructure, path []int) mime.Part {
	switch bs := bs.(type) {
	case *goimap.BodyStructureSinglePart:
		return singlePartFromIMAP(bs, path)
	case *goimap.BodyStructureMultiPart:
		part := mime.Part{Path: path, MediaType: bs.MediaType()}
		if bs.Extended != nil {
			part.Params = lowerKeys(bs.Extended.Params)
		}

		for i, child := range bs.Children {
			childPath := append(slices.Clone(path), i+1)
			part.Parts = append(part.Parts, multiPartFromIMAP(child, childPath))
		}

		return part
	default:
		return mime.Part{Path: path}
	}
}

func singlePartFromIMAP(bs *goimap.BodyStructureSinglePart, path []int) mime.Part {
	part := mime.Part{
		Path:      path,
		MediaType: bs.MediaType(),
		Params:    lowerKeys(bs.Params),
		Encoding:  strings.ToLower(bs.Encoding),
		Filename:  bs.Filename(),
		ContentID: strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(bs.ID), "<"), ">"),
		Size:      int64(bs.Size),
	}
	if d := bs.Disposition(); d != nil {
		part.Disposition = strings.ToLower(d.Value)
	}

	return part
}

func lowerKeys(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}

	out := make(map[string]string, len(m))
	for k, v := range m {
		out[strings.ToLower(k)] = v
	}

	return out
}

// SelectMailbox opens the mailbox at path for writing, unless it is open for writing
// already. Later stores and moves change this mailbox.
func (c *Client) SelectMailbox(ctx context.Context, path string) error {
	if c.selected == path && c.writable {
		return nil
	}

	err := c.run(ctx, func() error {
		_, err := c.client.Select(path, nil).Wait()

		return err
	})
	if err != nil {
		c.selected = ""

		return fmt.Errorf("select mailbox %q: %w", path, err)
	}

	c.selected, c.writable = path, true

	return nil
}

// StoreFlagParams sets or clears one flag of messages in the selected mailbox.
type StoreFlagParams struct {
	UIDs  []uint32
	Flag  goimap.Flag
	Value bool
}

// StoreFlag sets or clears a flag of messages in the mailbox SelectMailbox opened.
func (c *Client) StoreFlag(ctx context.Context, params StoreFlagParams) error {
	op := goimap.StoreFlagsDel
	if params.Value {
		op = goimap.StoreFlagsAdd
	}

	err := c.run(ctx, func() error {
		return c.client.Store(uidSet(params.UIDs), &goimap.StoreFlags{
			Op:     op,
			Silent: true,
			Flags:  []goimap.Flag{params.Flag},
		}, nil).Close()
	})
	if err != nil {
		return fmt.Errorf("store flag %s: %w", params.Flag, err)
	}

	return nil
}

// StoreGmailLabelParams adds or removes one Gmail label of messages in the selected
// mailbox. A system label keeps its backslash, such as \Inbox; another is its name as
// the mailbox list shows it.
type StoreGmailLabelParams struct {
	UIDs  []uint32
	Label string
	Value bool
}

// StoreGmailLabel adds or removes a Gmail label of messages in the mailbox
// SelectMailbox opened.
func (c *Client) StoreGmailLabel(ctx context.Context, params StoreGmailLabelParams) error {
	op := goimap.StoreFlagsDel
	if params.Value {
		op = goimap.StoreFlagsAdd
	}

	err := c.run(ctx, func() error {
		return c.client.StoreGmailLabels(uidSet(params.UIDs), &goimap.StoreGmailLabels{
			Op:     op,
			Silent: true,
			Labels: []string{encodeGmailLabel(params.Label)},
		}).Close()
	})
	if err != nil {
		return fmt.Errorf("store gmail label %s: %w", params.Label, err)
	}

	return nil
}

// MoveResult is where a move put the messages, when the server says.
type MoveResult struct {
	// UIDValidity is the destination's, 0 when the server named no new UIDs.
	UIDValidity uint32
	// UIDs maps each moved UID to its UID in the destination.
	UIDs map[uint32]uint32
}

// MoveMessages moves messages of the mailbox SelectMailbox opened to the mailbox at
// dest.
func (c *Client) MoveMessages(ctx context.Context, uids []uint32, dest string) (MoveResult, error) {
	var data *imapclient.MoveData
	err := c.run(ctx, func() error {
		var err error
		data, err = c.client.Move(uidSet(uids), dest).Wait()

		return err
	})
	if err != nil {
		return MoveResult{}, fmt.Errorf("move messages to %q: %w", dest, err)
	}

	result := MoveResult{UIDs: map[uint32]uint32{}}
	src, srcOK := data.SourceUIDs.(goimap.UIDSet)
	dst, dstOK := data.DestUIDs.(goimap.UIDSet)
	if data.UIDValidity == 0 || !srcOK || !dstOK {
		return result, nil
	}

	from, fromOK := src.Nums()
	to, toOK := dst.Nums()
	if !fromOK || !toOK || len(from) != len(to) {
		return result, nil
	}

	result.UIDValidity = data.UIDValidity
	for i := range from {
		result.UIDs[uint32(from[i])] = uint32(to[i])
	}

	return result, nil
}

// CreateMailbox creates the mailbox at path. A server that has it already refuses,
// which IsRefused reports.
func (c *Client) CreateMailbox(ctx context.Context, path string) error {
	if err := c.run(ctx, c.client.Create(path, nil).Wait); err != nil {
		return fmt.Errorf("create mailbox %q: %w", path, err)
	}

	return nil
}

// AppendParams is a message to add to a mailbox.
type AppendParams struct {
	Path  string
	Raw   []byte
	Flags []goimap.Flag
	Date  time.Time
}

// AppendResult is where an append put the message, when the server says.
type AppendResult struct {
	// UID is the message's UID in the mailbox, 0 when the server named none.
	UID uint32
	// UIDValidity is the mailbox's, 0 when the server named no UID.
	UIDValidity uint32
}

// AppendMessage adds a message to the mailbox at params.Path, as a client files the mail
// it sent.
func (c *Client) AppendMessage(ctx context.Context, params AppendParams) (AppendResult, error) {
	var data *goimap.AppendData
	err := c.run(ctx, func() error {
		cmd := c.client.Append(params.Path, int64(len(params.Raw)), &goimap.AppendOptions{
			Flags: params.Flags,
			Time:  params.Date,
		})
		if _, err := cmd.Write(params.Raw); err != nil {
			_ = cmd.Close()

			return err
		}

		if err := cmd.Close(); err != nil {
			return err
		}

		var err error
		data, err = cmd.Wait()

		return err
	})
	if err != nil {
		return AppendResult{}, fmt.Errorf("append to %q: %w", params.Path, err)
	}

	if data == nil || data.UIDValidity == 0 {
		return AppendResult{}, nil
	}

	return AppendResult{UID: uint32(data.UID), UIDValidity: data.UIDValidity}, nil
}

// SearchMessageID returns the UIDs of the messages in the open mailbox whose Message-ID
// is messageID, given without angle brackets, in ascending order.
func (c *Client) SearchMessageID(ctx context.Context, messageID string) ([]uint32, error) {
	criteria := goimap.SearchCriteria{Header: []goimap.SearchCriteriaHeaderField{{Key: "Message-ID", Value: "<" + messageID + ">"}}}

	var data *goimap.SearchData
	err := c.run(ctx, func() error {
		var err error
		data, err = c.client.UIDSearch(&criteria, nil).Wait()

		return err
	})
	if err != nil {
		return nil, fmt.Errorf("search message id: %w", err)
	}

	all := data.AllUIDs()
	uids := make([]uint32, len(all))
	for i, uid := range all {
		uids[i] = uint32(uid)
	}

	slices.Sort(uids)

	return uids, nil
}

// ExpungeMessages deletes messages of the mailbox SelectMailbox opened for good. It
// returns ErrNoUIDPlus and changes nothing on a server without UIDPLUS, whose expunge
// would also take other messages marked deleted there.
func (c *Client) ExpungeMessages(ctx context.Context, uids []uint32) error {
	err := c.run(ctx, func() error {
		if !c.client.Caps().Has(goimap.CapUIDPlus) {
			return ErrNoUIDPlus
		}

		err := c.client.Store(uidSet(uids), &goimap.StoreFlags{
			Op:     goimap.StoreFlagsAdd,
			Silent: true,
			Flags:  []goimap.Flag{goimap.FlagDeleted},
		}, nil).Close()
		if err != nil {
			return err
		}

		return c.client.UIDExpunge(uidSet(uids)).Close()
	})
	if err != nil {
		return fmt.Errorf("expunge messages: %w", err)
	}

	return nil
}
