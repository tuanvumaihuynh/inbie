package api

import (
	"context"
	"log/slog"
	"math"
	"strconv"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type mailHandler struct {
	inbiev1connect.UnimplementedMailServiceHandler

	logger      *slog.Logger
	mailService MailService
}

func (h mailHandler) ListThreads(ctx context.Context, req *inbiev1.ListThreadsRequest) (*inbiev1.ListThreadsResponse, error) {
	view, err := viewFromProto(req.GetView())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.ListThreads(ctx, mail.ListThreadsParams{
		View:         view,
		Query:        req.GetQuery(),
		Unread:       req.GetUnread(),
		SearchServer: req.GetSearchServer(),
		PageSize:     int(req.GetPageSize()),
		PageToken:    req.GetPageToken(),
	})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "list threads", err)
	}

	threads := make([]*inbiev1.ThreadSummary, len(res.Threads))
	for i, thread := range res.Threads {
		threads[i] = threadSummaryToProto(thread)
	}

	return &inbiev1.ListThreadsResponse{Threads: threads, NextPageToken: res.NextPageToken}, nil
}

func (h mailHandler) GetThread(ctx context.Context, req *inbiev1.GetThreadRequest) (*inbiev1.GetThreadResponse, error) {
	id, err := idFromProto("thread", req.GetId())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.GetThread(ctx, domain.ThreadID(id))
	if err != nil {
		return nil, serviceError(ctx, h.logger, "get thread", err)
	}

	messages := make([]*inbiev1.Message, len(res))
	for i, m := range res {
		messages[i] = messageToProto(m)
	}

	return &inbiev1.GetThreadResponse{Messages: messages}, nil
}

func (h mailHandler) SuggestSearch(ctx context.Context, req *inbiev1.SuggestSearchRequest) (*inbiev1.SuggestSearchResponse, error) {
	res, err := h.mailService.SuggestSearch(ctx, req.GetQuery())
	if err != nil {
		return nil, serviceError(ctx, h.logger, "suggest search", err)
	}

	suggestions := make([]*inbiev1.SearchSuggestion, len(res))
	for i, s := range res {
		suggestions[i] = &inbiev1.SearchSuggestion{
			Kind:   suggestionKindToProto(s.Kind),
			Query:  s.Query,
			Title:  s.Title,
			Detail: s.Detail,
		}
	}

	return &inbiev1.SuggestSearchResponse{Suggestions: suggestions}, nil
}

func viewFromProto(view *inbiev1.View) (mail.View, error) {
	switch kind := view.GetKind().(type) {
	case *inbiev1.View_AllInboxes_:
		return mail.View{Role: new(domain.MailboxRoleInbox)}, nil
	case *inbiev1.View_Flagged_:
		return mail.View{Flagged: true}, nil
	case *inbiev1.View_MailboxRole:
		role, ok := mailboxRoleFromProto(kind.MailboxRole)
		if !ok {
			return mail.View{}, connect.NewError(connect.CodeInvalidArgument, "view mailbox role is required")
		}

		return mail.View{Role: &role}, nil
	default:
		return mail.View{}, connect.NewError(connect.CodeInvalidArgument, "view is required")
	}
}

func mailboxRoleFromProto(role inbiev1.MailboxRole) (domain.MailboxRole, bool) {
	switch role {
	case inbiev1.MailboxRole_MAILBOX_ROLE_INBOX:
		return domain.MailboxRoleInbox, true
	case inbiev1.MailboxRole_MAILBOX_ROLE_SENT:
		return domain.MailboxRoleSent, true
	case inbiev1.MailboxRole_MAILBOX_ROLE_DRAFTS:
		return domain.MailboxRoleDrafts, true
	case inbiev1.MailboxRole_MAILBOX_ROLE_ARCHIVE:
		return domain.MailboxRoleArchive, true
	case inbiev1.MailboxRole_MAILBOX_ROLE_TRASH:
		return domain.MailboxRoleTrash, true
	case inbiev1.MailboxRole_MAILBOX_ROLE_ALL:
		return domain.MailboxRoleAll, true
	default:
		return "", false
	}
}

func threadSummaryToProto(t domain.ThreadSummary) *inbiev1.ThreadSummary {
	participants := make([]*inbiev1.Address, len(t.Participants))
	for i, a := range t.Participants {
		participants[i] = addressToProto(a)
	}

	return &inbiev1.ThreadSummary{
		Id:             strconv.FormatInt(int64(t.ID), 10),
		AccountId:      strconv.FormatInt(int64(t.AccountID), 10),
		MessageId:      strconv.FormatInt(int64(t.MessageID), 10),
		Subject:        t.Subject,
		Snippet:        t.Snippet,
		ReceivedAt:     timestamppb.New(t.ReceivedAt),
		Participants:   participants,
		MessageCount:   countToProto(t.MessageCount),
		Unread:         t.Unread,
		Flagged:        t.Flagged,
		HasAttachments: t.HasAttachments,
	}
}

func messageToProto(m domain.ThreadMessage) *inbiev1.Message {
	msg := m.Message
	res := &inbiev1.Message{
		Id:             strconv.FormatInt(int64(msg.ID), 10),
		ThreadId:       strconv.FormatInt(int64(msg.ThreadID), 10),
		AccountId:      strconv.FormatInt(int64(msg.AccountID), 10),
		Subject:        msg.Subject,
		ReceivedAt:     timestamppb.New(msg.ReceivedAt),
		Unread:         !msg.Flags.Seen,
		Flagged:        msg.Flags.Flagged,
		HasAttachments: msg.HasAttachments,
	}

	if msg.SentAt != nil {
		res.SentAt = timestamppb.New(*msg.SentAt)
	}

	for _, a := range msg.Addresses {
		switch a.Kind {
		case domain.AddressKindFrom:
			res.From = append(res.From, addressToProto(a))
		case domain.AddressKindTo:
			res.To = append(res.To, addressToProto(a))
		case domain.AddressKindCc:
			res.Cc = append(res.Cc, addressToProto(a))
		case domain.AddressKindBcc:
			res.Bcc = append(res.Bcc, addressToProto(a))
		case domain.AddressKindDeliveredTo:
			res.DeliveredTo = addressToProto(a)
		}
	}

	if m.Body != nil {
		res.Body = &inbiev1.MessageBody{
			Text:        m.Body.Text,
			Quoted:      m.Body.Quoted,
			Attachments: m.Body.Attachments,
			Html:        m.Body.HTML,
		}
	}

	return res
}

func addressToProto(a domain.Address) *inbiev1.Address {
	return &inbiev1.Address{Email: a.Email, Name: a.Name}
}

func countToProto(n int) int32 {
	return int32(min(max(n, 0), math.MaxInt32))
}

func suggestionKindToProto(kind mail.SuggestionKind) inbiev1.SearchSuggestion_Kind {
	switch kind {
	case mail.SuggestionKindContact:
		return inbiev1.SearchSuggestion_KIND_CONTACT
	case mail.SuggestionKindSubject:
		return inbiev1.SearchSuggestion_KIND_SUBJECT
	case mail.SuggestionKindOperator:
		return inbiev1.SearchSuggestion_KIND_OPERATOR
	default:
		return inbiev1.SearchSuggestion_KIND_UNSPECIFIED
	}
}
