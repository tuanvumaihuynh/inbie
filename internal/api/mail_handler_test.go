package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type fakeMailService struct {
	MailService

	threads     mail.ListThreadsResult
	messages    []domain.ThreadMessage
	suggestions []mail.Suggestion
	err         error

	listed    []mail.ListThreadsParams
	opened    []domain.ThreadID
	suggested []string
}

func (f *fakeMailService) ListThreads(_ context.Context, params mail.ListThreadsParams) (mail.ListThreadsResult, error) {
	f.listed = append(f.listed, params)
	return f.threads, f.err
}

func (f *fakeMailService) GetThread(_ context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error) {
	f.opened = append(f.opened, id)
	return f.messages, f.err
}

func (f *fakeMailService) SuggestSearch(_ context.Context, text string) ([]mail.Suggestion, error) {
	f.suggested = append(f.suggested, text)
	return f.suggestions, f.err
}

func newMailHandler(service *fakeMailService) (mailHandler, *bytes.Buffer) {
	var logs bytes.Buffer

	return mailHandler{
		logger:      slog.New(slog.NewTextHandler(&logs, nil)),
		mailService: service,
	}, &logs
}

var received = time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC)

func allInboxes() *inbiev1.View {
	return &inbiev1.View{Kind: &inbiev1.View_AllInboxes_{AllInboxes: &inbiev1.View_AllInboxes{}}}
}

func TestListThreads(t *testing.T) {
	service := &fakeMailService{threads: mail.ListThreadsResult{
		Threads: []domain.ThreadSummary{{
			ID:         7,
			AccountID:  2,
			MessageID:  1883635565199360,
			Subject:    "Hóa đơn tháng 12",
			Snippet:    "The license key",
			ReceivedAt: received,
			Participants: []domain.Address{
				{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena"},
				{Kind: domain.AddressKindFrom, Email: "me@stint.dev"},
			},
			MessageCount:   3,
			Unread:         true,
			Flagged:        true,
			HasAttachments: true,
		}},
		NextPageToken: "1883635565199360",
	}}
	handler, _ := newMailHandler(service)

	res, err := handler.ListThreads(t.Context(), &inbiev1.ListThreadsRequest{
		View:         allInboxes(),
		Query:        "invoice",
		Unread:       true,
		SearchServer: true,
		PageSize:     20,
		PageToken:    "99",
	})
	require.NoError(t, err)

	want := &inbiev1.ListThreadsResponse{
		Threads: []*inbiev1.ThreadSummary{{
			Id:         "7",
			AccountId:  "2",
			MessageId:  "1883635565199360",
			Subject:    "Hóa đơn tháng 12",
			Snippet:    "The license key",
			ReceivedAt: timestamppb.New(received),
			Participants: []*inbiev1.Address{
				{Email: "lena@nordicstudio.co", Name: "Lena"},
				{Email: "me@stint.dev"},
			},
			MessageCount:   3,
			Unread:         true,
			Flagged:        true,
			HasAttachments: true,
		}},
		NextPageToken: "1883635565199360",
	}
	assert.True(t, proto.Equal(want, res), res)

	assert.Equal(t, []mail.ListThreadsParams{{
		View:         mail.View{Role: new(domain.MailboxRoleInbox)},
		Query:        "invoice",
		Unread:       true,
		SearchServer: true,
		PageSize:     20,
		PageToken:    "99",
	}}, service.listed)
}

func TestListThreadsViews(t *testing.T) {
	tests := []struct {
		name string
		view *inbiev1.View
		want mail.View
	}{
		{name: "all inboxes", view: allInboxes(), want: mail.View{Role: new(domain.MailboxRoleInbox)}},
		{name: "flagged", view: &inbiev1.View{Kind: &inbiev1.View_Flagged_{Flagged: &inbiev1.View_Flagged{}}}, want: mail.View{Flagged: true}},
		{name: "sent", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_SENT}}, want: mail.View{Role: new(domain.MailboxRoleSent)}},
		{name: "drafts", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_DRAFTS}}, want: mail.View{Role: new(domain.MailboxRoleDrafts)}},
		{name: "archive", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_ARCHIVE}}, want: mail.View{Role: new(domain.MailboxRoleArchive)}},
		{name: "trash", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_TRASH}}, want: mail.View{Role: new(domain.MailboxRoleTrash)}},
		{name: "inbox", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX}}, want: mail.View{Role: new(domain.MailboxRoleInbox)}},
		{name: "all mail", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_ALL}}, want: mail.View{Role: new(domain.MailboxRoleAll)}},
		{name: "space", view: &inbiev1.View{Kind: &inbiev1.View_SpaceId{SpaceId: "work"}}, want: mail.View{SpaceID: "work"}},
		{name: "junk", view: &inbiev1.View{Kind: &inbiev1.View_MailboxRole{MailboxRole: inbiev1.MailboxRole_MAILBOX_ROLE_JUNK}}, want: mail.View{Role: new(domain.MailboxRoleJunk)}},
		{name: "a mailbox", view: &inbiev1.View{Kind: &inbiev1.View_MailboxId{MailboxId: "12"}}, want: mail.View{MailboxID: new(domain.MailboxID(12))}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service := &fakeMailService{}
			handler, _ := newMailHandler(service)

			_, err := handler.ListThreads(t.Context(), &inbiev1.ListThreadsRequest{View: tt.view})
			require.NoError(t, err)
			require.Len(t, service.listed, 1)
			assert.Equal(t, tt.want, service.listed[0].View)
		})
	}
}

