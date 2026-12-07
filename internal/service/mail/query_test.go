package mail_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
)

func TestParseQuery(t *testing.T) {
	saigon := time.FixedZone("ICT", 7*60*60)
	day := func(year int, month time.Month, d int) *time.Time {
		t := time.Date(year, month, d, 0, 0, 0, 0, saigon)
		return &t
	}
	role := func(r domain.MailboxRole) *domain.MailboxRole { return &r }
	column := func(c domain.SearchColumn, word string) domain.ColumnWord {
		return domain.ColumnWord{Column: c, Word: word}
	}

	tests := []struct {
		name  string
		query string
		want  domain.SearchFilter
	}{
		{name: "empty", query: "", want: domain.SearchFilter{}},
		{name: "white space only", query: " \t\n ", want: domain.SearchFilter{}},
		{name: "one word", query: "license", want: domain.SearchFilter{Words: []string{"license"}}},
		{name: "words keep their case", query: "License  MacBook", want: domain.SearchFilter{Words: []string{"License", "MacBook"}}},
		{name: "a phrase", query: `"stint pro"`, want: domain.SearchFilter{Phrases: []string{"stint pro"}}},
		{name: "a phrase among words", query: `buy "stint pro" now`, want: domain.SearchFilter{Words: []string{"buy", "now"}, Phrases: []string{"stint pro"}}},
		{name: "a phrase with padding", query: `"  stint pro "`, want: domain.SearchFilter{Phrases: []string{"stint pro"}}},
		{name: "an unclosed quote is a phrase still typed", query: `invoice "stint pr`, want: domain.SearchFilter{Words: []string{"invoice", "stint pr"}}},
		{name: "a quote right after a word", query: `abc"def ghi"`, want: domain.SearchFilter{Words: []string{`abc"def`, `ghi"`}}},
		{name: "empty quotes", query: `"" x`, want: domain.SearchFilter{Words: []string{"x"}}},
		{name: "a lone quote", query: `"`, want: domain.SearchFilter{}},
		{name: "negation", query: "invoice -newsletter", want: domain.SearchFilter{Words: []string{"invoice"}, NotWords: []string{"newsletter"}}},
		{name: "negation alone", query: "-newsletter", want: domain.SearchFilter{NotWords: []string{"newsletter"}}},
		{name: "a negated phrase", query: `-"weekly digest"`, want: domain.SearchFilter{NotWords: []string{"weekly digest"}}},
		{name: "a lone minus", query: "invoice - x", want: domain.SearchFilter{Words: []string{"invoice", "x"}}},
		{name: "a trailing minus", query: "invoice -", want: domain.SearchFilter{Words: []string{"invoice"}}},
		{name: "a hyphen inside a word", query: "e-mail", want: domain.SearchFilter{Words: []string{"e-mail"}}},
		{name: "a double minus", query: "--force", want: domain.SearchFilter{NotWords: []string{"-force"}}},
		{name: "punctuation only is dropped", query: `... ?! — invoice`, want: domain.SearchFilter{Words: []string{"invoice"}}},
		{name: "quotes and operators stay words", query: `AND OR NOT ( ) he"llo`, want: domain.SearchFilter{Words: []string{"AND", "OR", "NOT", `he"llo`}}},
		{name: "in junk", query: "in:junk", want: domain.SearchFilter{Role: role(domain.MailboxRoleJunk)}},
		{name: "in spam", query: "in:Spam", want: domain.SearchFilter{Role: role(domain.MailboxRoleJunk)}},
		{name: "from a name", query: "from:lena", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena")}}},
		{name: "from part of an address", query: "from:lena@nordic", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena@nordic")}}},
		{name: "from an address still typed", query: "from:lena@nordicstudio.c", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena@nordicstudio.c")}}},
		{name: "from a whole address", query: "from:Lena@NordicStudio.co", want: domain.SearchFilter{From: []string{"lena@nordicstudio.co"}}},
		{name: "to a whole address", query: "to:support@stint.dev", want: domain.SearchFilter{To: []string{"support@stint.dev"}}},
		{name: "from a domain", query: "from:@stint.dev", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "@stint.dev")}}},
		{name: "two at signs", query: "from:a@b@c.dev", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "a@b@c.dev")}}},
		{name: "a domain that starts with a dot", query: "from:a@.dev", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "a@.dev")}}},
		{name: "a quoted name", query: `from:"Lena Hoffmann"`, want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "Lena Hoffmann")}}},
		{name: "a quoted address matches as text", query: `to:"support@stint.dev"`, want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnTo, "support@stint.dev")}}},
		{name: "a negated sender", query: "invoice -from:lena", want: domain.SearchFilter{Words: []string{"invoice"}, NotColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena")}}},
		{name: "a negated whole address", query: "-from:lena@nordicstudio.co", want: domain.SearchFilter{NotColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena@nordicstudio.co")}}},
		{name: "subject", query: `subject:invoice subject:"for december"`, want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnSubject, "invoice"), column(domain.SearchColumnSubject, "for december")}}},
		{name: "filename", query: "filename:pdf", want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnAttachments, "pdf")}}},
		{name: "operators ignore case", query: "FROM:lena Subject:x IS:Unread In:SENT", want: domain.SearchFilter{
			ColumnWords: []domain.ColumnWord{column(domain.SearchColumnFrom, "lena"), column(domain.SearchColumnSubject, "x")},
			Seen:        new(false),
			Role:        role(domain.MailboxRoleSent),
		}},
		{name: "an operator still typed", query: "invoice from:", want: domain.SearchFilter{Words: []string{"invoice"}}},
		{name: "an operator with punctuation only", query: "subject:-- is: has: in: after: before:", want: domain.SearchFilter{}},
		{name: "an empty quoted value", query: `subject:""`, want: domain.SearchFilter{}},
		{name: "an unclosed quoted value", query: `subject:"weekly re`, want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{column(domain.SearchColumnSubject, "weekly re")}}},
		{name: "unread", query: "is:unread", want: domain.SearchFilter{Seen: new(false)}},
		{name: "read", query: "is:read", want: domain.SearchFilter{Seen: new(true)}},
		{name: "not unread", query: "-is:unread", want: domain.SearchFilter{Seen: new(true)}},
		{name: "not read", query: "-is:read", want: domain.SearchFilter{Seen: new(false)}},
		{name: "the last read state wins", query: "is:read is:unread", want: domain.SearchFilter{Seen: new(false)}},
		{name: "flagged", query: "is:flagged", want: domain.SearchFilter{Flagged: true}},
		{name: "starred", query: "is:starred", want: domain.SearchFilter{Flagged: true}},
		{name: "not flagged is a word", query: "-is:flagged", want: domain.SearchFilter{NotWords: []string{"is:flagged"}}},
		{name: "an unknown is value is a word", query: "is:important", want: domain.SearchFilter{Words: []string{"is:important"}}},
		{name: "has attachment", query: "has:attachment", want: domain.SearchFilter{HasAttachment: true}},
		{name: "has attachments", query: "has:Attachments", want: domain.SearchFilter{HasAttachment: true}},
		{name: "an unknown has value is a word", query: "has:drive", want: domain.SearchFilter{Words: []string{"has:drive"}}},
		{name: "in inbox", query: "in:inbox", want: domain.SearchFilter{Role: role(domain.MailboxRoleInbox)}},
		{name: "in sent", query: "in:sent", want: domain.SearchFilter{Role: role(domain.MailboxRoleSent)}},
		{name: "in drafts", query: "in:drafts", want: domain.SearchFilter{Role: role(domain.MailboxRoleDrafts)}},
		{name: "in draft", query: "in:draft", want: domain.SearchFilter{Role: role(domain.MailboxRoleDrafts)}},
		{name: "in archive", query: "in:archive", want: domain.SearchFilter{Role: role(domain.MailboxRoleArchive)}},
		{name: "in trash", query: "in:trash", want: domain.SearchFilter{Role: role(domain.MailboxRoleTrash)}},
		{name: "in anywhere", query: "in:anywhere", want: domain.SearchFilter{Anywhere: true}},
		{name: "the last in wins", query: "in:anywhere in:sent", want: domain.SearchFilter{Role: role(domain.MailboxRoleSent)}},
		{name: "anywhere after a role", query: "in:sent in:anywhere", want: domain.SearchFilter{Anywhere: true}},
		{name: "an unknown mailbox is a word", query: "in:promotions", want: domain.SearchFilter{Words: []string{"in:promotions"}}},
		{name: "a negated mailbox is a word", query: "-in:trash", want: domain.SearchFilter{NotWords: []string{"in:trash"}}},
		{name: "after a day", query: "after:2026-11-01", want: domain.SearchFilter{After: day(2026, 11, 1)}},
		{name: "before a day with slashes", query: "before:2026/11/01", want: domain.SearchFilter{Before: day(2026, 11, 1)}},
		{name: "days without leading zeros", query: "after:2026-1-5 before:2026/2/3", want: domain.SearchFilter{After: day(2026, 1, 5), Before: day(2026, 2, 3)}},
		{name: "the latest after and earliest before win", query: "after:2026-01-01 after:2026-03-01 after:2026-02-01 before:2026-12-01 before:2026-10-01", want: domain.SearchFilter{
			After:  day(2026, 3, 1),
			Before: day(2026, 10, 1),
		}},
		{name: "a bad date is a word", query: "after:2026-13-45", want: domain.SearchFilter{Words: []string{"after:2026-13-45"}}},
		{name: "a date in another order is a word", query: "before:01/11/2026", want: domain.SearchFilter{Words: []string{"before:01/11/2026"}}},
		{name: "a negated date is a word", query: "-after:2026-11-01", want: domain.SearchFilter{NotWords: []string{"after:2026-11-01"}}},
		{name: "an unknown operator is a word", query: "label:invoice", want: domain.SearchFilter{Words: []string{"label:invoice"}}},
		{name: "an unknown quoted operator is a word", query: `label:"big deals"`, want: domain.SearchFilter{Words: []string{`label:"big deals"`}}},
		{name: "a time is a word", query: "10:30", want: domain.SearchFilter{Words: []string{"10:30"}}},
		{name: "a url is a word", query: "https://stint.dev/pricing", want: domain.SearchFilter{Words: []string{"https://stint.dev/pricing"}}},
		{name: "a leading colon is a word", query: ":smile:", want: domain.SearchFilter{Words: []string{":smile:"}}},
		{name: "a non-ascii operator is a word", query: "từ:lena", want: domain.SearchFilter{Words: []string{"từ:lena"}}},
		{name: "vietnamese words", query: "Hóa đơn tháng 12", want: domain.SearchFilter{Words: []string{"Hóa", "đơn", "tháng", "12"}}},
		{name: "vietnamese phrase", query: `"hóa đơn" -quảng`, want: domain.SearchFilter{Phrases: []string{"hóa đơn"}, NotWords: []string{"quảng"}}},
		{name: "vietnamese sender", query: `from:"Nguyễn Văn An" subject:báo`, want: domain.SearchFilter{ColumnWords: []domain.ColumnWord{
			column(domain.SearchColumnFrom, "Nguyễn Văn An"),
			column(domain.SearchColumnSubject, "báo"),
		}}},
		{name: "vietnamese with operators", query: "thanh toán is:unread in:inbox", want: domain.SearchFilter{
			Words: []string{"thanh", "toán"},
			Seen:  new(false),
			Role:  role(domain.MailboxRoleInbox),
		}},
		{name: "non-breaking and ideographic spaces split", query: "a b　c", want: domain.SearchFilter{Words: []string{"a", "b", "c"}}},
		{name: "everything at once", query: `license "stint pro" -newsletter from:lena@nordicstudio.co to:me subject:key filename:pdf is:unread is:flagged has:attachment in:sent after:2026/11/01 before:2026-12-01`, want: domain.SearchFilter{
			Words:         []string{"license"},
			Phrases:       []string{"stint pro"},
			NotWords:      []string{"newsletter"},
			ColumnWords:   []domain.ColumnWord{column(domain.SearchColumnTo, "me"), column(domain.SearchColumnSubject, "key"), column(domain.SearchColumnAttachments, "pdf")},
			From:          []string{"lena@nordicstudio.co"},
			HasAttachment: true,
			Seen:          new(false),
			Flagged:       true,
			Role:          role(domain.MailboxRoleSent),
			After:         day(2026, 11, 1),
			Before:        day(2026, 12, 1),
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, mail.ParseQuery(tt.query, saigon))
		})
	}
}

func TestParseQueryDaysFollowTheTimeZone(t *testing.T) {
	saigon := time.FixedZone("ICT", 7*60*60)

	filter := mail.ParseQuery("after:2026-11-01", saigon)
	assert.Equal(t, time.Date(2026, 10, 31, 17, 0, 0, 0, time.UTC), filter.After.UTC())

	filter = mail.ParseQuery("before:2026-11-01", time.UTC)
	assert.Equal(t, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), filter.Before.UTC())
}

func TestParseQueryNeverPanics(t *testing.T) {
	for _, query := range []string{
		`"`, `""`, `"""`, `-`, `--`, `-"`, `:`, `::`, `a:`, `a:"`, `a:""`, `from:"`, `-from:"x`,
		"\x00", "\xff\xfe", "from:\xff@\xfe.dev", "is:\u0000", strings256(),
	} {
		assert.NotPanics(t, func() { mail.ParseQuery(query, time.UTC) }, query)
	}
}

func strings256() string {
	b := make([]byte, 256)
	for i := range b {
		b[i] = byte(i)
	}

	return string(b)
}
