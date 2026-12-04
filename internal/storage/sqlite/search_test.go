package sqlite_test

import (
	"cmp"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
)

type searchFixture struct {
	fixture
	invoice, reply, newsletter, trashed, quoted domain.MessageID
}

func newSearchFixture(t *testing.T) searchFixture {
	t.Helper()

	f := searchFixture{fixture: newFixture(t)}
	ctx := t.Context()

	invoice := f.testMessage("Invoice for December", testTime(0))
	invoice.HasAttachments = true
	f.invoice = f.createMessage(t, invoice)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{
		MessageID:   f.invoice,
		Text:        "The license key for your MacBook.",
		Attachments: []string{"invoice-2026-12.pdf"},
	}))

	reply := f.testMessage("Re: Invoice for December", testTime(1))
	reply.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "me@stint.dev", Name: "Vux"},
		{Kind: domain.AddressKindTo, Email: "lena@nordicstudio.co", Name: "Lena Hoffmann"},
	}
	reply.LabelRoles = []domain.MailboxRole{domain.MailboxRoleSent}
	reply.Flags.Seen = true
	f.reply = f.createMessage(t, reply)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{
		MessageID: f.reply,
		Text:      "Thanks, got it.",
		Quoted:    "The license key for your MacBook.",
	}))

	newsletter := f.testMessage("Weekly newsletter", testTime(2))
	newsletter.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "news@substack.com"},
		{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
		{Kind: domain.AddressKindDeliveredTo, Email: "support@stint.dev"},
	}
	newsletter.Flags.Seen = true
	f.newsletter = f.createMessage(t, newsletter)
	require.NoError(t, f.messages.PutMessageBody(ctx, domain.MessageBody{MessageID: f.newsletter, Text: "Three invoices to read."}))

	trashed := f.testMessage("Cheap license", testTime(3))
	trashed.LabelRoles = []domain.MailboxRole{domain.MailboxRoleTrash}
	f.trashed = f.createMessage(t, trashed)

	quoted := f.testMessage(`He said "hi" AND left`, testTime(4))
	quoted.Addresses = []domain.Address{
		{Kind: domain.AddressKindFrom, Email: "alice.support@stint.dev.example", Name: "Alice"},
		{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
	}
	quoted.Flags.Flagged = true
	f.quoted = f.createMessage(t, quoted)

	return f
}