func TestListThreadsRejectsMissingViews(t *testing.T) {
	for name, view := range map[string]*inbiev1.View{
		"no view":         nil,
		"no kind":         {},
		"no mailbox role": {Kind: &inbiev1.View_MailboxRole{}},
		"unknown role":    {Kind: &inbiev1.View_MailboxRole{MailboxRole: 99}},
		"no space id":     {Kind: &inbiev1.View_SpaceId{}},
		"no mailbox id":   {Kind: &inbiev1.View_MailboxId{}},
		"bad mailbox id":  {Kind: &inbiev1.View_MailboxId{MailboxId: "x"}},
	} {
		service := &fakeMailService{}
		handler, _ := newMailHandler(service)

		_, err := handler.ListThreads(t.Context(), &inbiev1.ListThreadsRequest{View: view})
		assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), name)
		assert.Empty(t, service.listed, name)
	}
}

func TestGetThread(t *testing.T) {
	sent := received.Add(-time.Minute)
	html := "<p>Hi</p>"
	service := &fakeMailService{messages: []domain.ThreadMessage{
		{
			Message: domain.Message{
				ID:        70,
				AccountID: 2,
				ThreadID:  7,
				Subject:   "Invoice",
				Addresses: []domain.Address{
					{Kind: domain.AddressKindFrom, Email: "lena@nordicstudio.co", Name: "Lena"},
					{Kind: domain.AddressKindTo, Email: "me@stint.dev"},
					{Kind: domain.AddressKindTo, Email: "ops@stint.dev", Name: "Ops"},
					{Kind: domain.AddressKindCc, Email: "cc@stint.dev"},
					{Kind: domain.AddressKindBcc, Email: "bcc@stint.dev"},
					{Kind: domain.AddressKindDeliveredTo, Email: "support@stint.dev"},
				},
				SentAt:         &sent,
				ReceivedAt:     received,
				Flags:          domain.MessageFlags{Seen: true, Flagged: true},
				HasAttachments: true,
			},
			Roles: domain.MessageRoles{domain.MailboxRoleJunk},
			Body: &domain.MessageBody{MessageID: 70, Text: "Hi", Quoted: "> earlier", HTML: &html, Attachments: []domain.Attachment{
				{MessageID: 70, Part: "2", Name: "a.pdf", MIMEType: "application/pdf", Size: 1200},
				{MessageID: 70, Part: "1.2", Name: "logo.png", MIMEType: "image/png", Size: 80, ContentID: new("logo@x"), Inline: true},
			}},
		},
		{Message: domain.Message{ID: 71, AccountID: 2, ThreadID: 7, Subject: "Re: Invoice", ReceivedAt: received}},
	}}
	handler, _ := newMailHandler(service)

	res, err := handler.GetThread(t.Context(), &inbiev1.GetThreadRequest{Id: "7"})
	require.NoError(t, err)
	assert.Equal(t, []domain.ThreadID{7}, service.opened)

	want := &inbiev1.GetThreadResponse{Messages: []*inbiev1.Message{
		{
			Id:          "70",
			ThreadId:    "7",
			AccountId:   "2",
			Subject:     "Invoice",
			From:        []*inbiev1.Address{{Email: "lena@nordicstudio.co", Name: "Lena"}},
			To:          []*inbiev1.Address{{Email: "me@stint.dev"}, {Email: "ops@stint.dev", Name: "Ops"}},
			Cc:          []*inbiev1.Address{{Email: "cc@stint.dev"}},
			Bcc:         []*inbiev1.Address{{Email: "bcc@stint.dev"}},
			DeliveredTo: &inbiev1.Address{Email: "support@stint.dev"},
			SentAt:      timestamppb.New(sent),
			ReceivedAt:  timestamppb.New(received),
			Flagged:     true,
			Body: &inbiev1.MessageBody{
				Text:        "Hi",
				Quoted:      "> earlier",
				Attachments: []string{"a.pdf"},
				Html:        &html,
			},
			Attachments: []*inbiev1.Attachment{
				{Id: "2", Name: "a.pdf", MimeType: "application/pdf", Size: 1200},
				{Id: "1.2", Name: "logo.png", MimeType: "image/png", Size: 80, ContentId: "logo@x", Inline: true},
			},
			HasAttachments:    true,
			Junk:              true,
			SenderTrustDomain: "nordicstudio.co",
		},
		{
			Id:         "71",
			ThreadId:   "7",
			AccountId:  "2",
			Subject:    "Re: Invoice",
			ReceivedAt: timestamppb.New(received),
			Unread:     true,
		},
	}}
	assert.True(t, proto.Equal(want, res), res)
}

