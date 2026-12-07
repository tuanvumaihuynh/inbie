package imap_test

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/imap"
	"github.com/tuanvumaihuynh/inbie/internal/imap/imaptest"
)

const gmailCaps = "IMAP4rev1 IDLE CONDSTORE X-GM-EXT-1"

const gmailHeaderFields = "References: <a0@stint.dev>\r\nDelivered-To: ana@gmail.com\r\n\r\n"

// gmailScript answers like Gmail: CONDSTORE, and the X-GM-* fetch items. It records
// each command it gets.
type gmailScript struct {
	mu       sync.Mutex
	commands []string
}

func (s *gmailScript) received() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.commands
}

func (s *gmailScript) serve(conn net.Conn) {
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)
	send := func(lines ...string) {
		for _, line := range lines {
			_, _ = w.WriteString(line + "\r\n")
		}

		_ = w.Flush()
	}

	send("* OK [CAPABILITY " + gmailCaps + "] Gimap ready")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}

		// A literal is written into the recorded command as a quoted string.
		line = strings.TrimRight(line, "\r\n")
		full := ""
		for strings.HasSuffix(line, "}") {
			open := strings.LastIndexByte(line, '{')
			var n int
			if _, err := fmt.Sscanf(line[open:], "{%d}", &n); err != nil {
				return
			}

			send("+ go ahead")
			literal := make([]byte, n)
			if _, err := io.ReadFull(r, literal); err != nil {
				return
			}

			rest, err := r.ReadString('\n')
			if err != nil {
				return
			}

			full += line[:open] + `"` + string(literal) + `"`
			line = strings.TrimRight(rest, "\r\n")
		}

		line = full + line

		tag, command, _ := strings.Cut(line, " ")

		s.mu.Lock()
		s.commands = append(s.commands, command)
		s.mu.Unlock()

		name := strings.ToUpper(strings.Fields(command)[0])
		switch {
		case name == "LOGIN":
			send(tag + " OK [CAPABILITY " + gmailCaps + "] ana@gmail.com authenticated")
		case name == "CAPABILITY":
			send("* CAPABILITY "+gmailCaps, tag+" OK done")
		case name == "EXAMINE":
			send(
				"* FLAGS (\\Answered \\Flagged \\Draft \\Deleted \\Seen)",
				"* OK [UIDVALIDITY 11] UIDs valid.",
				"* 2 EXISTS",
				"* OK [UIDNEXT 21] Predicted next UID.",
				"* OK [HIGHESTMODSEQ 900]",
				tag+" OK [READ-ONLY] [Gmail]/All Mail selected.",
			)
		case strings.Contains(command, "CHANGEDSINCE"):
			send(
				`* 1 FETCH (X-GM-LABELS (\Inbox "Muy Importante" \Sent) UID 10 MODSEQ (901) FLAGS (\Seen))`,
				`* 2 FETCH (UID 12 X-GM-LABELS () MODSEQ (902) FLAGS (\Flagged))`,
				tag+" OK Success",
			)
		case strings.Contains(command, "BODYSTRUCTURE"):
			send(
				fmt.Sprintf(`* 1 FETCH (X-GM-THRID 1784343323171201239 X-GM-MSGID 1784343323171201240 X-GM-LABELS (\Draft) UID 10 RFC822.SIZE 1200 INTERNALDATE "03-Dec-2026 09:42:00 +0000" FLAGS () ENVELOPE ("Wed, 03 Dec 2026 09:41:00 +0000" "Hi" (("Lena" NIL "lena" "nordicstudio.co")) NIL NIL ((NIL NIL "ana" "gmail.com")) NIL NIL NIL "<b2@nordicstudio.co>") BODYSTRUCTURE ("text" "plain" ("charset" "UTF-8") NIL NIL "7bit" 12 1 NIL NIL NIL NIL) BODY[HEADER.FIELDS (References Delivered-To X-Original-To)] {%d}`, len(gmailHeaderFields)),
			)
			_, _ = w.WriteString(gmailHeaderFields)
			send(")", tag+" OK Success")
		case strings.Contains(command, "X-GM-RAW"):
			send("* SEARCH 12 10", tag+" OK SEARCH completed")
		case name == "LOGOUT":
			send("* BYE LOGOUT Requested", tag+" OK 73 good day")
			return
		default:
			send(tag + " BAD unexpected command")
		}
	}
}