func TestSearchMessages(t *testing.T) {
	f := newSearchFixture(t)
	role := func(r domain.MailboxRole) *domain.MailboxRole { return &r }
	boolPtr := func(b bool) *bool { return &b }
	at := func(minutes int) *time.Time { tm := testTime(minutes); return &tm }

	tests := []struct {
		name   string
		filter domain.SearchFilter
		want   []domain.MessageID
	}{
		{
			name:   "no filter leaves trash out",
			filter: domain.SearchFilter{},
			want:   []domain.MessageID{f.quoted, f.newsletter, f.reply, f.invoice},
		},
		{
			name:   "a word is a prefix",
			filter: domain.SearchFilter{Words: []string{"invoice"}},
			want:   []domain.MessageID{f.newsletter, f.reply, f.invoice},
		},
		{
			name:   "every word must match",
			filter: domain.SearchFilter{Words: []string{"inv", "dec"}},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "accents and case fold",
			filter: domain.SearchFilter{Words: []string{"MÁCBOOK"}},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "a phrase matches in order",
			filter: domain.SearchFilter{Phrases: []string{"license key"}},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "a phrase out of order matches nothing",
			filter: domain.SearchFilter{Phrases: []string{"key license"}},
			want:   []domain.MessageID{},
		},
		{
			name:   "a phrase is not a prefix",
			filter: domain.SearchFilter{Phrases: []string{"invoice"}},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "negation with words",
			filter: domain.SearchFilter{Words: []string{"invoice"}, NotWords: []string{"thanks"}},
			want:   []domain.MessageID{f.newsletter, f.invoice},
		},
		{
			name:   "negation alone",
			filter: domain.SearchFilter{NotWords: []string{"newsletter", "thanks"}},
			want:   []domain.MessageID{f.quoted, f.invoice},
		},
		{
			name:   "subject column",
			filter: domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnSubject, Word: "invoice"}}},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "from column",
			filter: domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnFrom, Word: "lena"}}},
			want:   []domain.MessageID{f.invoice},
		},
		{
			name:   "to column",
			filter: domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnTo, Word: "support"}}},
			want:   []domain.MessageID{f.newsletter},
		},
		{
			name:   "from column matches part of an address",
			filter: domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnFrom, Word: "support"}}},
			want:   []domain.MessageID{f.quoted},
		},
		{
			name:   "attachments column",
			filter: domain.SearchFilter{ColumnWords: []domain.ColumnWord{{Column: domain.SearchColumnAttachments, Word: "pdf"}}},
			want:   []domain.MessageID{f.invoice},
		},
		{
			name:   "whole from address",
			filter: domain.SearchFilter{From: []string{"Lena@NordicStudio.co"}},
			want:   []domain.MessageID{f.invoice},
		},
		{
			name:   "whole to address includes the receiving address",
			filter: domain.SearchFilter{To: []string{"support@stint.dev"}},
			want:   []domain.MessageID{f.newsletter},
		},
		{
			name:   "whole from and to addresses",
			filter: domain.SearchFilter{From: []string{"me@stint.dev"}, To: []string{"lena@nordicstudio.co"}},
			want:   []domain.MessageID{f.reply},
		},
		{
			name:   "whole to address with other filters",
			filter: domain.SearchFilter{To: []string{"me@stint.dev"}, Seen: boolPtr(false), NotWords: []string{"hi"}},
			want:   []domain.MessageID{f.invoice},
		},
		{
			name:   "whole address anywhere",
			filter: domain.SearchFilter{From: []string{"lena@nordicstudio.co"}, Anywhere: true},
			want:   []domain.MessageID{f.trashed, f.invoice},
		},
		{
			name:   "whole address with words",
			filter: domain.SearchFilter{Words: []string{"invoice"}, To: []string{"lena@nordicstudio.co"}},
			want:   []domain.MessageID{f.reply},
		},
		{
			name:   "has attachment",
			filter: domain.SearchFilter{HasAttachment: true},
			want:   []domain.MessageID{f.invoice},
		},
		{
			name:   "unread",
			filter: domain.SearchFilter{Seen: boolPtr(false)},
			want:   []domain.MessageID{f.quoted, f.invoice},
		},
		{
			name:   "read",
			filter: domain.SearchFilter{Seen: boolPtr(true)},
			want:   []domain.MessageID{f.newsletter, f.reply},
		},
		{
			name:   "flagged",
			filter: domain.SearchFilter{Flagged: true},
			want:   []domain.MessageID{f.quoted},
		},
		{
			name:   "mailbox role",
			filter: domain.SearchFilter{Words: []string{"invoice"}, Role: role(domain.MailboxRoleSent)},
			want:   []domain.MessageID{f.reply},
		},
		{
			name:   "trash",
			filter: domain.SearchFilter{Words: []string{"license"}, Role: role(domain.MailboxRoleTrash)},
			want:   []domain.MessageID{f.trashed},
		},
		{
			name:   "anywhere",
			filter: domain.SearchFilter{Words: []string{"license"}, Anywhere: true},
			want:   []domain.MessageID{f.trashed, f.reply, f.invoice},
		},
		{
			name:   "after is inclusive",
			filter: domain.SearchFilter{After: at(2)},
			want:   []domain.MessageID{f.quoted, f.newsletter},
		},
		{
			name:   "before is exclusive",
			filter: domain.SearchFilter{Words: []string{"invoice"}, Before: at(2)},
			want:   []domain.MessageID{f.reply, f.invoice},
		},
		{
			name:   "quotes and operators are plain words",
			filter: domain.SearchFilter{Words: []string{`"hi"`, "AND"}},
			want:   []domain.MessageID{f.quoted},
		},
		{
			name:   "a word of only punctuation matches nothing",
			filter: domain.SearchFilter{Words: []string{"-"}},
			want:   []domain.MessageID{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.filter.Limit = 50

			got, err := f.search.SearchMessages(t.Context(), tt.filter)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestSearchMessagesPaging(t *testing.T) {
	f := newFixture(t)

	var ids []domain.MessageID
	for i := range 7 {
		ids = append(ids, f.createMessage(t, f.testMessage("page", testTime(i))))
	}
	slices.Reverse(ids)

	for _, filter := range []domain.SearchFilter{{Words: []string{"page"}}, {From: []string{"lena@nordicstudio.co"}}, {}} {
		var got []domain.MessageID
		filter.Limit = 3
		for {
			page, err := f.search.SearchMessages(t.Context(), filter)
			require.NoError(t, err)
			got = append(got, page...)

			if len(page) < filter.Limit {
				break
			}

			filter.Cursor = &page[len(page)-1]
		}

		require.Equal(t, ids, got)
	}
}

func TestSearchMessagesInvalid(t *testing.T) {
	f := newFixture(t)

	_, err := f.search.SearchMessages(t.Context(), domain.SearchFilter{Words: []string{"a"}})
	require.EqualError(t, err, "check search filter: limit must be greater than 0")

	_, err = f.search.SearchMessages(t.Context(), domain.SearchFilter{
		ColumnWords: []domain.ColumnWord{{Column: "body", Word: "a"}},
		Limit:       10,
	})
	require.EqualError(t, err, `check search filter: unknown search column "body"`)
}

func TestSearchMessagesRoles(t *testing.T) {
	for _, tt := range []struct {
		name           string
		sparseRoleSize int
	}{
		{name: "roles read whole", sparseRoleSize: 10_000},
		{name: "roles checked per message", sparseRoleSize: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sqlite.SetSparseRoleSize(t, tt.sparseRoleSize)
			testSearchMessagesRoles(t)
		})
	}
}

func TestCountRoleMessagesCountsEachOnce(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	trashRole := domain.MailboxRoleTrash
	trash := createMailbox(t, sqlite.NewMailboxStore(f.db, gen.Queries{}), domain.Mailbox{AccountID: f.account.ID, Path: "Trash", Role: &trashRole})

	for minutes := range 3 {
		message := f.testMessage("trashed", testTime(minutes))
		message.LabelRoles = []domain.MailboxRole{domain.MailboxRoleTrash}
		id := f.createMessage(t, message)
		require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: trash.ID, UID: int64(minutes) + 1, MessageID: id}))
	}

	require.Equal(t, 3, sqlite.CountRoleMessages(t, f.db, domain.MailboxRoleTrash), "a label and a mailbox give the role once")

	sqlite.SetSparseRoleSize(t, 2)
	require.Equal(t, 2, sqlite.CountRoleMessages(t, f.db, domain.MailboxRoleTrash), "the count stops at the sparse size")
}