func TestGetThreadRejectsBadIDs(t *testing.T) {
	for _, id := range []string{"", "abc", "0", "-1", "1.5", "9223372036854775808"} {
		service := &fakeMailService{}
		handler, _ := newMailHandler(service)

		_, err := handler.GetThread(t.Context(), &inbiev1.GetThreadRequest{Id: id})
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), id)
		assert.Empty(t, service.opened)
	}
}

func TestSuggestSearch(t *testing.T) {
	service := &fakeMailService{suggestions: []mail.Suggestion{
		{Kind: mail.SuggestionKindContact, Query: "from:lena@nordicstudio.co", Title: "Lena", Detail: "lena@nordicstudio.co"},
		{Kind: mail.SuggestionKindSubject, Query: `subject:"Invoice"`, Title: "Invoice"},
		{Kind: mail.SuggestionKindOperator, Query: "in:sent", Title: "in:sent"},
		{Query: "x"},
	}}
	handler, _ := newMailHandler(service)

	res, err := handler.SuggestSearch(t.Context(), &inbiev1.SuggestSearchRequest{Query: "from:le"})
	require.NoError(t, err)
	assert.Equal(t, []string{"from:le"}, service.suggested)

	want := &inbiev1.SuggestSearchResponse{Suggestions: []*inbiev1.SearchSuggestion{
		{Kind: inbiev1.SearchSuggestion_KIND_CONTACT, Query: "from:lena@nordicstudio.co", Title: "Lena", Detail: "lena@nordicstudio.co"},
		{Kind: inbiev1.SearchSuggestion_KIND_SUBJECT, Query: `subject:"Invoice"`, Title: "Invoice"},
		{Kind: inbiev1.SearchSuggestion_KIND_OPERATOR, Query: "in:sent", Title: "in:sent"},
		{Kind: inbiev1.SearchSuggestion_KIND_UNSPECIFIED, Query: "x"},
	}}
	assert.True(t, proto.Equal(want, res), res)
}

func TestMailHandlerMapsErrors(t *testing.T) {
	tests := []struct {
		name    string
		err     error
		code    connect.Code
		message string
		logged  bool
	}{
		{name: "not found", err: mail.ErrThreadNotFound, code: connect.CodeNotFound, message: "thread not found"},
		{name: "bad page token", err: mail.ErrInvalidPageToken, code: connect.CodeInvalidArgument, message: "page token is not valid"},
		{name: "canceled", err: fmt.Errorf("search messages: %w", context.Canceled), code: connect.CodeCanceled, message: "search messages: context canceled"},
		{name: "unexpected", err: errors.New("search messages: disk I/O error"), code: connect.CodeInternal, logged: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, logs := newMailHandler(&fakeMailService{err: tt.err})

			_, listErr := handler.ListThreads(t.Context(), &inbiev1.ListThreadsRequest{View: allInboxes()})
			_, getErr := handler.GetThread(t.Context(), &inbiev1.GetThreadRequest{Id: "7"})
			_, suggestErr := handler.SuggestSearch(t.Context(), &inbiev1.SuggestSearchRequest{Query: "x"})

			for operation, err := range map[string]error{"list threads": listErr, "get thread": getErr, "suggest search": suggestErr} {
				var connectErr *connect.Error
				require.ErrorAs(t, err, &connectErr)
				assert.Equal(t, tt.code, connectErr.Code())

				message := tt.message
				if message == "" {
					message = operation + " failed"
				}
				assert.Equal(t, message, connectErr.Message())
			}

			if tt.logged {
				assert.Equal(t, 3, bytes.Count(logs.Bytes(), []byte("request failed")))
			} else {
				assert.Empty(t, logs.String())
			}
		})
	}
}