func TestGmailItemsAndCondStore(t *testing.T) {
	script := &gmailScript{}
	server, tlsConfig := imaptest.Listen(t, script.serve)
	client := dialAndLogin(t, server, tlsConfig)

	assert.True(t, client.SupportsGmail())
	assert.True(t, client.SupportsCondStore())

	state, err := client.ExamineMailbox(t.Context(), "[Gmail]/All Mail")
	require.NoError(t, err)
	assert.Equal(t, imap.MailboxState{UIDValidity: 11, UIDNext: 21, HighestModSeq: 900, NumMessages: 2}, state)

	flags, err := client.FetchFlags(t.Context(), 5)
	require.NoError(t, err)
	assert.Equal(t, []imap.MessageFlags{
		{UID: 10, Flags: domain.MessageFlags{Seen: true}, GmailLabels: []string{`\Inbox`, "Muy Importante", `\Sent`}},
		{UID: 12, Flags: domain.MessageFlags{Flagged: true}, GmailLabels: []string{}},
	}, flags)

	headers, err := client.FetchHeaders(t.Context(), []uint32{10})
	require.NoError(t, err)
	require.Len(t, headers, 1)
	assert.Equal(t, &imap.GmailItems{
		MessageID: 1784343323171201240,
		ThreadID:  1784343323171201239,
		Labels:    []string{`\Draft`},
	}, headers[0].Gmail)
	assert.Equal(t, "Hi", headers[0].Envelope.Subject)
	assert.Equal(t, gmailHeaderFields, string(headers[0].HeaderFields))
	assert.True(t, time.Date(2026, 12, 3, 9, 42, 0, 0, time.UTC).Equal(headers[0].InternalDate))

	require.NoError(t, client.Logout(t.Context()))

	commands := script.received()
	require.Len(t, commands, 5)
	assert.Equal(t, `EXAMINE "[Gmail]/All Mail" (CONDSTORE)`, commands[1])
	assert.Contains(t, commands[2], "(CHANGEDSINCE 5)")
	assert.Contains(t, commands[2], "X-GM-LABELS")
	for _, item := range []string{"X-GM-MSGID", "X-GM-THRID", "X-GM-LABELS", "BODY.PEEK[HEADER.FIELDS"} {
		assert.Contains(t, commands[3], item)
	}
}

func TestGmailLabelRoles(t *testing.T) {
	tests := []struct {
		labels []string
		want   []domain.MailboxRole
	}{
		{labels: nil, want: []domain.MailboxRole{}},
		{labels: []string{`\Important`, `\Starred`, "Receipts"}, want: []domain.MailboxRole{}},
		{
			labels: []string{`\Sent`, `\Inbox`, `\Draft`, `\Inbox`},
			want:   []domain.MailboxRole{domain.MailboxRoleSent, domain.MailboxRoleInbox, domain.MailboxRoleDrafts},
		},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.want, imap.GmailLabelRoles(tt.labels), tt.labels)
	}
}

func TestGmailSearchSendsTheRawQuery(t *testing.T) {
	script := &gmailScript{}
	server, tlsConfig := imaptest.Listen(t, script.serve)
	client := dialAndLogin(t, server, tlsConfig)

	_, err := client.ExamineMailbox(t.Context(), "[Gmail]/All Mail")
	require.NoError(t, err)

	uids, err := client.SearchMessages(t.Context(), imap.SearchQuery{
		Raw:    "from:lena invoice",
		Filter: domain.SearchFilter{Words: []string{"ignored"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []uint32{10, 12}, uids)

	_, err = client.SearchMessages(t.Context(), imap.SearchQuery{Raw: "hóa đơn"})
	require.NoError(t, err)

	commands := script.received()
	require.Len(t, commands, 4)
	assert.Equal(t, `UID SEARCH X-GM-RAW "from:lena invoice"`, commands[2])
	assert.Equal(t, `UID SEARCH CHARSET UTF-8 X-GM-RAW "hóa đơn"`, commands[3], "a query beyond ASCII names its charset")
}

func TestGmailUserLabels(t *testing.T) {
	labels := imap.GmailUserLabels([]string{`\Inbox`, `\Important`, "Receipts", "Caf&AOk-", "Q&-A", "Receipts", "&Jjo-"})
	assert.Equal(t, []string{"Receipts", "Café", "Q&A", "☺"}, labels)
	assert.Equal(t, []string{}, imap.GmailUserLabels(nil), "a Gmail message without labels has none, not unknown ones")
	assert.Equal(t, []string{"Bad&"}, imap.GmailUserLabels([]string{"Bad&"}), "a name that is not UTF-7 stays")

	for _, name := range []string{"Receipts", "Café", "Q&A", "☺ Family/Trips", "日本語"} {
		encoded := imap.EncodeGmailLabel(name)
		assert.Equal(t, []string{name}, imap.GmailUserLabels([]string{encoded}), encoded)
	}

	assert.Equal(t, "Caf&AOk-", imap.EncodeGmailLabel("Café"))
	assert.Equal(t, `\Inbox`, imap.EncodeGmailLabel(`\Inbox`))
}