func testSearchMessagesRoles(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()
	mailboxes := sqlite.NewMailboxStore(f.db, gen.Queries{})

	newMailbox := func(path string, role domain.MailboxRole) domain.Mailbox {
		return createMailbox(t, mailboxes, domain.Mailbox{AccountID: f.account.ID, Path: path, Role: &role})
	}
	all := newMailbox("[Gmail]/All Mail", domain.MailboxRoleAll)
	trash := newMailbox("[Gmail]/Trash", domain.MailboxRoleTrash)
	sentBox := newMailbox("Sent", domain.MailboxRoleSent)

	create := func(subject string, minutes int, labelRoles []domain.MailboxRole, mailbox domain.Mailbox) domain.MessageID {
		message := f.testMessage(subject, testTime(minutes))
		message.LabelRoles = labelRoles
		id := f.createMessage(t, message)
		require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: mailbox.ID, UID: int64(minutes) + 1, MessageID: id}))

		return id
	}
	sent := create("sent", 0, []domain.MailboxRole{domain.MailboxRoleSent}, all)
	sentTrashed := create("sent then trashed", 1, []domain.MailboxRole{domain.MailboxRoleSent}, trash)
	trashedByMailbox := create("trashed with no label", 2, nil, trash)
	sentByMailbox := create("in the sent mailbox", 3, nil, sentBox)
	trashedByLabel := create("trashed by label", 4, []domain.MailboxRole{domain.MailboxRoleTrash}, all)

	search := func(filter domain.SearchFilter) []domain.MessageID {
		filter.Limit = 50
		ids, err := f.search.SearchMessages(ctx, filter)
		require.NoError(t, err)

		return ids
	}
	role := func(r domain.MailboxRole) *domain.MailboxRole { return &r }

	require.Equal(t, []domain.MessageID{sentByMailbox, sent}, search(domain.SearchFilter{}), "trash is left out by label and by mailbox")
	require.Equal(t, []domain.MessageID{sentByMailbox, sent}, search(domain.SearchFilter{Role: role(domain.MailboxRoleSent)}), "sent mail in the trash is left out")
	require.Equal(t, []domain.MessageID{trashedByLabel, trashedByMailbox, sentTrashed}, search(domain.SearchFilter{Role: role(domain.MailboxRoleTrash)}))
	require.Equal(t, []domain.MessageID{sentByMailbox, sentTrashed, sent}, search(domain.SearchFilter{Role: role(domain.MailboxRoleSent), Anywhere: true}))
	require.Equal(t, []domain.MessageID{trashedByLabel, sentByMailbox, trashedByMailbox, sentTrashed, sent}, search(domain.SearchFilter{Anywhere: true}))
	require.Equal(t, []domain.MessageID{sentByMailbox, sent}, search(domain.SearchFilter{Words: []string{"sent"}, Role: role(domain.MailboxRoleSent)}), "the index drives the role filter too")
	require.Equal(t, []domain.MessageID{sent}, search(domain.SearchFilter{Role: role(domain.MailboxRoleSent), Cursor: &sentByMailbox}))
	require.Equal(t, []domain.MessageID{trashedByLabel, trashedByMailbox, sentTrashed}, search(domain.SearchFilter{From: []string{"lena@nordicstudio.co"}, Role: role(domain.MailboxRoleTrash)}))
	require.Equal(t, []domain.MessageID{sentTrashed}, search(domain.SearchFilter{Role: role(domain.MailboxRoleTrash), Before: new(testTime(2))}))
	require.Equal(t, []domain.MessageID{trashedByLabel}, search(domain.SearchFilter{Words: []string{"trashed"}, Role: role(domain.MailboxRoleTrash), After: new(testTime(3))}))
	require.Empty(t, search(domain.SearchFilter{Role: role(domain.MailboxRoleDrafts)}), "no mail has the role")
	require.Empty(t, search(domain.SearchFilter{Words: []string{"sent"}, Role: role(domain.MailboxRoleDrafts)}))

	require.NoError(t, f.messages.DeleteLocation(ctx, trash.ID, 2))
	require.NoError(t, f.messages.AddLocation(ctx, domain.Location{MailboxID: all.ID, UID: 100, MessageID: sentTrashed}))
	require.Equal(t, []domain.MessageID{sentByMailbox, sentTrashed, sent}, search(domain.SearchFilter{Role: role(domain.MailboxRoleSent)}), "mail moved out of the trash is back")

	trash.Role = role(domain.MailboxRoleArchive)
	require.NoError(t, mailboxes.UpdateMailbox(ctx, trash))
	require.Equal(t, []domain.MessageID{sentByMailbox, trashedByMailbox, sentTrashed, sent}, search(domain.SearchFilter{}), "a mailbox's new role applies at once")
}