type fakeWriteService struct {
	MailService

	counts   mail.UnreadCounts
	move     domain.Move
	err      error
	seen     []mail.SetSeenParams
	archived [][]domain.ThreadID
	undone   []domain.Move
	moved    []mail.MoveParams
	junked   []mail.SetJunkParams

	mailboxes []domain.MailboxSummary
}

func (f *fakeWriteService) GetUnreadCounts(context.Context) (mail.UnreadCounts, error) {
	return f.counts, f.err
}

func (f *fakeWriteService) SetSeen(_ context.Context, params mail.SetSeenParams) error {
	f.seen = append(f.seen, params)
	return f.err
}

func (f *fakeWriteService) Archive(_ context.Context, ids []domain.ThreadID) (domain.Move, error) {
	f.archived = append(f.archived, ids)
	return f.move, f.err
}

func (f *fakeWriteService) Move(_ context.Context, params mail.MoveParams) (domain.Move, error) {
	f.moved = append(f.moved, params)
	return f.move, f.err
}

func (f *fakeWriteService) SetJunk(_ context.Context, params mail.SetJunkParams) (domain.Move, error) {
	f.junked = append(f.junked, params)
	return f.move, f.err
}

func (f *fakeWriteService) ListMailboxes(context.Context) ([]domain.MailboxSummary, error) {
	return f.mailboxes, f.err
}

func (f *fakeWriteService) Undo(_ context.Context, move domain.Move) error {
	f.undone = append(f.undone, move)
	return f.err
}

type fakeSendService struct {
	MailService

	sent     []mail.SendParams
	canceled []domain.OutboxID
	saved    []mail.SaveDraftParams
	got      []domain.MessageID
	deleted  []domain.MessageID
	draft    mail.Draft
	err      error
}

func (f *fakeSendService) Send(_ context.Context, params mail.SendParams) (domain.OutboxMessage, error) {
	f.sent = append(f.sent, params)
	if f.err != nil {
		return domain.OutboxMessage{}, f.err
	}

	return domain.OutboxMessage{
		ID:        9,
		AccountID: 1,
		To:        params.To,
		Subject:   params.Subject,
		SendAt:    time.Date(2026, 12, 5, 10, 0, 10, 0, time.UTC),
	}, nil
}

func (f *fakeSendService) CancelSend(_ context.Context, id domain.OutboxID) error {
	f.canceled = append(f.canceled, id)
	return f.err
}

func (f *fakeSendService) SaveDraft(_ context.Context, params mail.SaveDraftParams) (mail.Draft, error) {
	f.saved = append(f.saved, params)
	if f.err != nil {
		return mail.Draft{}, f.err
	}

	return f.draft, nil
}

func (f *fakeSendService) GetDraft(_ context.Context, id domain.MessageID) (mail.Draft, error) {
	f.got = append(f.got, id)
	if f.err != nil {
		return mail.Draft{}, f.err
	}

	return f.draft, nil
}

func (f *fakeSendService) DeleteDraft(_ context.Context, id domain.MessageID) error {
	f.deleted = append(f.deleted, id)
	return f.err
}

func TestSendAndCancel(t *testing.T) {
	service := &fakeSendService{}
	handler := mailHandler{logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), mailService: service}

	res, err := handler.Send(t.Context(), &inbiev1.SendRequest{
		Kind:      inbiev1.SendRequest_KIND_REPLY,
		MessageId: "-12",
		From:      "ana@stint.dev",
		To:        []*inbiev1.Address{{Email: " bo@stint.dev ", Name: "Bo"}},
		Cc:        []*inbiev1.Address{{Email: "cy@stint.dev"}},
		Bcc:       []*inbiev1.Address{{Email: "dee@stint.dev"}},
		Subject:   "Re: Lunch",
		Body:      "Yes.",
	})
	require.NoError(t, err)

	answered := domain.MessageID(-12)
	assert.Equal(t, []mail.SendParams{{
		Kind:      mail.SendKindReply,
		MessageID: &answered,
		From:      "ana@stint.dev",
		To:        []domain.Address{{Email: "bo@stint.dev", Name: "Bo"}},
		Cc:        []domain.Address{{Email: "cy@stint.dev"}},
		Bcc:       []domain.Address{{Email: "dee@stint.dev"}},
		Subject:   "Re: Lunch",
		Body:      "Yes.",
	}}, service.sent)
	assert.True(t, proto.Equal(&inbiev1.OutboxMessage{
		Id:        "9",
		AccountId: "1",
		To:        []*inbiev1.Address{{Email: "bo@stint.dev", Name: "Bo"}},
		Subject:   "Re: Lunch",
		SendAt:    timestamppb.New(time.Date(2026, 12, 5, 10, 0, 10, 0, time.UTC)),
	}, res.GetMessage()), res.GetMessage())

	_, err = handler.Send(t.Context(), &inbiev1.SendRequest{Kind: inbiev1.SendRequest_KIND_REPLY, MessageId: "x"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = handler.CancelSend(t.Context(), &inbiev1.CancelSendRequest{Id: "9"})
	require.NoError(t, err)
	assert.Equal(t, []domain.OutboxID{9}, service.canceled)

	_, err = handler.CancelSend(t.Context(), &inbiev1.CancelSendRequest{Id: "nine"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	tests := []struct {
		err  error
		code connect.Code
	}{
		{err: mail.ErrSendFromAlias, code: connect.CodeFailedPrecondition},
		{err: mail.ErrSendStarted, code: connect.CodeFailedPrecondition},
		{err: mail.ErrOutboxMessageNotFound, code: connect.CodeNotFound},
	}
	for _, tt := range tests {
		service.err = tt.err
		_, err = handler.CancelSend(t.Context(), &inbiev1.CancelSendRequest{Id: "9"})
		assert.Equal(t, tt.code, connect.CodeOf(err), tt.err)
	}

	service.err = mail.ErrSendFromAlias
	_, err = handler.Send(t.Context(), &inbiev1.SendRequest{Kind: inbiev1.SendRequest_KIND_NEW, From: "hello@stint.dev"})
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodeFailedPrecondition, connectErr.Code())
	assert.Equal(t, mail.ErrSendFromAlias.Message, connectErr.Message())
}

func TestMailWrites(t *testing.T) {
	inbox := domain.MailboxID(3)
	service := &fakeWriteService{
		counts: mail.UnreadCounts{AllInboxes: 4, Flagged: 1, Mailboxes: map[domain.MailboxRole]int{
			domain.MailboxRoleInbox: 4,
			domain.MailboxRoleTrash: 2,
		}, Spaces: map[string]int{"work": 3, "personal": 0}},
		move: domain.Move{
			{MessageID: 1883635565199360, Role: new(domain.MailboxRoleInbox)},
			{MessageID: -5, Role: new(domain.MailboxRoleInbox), MailboxID: &inbox},
		},
	}
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	handler := mailHandler{logger: logger, mailService: service}

	counts, err := handler.GetUnreadCounts(t.Context(), &inbiev1.GetUnreadCountsRequest{})
	require.NoError(t, err)
	assert.True(t, proto.Equal(&inbiev1.GetUnreadCountsResponse{
		AllInboxes: 4,
		Flagged:    1,
		Mailboxes: []*inbiev1.MailboxCount{
			{Role: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX, Unread: 4},
			{Role: inbiev1.MailboxRole_MAILBOX_ROLE_TRASH, Unread: 2},
		},
		Spaces: []*inbiev1.SpaceCount{
			{SpaceId: "personal", Unread: 0},
			{SpaceId: "work", Unread: 3},
		},
	}, counts), counts)

	_, err = handler.SetSeen(t.Context(), &inbiev1.SetSeenRequest{ThreadIds: []string{"7", "8"}, Seen: true})
	require.NoError(t, err)
	assert.Equal(t, []mail.SetSeenParams{{ThreadIDs: []domain.ThreadID{7, 8}, Seen: true}}, service.seen)

	_, err = handler.SetSeen(t.Context(), &inbiev1.SetSeenRequest{})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	archived, err := handler.Archive(t.Context(), &inbiev1.ArchiveRequest{ThreadIds: []string{"7"}})
	require.NoError(t, err)
	assert.True(t, proto.Equal(&inbiev1.Move{Messages: []*inbiev1.MovedMessage{
		{MessageId: "1883635565199360", Role: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX},
		{MessageId: "-5", Role: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX, MailboxId: "3"},
	}}, archived.GetMove()))

	_, err = handler.Undo(t.Context(), &inbiev1.UndoRequest{Move: archived.GetMove()})
	require.NoError(t, err)
	assert.Equal(t, []domain.Move{service.move}, service.undone, "a move comes back as it went")

	service.err = mail.ErrThreadNotFound
	_, err = handler.Archive(t.Context(), &inbiev1.ArchiveRequest{ThreadIds: []string{"9"}})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestListThreadsInAMissingSpace(t *testing.T) {
	handler, _ := newMailHandler(&fakeMailService{err: mail.ErrSpaceNotFound})

	_, err := handler.ListThreads(t.Context(), &inbiev1.ListThreadsRequest{View: &inbiev1.View{Kind: &inbiev1.View_SpaceId{SpaceId: "gone"}}})
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

type fakeAddressService struct {
	MailService

	addresses []mail.ReceivedAddress
	limits    []int
	err       error
}

func (f *fakeAddressService) ListReceivedAddresses(_ context.Context, limit int) ([]mail.ReceivedAddress, error) {
	f.limits = append(f.limits, limit)

	return f.addresses, f.err
}

func TestListReceivedAddresses(t *testing.T) {
	service := &fakeAddressService{addresses: []mail.ReceivedAddress{
		{ReceivedAddress: domain.ReceivedAddress{Email: "me@app2.com", MessageCount: 9, LastReceivedAt: received}, SpaceID: "personal"},
		{ReceivedAddress: domain.ReceivedAddress{Email: "ana@stint.dev", MessageCount: 2, LastReceivedAt: received}},
	}}
	handler := mailHandler{logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), mailService: service}

	res, err := handler.ListReceivedAddresses(t.Context(), &inbiev1.ListReceivedAddressesRequest{Limit: 20})
	require.NoError(t, err)
	assert.True(t, proto.Equal(&inbiev1.ListReceivedAddressesResponse{Addresses: []*inbiev1.ReceivedAddress{
		{Email: "me@app2.com", MessageCount: 9, LastReceivedAt: timestamppb.New(received), SpaceId: "personal"},
		{Email: "ana@stint.dev", MessageCount: 2, LastReceivedAt: timestamppb.New(received)},
	}}, res), res)
	assert.Equal(t, []int{20}, service.limits)

	service.err = mail.ErrInvalidLimit
	_, err = handler.ListReceivedAddresses(t.Context(), &inbiev1.ListReceivedAddressesRequest{Limit: -1})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}

func TestMoveAndSetJunk(t *testing.T) {
	label, spam := domain.MailboxID(8), domain.MailboxID(9)
	service := &fakeWriteService{move: domain.Move{
		{MessageID: 70, Role: new(domain.MailboxRoleInbox), LabelID: &label},
		{MessageID: 71, Role: new(domain.MailboxRoleJunk), MailboxID: &spam},
	}}
	handler, _ := newMailHandler(&fakeMailService{MailService: service})

	moved, err := handler.Move(t.Context(), &inbiev1.MoveRequest{ThreadIds: []string{"7"}, MailboxId: "8"})
	require.NoError(t, err)
	assert.Equal(t, []mail.MoveParams{{ThreadIDs: []domain.ThreadID{7}, MailboxID: 8}}, service.moved)

	wantMove := &inbiev1.Move{Messages: []*inbiev1.MovedMessage{
		{MessageId: "70", Role: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX, LabelId: "8"},
		{MessageId: "71", Role: inbiev1.MailboxRole_MAILBOX_ROLE_JUNK, MailboxId: "9"},
	}}
	assert.True(t, proto.Equal(wantMove, moved.GetMove()), moved)

	junked, err := handler.SetJunk(t.Context(), &inbiev1.SetJunkRequest{ThreadIds: []string{"7", "8"}, Junk: true})
	require.NoError(t, err)
	assert.Equal(t, []mail.SetJunkParams{{ThreadIDs: []domain.ThreadID{7, 8}, Junk: true}}, service.junked)
	assert.True(t, proto.Equal(wantMove, junked.GetMove()))

	_, err = handler.Undo(t.Context(), &inbiev1.UndoRequest{Move: moved.GetMove()})
	require.NoError(t, err)
	assert.Equal(t, []domain.Move{service.move}, service.undone, "the label comes back for the undo")

	_, err = handler.Move(t.Context(), &inbiev1.MoveRequest{ThreadIds: []string{"7"}})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "a mailbox is required")

	_, err = handler.SetJunk(t.Context(), &inbiev1.SetJunkRequest{})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = handler.Undo(t.Context(), &inbiev1.UndoRequest{Move: &inbiev1.Move{Messages: []*inbiev1.MovedMessage{{MessageId: "70", LabelId: "x"}}}})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	for err, code := range map[error]connect.Code{
		mail.ErrOtherAccount:    connect.CodeInvalidArgument,
		mail.ErrMailboxNotFound: connect.CodeNotFound,
		mail.ErrNoJunkMailbox:   connect.CodeFailedPrecondition,
	} {
		service.err = err
		_, gotErr := handler.Move(t.Context(), &inbiev1.MoveRequest{ThreadIds: []string{"7"}, MailboxId: "8"})
		assert.Equal(t, code, connect.CodeOf(gotErr), err)
	}
}

func TestListMailboxes(t *testing.T) {
	inbox, parent := domain.MailboxID(1), domain.MailboxID(3)
	service := &fakeWriteService{mailboxes: []domain.MailboxSummary{
		{Mailbox: domain.Mailbox{ID: inbox, AccountID: 2, Path: "INBOX", Delimiter: "/", Role: new(domain.MailboxRoleInbox)}, Threads: 12, Unread: 3},
		{Mailbox: domain.Mailbox{ID: 2, AccountID: 2, Path: "Junk", Delimiter: "/", Role: new(domain.MailboxRoleJunk)}, Threads: 4, Unread: 4},
		{Mailbox: domain.Mailbox{ID: parent, AccountID: 2, Path: "Work", Delimiter: "/"}, Threads: 1},
		{Mailbox: domain.Mailbox{ID: 4, AccountID: 2, Path: "Work/Clients", Delimiter: "/"}, ParentID: &parent, Threads: 2, Unread: 1},
	}}
	handler, _ := newMailHandler(&fakeMailService{MailService: service})

	res, err := handler.ListMailboxes(t.Context(), &inbiev1.ListMailboxesRequest{})
	require.NoError(t, err)
	assert.True(t, proto.Equal(&inbiev1.ListMailboxesResponse{Mailboxes: []*inbiev1.Mailbox{
		{Id: "1", AccountId: "2", Name: "INBOX", Path: "INBOX", Role: inbiev1.MailboxRole_MAILBOX_ROLE_INBOX, UnreadCount: 3, TotalCount: 12},
		{Id: "2", AccountId: "2", Name: "Junk", Path: "Junk", Role: inbiev1.MailboxRole_MAILBOX_ROLE_JUNK, UnreadCount: 4, TotalCount: 4},
		{Id: "3", AccountId: "2", Name: "Work", Path: "Work", TotalCount: 1},
		{Id: "4", AccountId: "2", Name: "Clients", Path: "Work/Clients", ParentId: "3", UnreadCount: 1, TotalCount: 2},
	}}, res), res)
}

func TestSendWithAttachmentsFromADraft(t *testing.T) {
	service := &fakeSendService{}
	handler := mailHandler{logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), mailService: service}

	_, err := handler.Send(t.Context(), &inbiev1.SendRequest{
		Kind:    inbiev1.SendRequest_KIND_NEW,
		From:    "ana@stint.dev",
		To:      []*inbiev1.Address{{Email: "bo@stint.dev"}},
		DraftId: "42",
		Attachments: []*inbiev1.OutgoingAttachment{
			{Path: "/tmp/plan.pdf", Name: " Plan.pdf "},
			{MessageId: "42", AttachmentId: "2"},
		},
	})
	require.NoError(t, err)

	draftID := domain.MessageID(42)
	require.Len(t, service.sent, 1)
	assert.Equal(t, &draftID, service.sent[0].DraftID)
	assert.Equal(t, []mail.OutgoingAttachment{
		{Path: "/tmp/plan.pdf", Name: "Plan.pdf"},
		{MessageID: &draftID, Part: "2"},
	}, service.sent[0].Attachments)

	_, err = handler.Send(t.Context(), &inbiev1.SendRequest{Kind: inbiev1.SendRequest_KIND_NEW, DraftId: "x"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	_, err = handler.Send(t.Context(), &inbiev1.SendRequest{
		Kind:        inbiev1.SendRequest_KIND_NEW,
		Attachments: []*inbiev1.OutgoingAttachment{{MessageId: "x", AttachmentId: "2"}},
	})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	service.err = mail.ErrAttachmentsTooLarge
	_, err = handler.Send(t.Context(), &inbiev1.SendRequest{Kind: inbiev1.SendRequest_KIND_NEW})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	assert.Contains(t, err.Error(), "Attachments can be up to 25 MB in all.")
}

func TestDrafts(t *testing.T) {
	answers := domain.MessageID(-12)
	savedAt := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	service := &fakeSendService{draft: mail.Draft{
		Draft:   domain.Draft{ID: 42, AccountID: 1, Kind: domain.DraftKindReply, Answers: &answers},
		From:    "ana@stint.dev",
		To:      []domain.Address{{Kind: domain.AddressKindTo, Email: "bo@stint.dev", Name: "Bo"}},
		Bcc:     []domain.Address{{Kind: domain.AddressKindBcc, Email: "dee@stint.dev"}},
		Subject: "Re: Lunch",
		Body:    "Yes.",
		Attachments: []domain.Attachment{
			{MessageID: 42, Part: "2", Name: "menu.pdf", MIMEType: "application/pdf", Size: 4},
		},
		SavedAt: savedAt,
	}}
	handler := mailHandler{logger: slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)), mailService: service}

	want := &inbiev1.Draft{
		Id:        "42",
		AccountId: "1",
		Kind:      inbiev1.SendRequest_KIND_REPLY,
		MessageId: "-12",
		From:      "ana@stint.dev",
		To:        []*inbiev1.Address{{Email: "bo@stint.dev", Name: "Bo"}},
		Cc:        []*inbiev1.Address{},
		Bcc:       []*inbiev1.Address{{Email: "dee@stint.dev"}},
		Subject:   "Re: Lunch",
		Body:      "Yes.",
		Attachments: []*inbiev1.Attachment{
			{Id: "2", Name: "menu.pdf", MimeType: "application/pdf", Size: 4},
		},
		SavedAt: timestamppb.New(savedAt),
	}

	saved, err := handler.SaveDraft(t.Context(), &inbiev1.SaveDraftRequest{
		DraftId:     "42",
		Kind:        inbiev1.SendRequest_KIND_REPLY,
		MessageId:   "-12",
		From:        "ana@stint.dev",
		To:          []*inbiev1.Address{{Email: "bo@stint.dev", Name: "Bo"}},
		Bcc:         []*inbiev1.Address{{Email: "dee@stint.dev"}},
		Subject:     "Re: Lunch",
		Body:        "Yes.",
		Attachments: []*inbiev1.OutgoingAttachment{{MessageId: "42", AttachmentId: "2"}},
	})
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, saved.GetDraft()), saved.GetDraft())

	draftID := domain.MessageID(42)
	assert.Equal(t, []mail.SaveDraftParams{{
		DraftID:     &draftID,
		Kind:        mail.SendKindReply,
		MessageID:   &answers,
		From:        "ana@stint.dev",
		To:          []domain.Address{{Email: "bo@stint.dev", Name: "Bo"}},
		Cc:          []domain.Address{},
		Bcc:         []domain.Address{{Email: "dee@stint.dev"}},
		Subject:     "Re: Lunch",
		Body:        "Yes.",
		Attachments: []mail.OutgoingAttachment{{MessageID: &draftID, Part: "2"}},
	}}, service.saved)

	got, err := handler.GetDraft(t.Context(), &inbiev1.GetDraftRequest{DraftId: "42"})
	require.NoError(t, err)
	assert.True(t, proto.Equal(want, got.GetDraft()), got.GetDraft())

	_, err = handler.DeleteDraft(t.Context(), &inbiev1.DeleteDraftRequest{DraftId: "42"})
	require.NoError(t, err)
	assert.Equal(t, []domain.MessageID{42}, service.got)
	assert.Equal(t, []domain.MessageID{42}, service.deleted)

	_, err = handler.GetDraft(t.Context(), &inbiev1.GetDraftRequest{DraftId: "draft"})
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))

	for _, tt := range []struct {
		err  error
		code connect.Code
	}{
		{err: mail.ErrDraftNotFound, code: connect.CodeNotFound},
		{err: mail.ErrNoDraftsMailbox, code: connect.CodeFailedPrecondition},
		{err: mail.ErrDraftNotDownloaded, code: connect.CodeUnavailable},
	} {
		service.err = tt.err
		_, err = handler.SaveDraft(t.Context(), &inbiev1.SaveDraftRequest{Kind: inbiev1.SendRequest_KIND_NEW})
		assert.Equal(t, tt.code, connect.CodeOf(err), tt.err)
		_, err = handler.DeleteDraft(t.Context(), &inbiev1.DeleteDraftRequest{DraftId: "42"})
		assert.Equal(t, tt.code, connect.CodeOf(err), tt.err)
	}
}