func TestSearchMessagesByReceiveTime(t *testing.T) {
	f := newFixture(t)
	ctx := t.Context()

	second := testTime(0)
	// later is created first: within a second, IDs follow the order mail arrives in,
	// not its receive time.
	later := f.createMessage(t, f.testMessage("dated", second.Add(1500*time.Millisecond)))
	next := f.createMessage(t, f.testMessage("dated", second.Add(time.Second)))
	half := f.createMessage(t, f.testMessage("dated", second.Add(500*time.Millisecond)))
	first := f.createMessage(t, f.testMessage("dated", second))
	vintage := f.createMessage(t, f.testMessage("dated", time.Date(1960, 1, 1, 0, 0, 0, 0, time.UTC)))
	require.Negative(t, vintage)

	at := func(d time.Duration) *time.Time { return new(second.Add(d)) }
	date := func(year int) *time.Time { return new(time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)) }

	tests := []struct {
		name          string
		after, before *time.Time
		want          []domain.MessageID
	}{
		{name: "after a second", after: at(time.Second), want: []domain.MessageID{next, later}},
		{name: "before a second", before: at(time.Second), want: []domain.MessageID{half, first, vintage}},
		{name: "after inside a second", after: at(700 * time.Millisecond), want: []domain.MessageID{next, later}},
		{name: "before inside a second", before: at(700 * time.Millisecond), want: []domain.MessageID{half, first, vintage}},
		{name: "after and before", after: at(500 * time.Millisecond), before: at(1500 * time.Millisecond), want: []domain.MessageID{next, half}},
		{name: "before 1965", before: date(1965), want: []domain.MessageID{vintage}},
		{name: "after 1965", after: date(1965), want: []domain.MessageID{next, half, first, later}},
		{name: "within 1960", after: date(1960), before: date(1961), want: []domain.MessageID{vintage}},
		{name: "after every id", after: new(domain.MaxMessageTime.Add(time.Nanosecond)), want: []domain.MessageID{}},
		{name: "before every id", before: new(domain.MinMessageTime.Add(-time.Nanosecond)), want: []domain.MessageID{}},
		{name: "after the first id", after: new(domain.MinMessageTime.Add(-time.Nanosecond)), want: []domain.MessageID{next, half, first, later, vintage}},
		{name: "before the last id", before: date(300000), want: []domain.MessageID{next, half, first, later, vintage}},
	}
	for _, tt := range tests {
		for _, driver := range []struct {
			name   string
			filter domain.SearchFilter
		}{
			{name: "messages"},
			{name: "words", filter: domain.SearchFilter{Words: []string{"dated"}}},
			{name: "address", filter: domain.SearchFilter{From: []string{"lena@nordicstudio.co"}}},
		} {
			t.Run(tt.name+"/"+driver.name, func(t *testing.T) {
				filter := driver.filter
				filter.After, filter.Before, filter.Limit = tt.after, tt.before, 50

				got, err := f.search.SearchMessages(ctx, filter)
				require.NoError(t, err)

				want := slices.Clone(tt.want)
				slices.SortFunc(want, func(a, b domain.MessageID) int { return cmp.Compare(b, a) })
				require.Equal(t, want, got)
			})
		}
	}
}
