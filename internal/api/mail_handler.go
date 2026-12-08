package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type mailHandler struct {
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

func (h mailHandler) GetUnreadCounts(ctx context.Context, _ *inbiev1.GetUnreadCountsRequest) (*inbiev1.GetUnreadCountsResponse, error) {
	res, err := h.mailService.GetUnreadCounts(ctx)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "get unread counts", err)
	}

	counts := &inbiev1.GetUnreadCountsResponse{
		AllInboxes: countToProto(res.AllInboxes),
		Flagged:    countToProto(res.Flagged),
	}
	for _, role := range slices.Sorted(maps.Keys(res.Mailboxes)) {
		counts.Mailboxes = append(counts.Mailboxes, &inbiev1.MailboxCount{
			Role:   mailboxRoleToProto(&role),
			Unread: countToProto(res.Mailboxes[role]),
		})
	}

	for _, id := range slices.Sorted(maps.Keys(res.Spaces)) {
		counts.Spaces = append(counts.Spaces, &inbiev1.SpaceCount{
			SpaceId: id,
			Unread:  countToProto(res.Spaces[id]),
		})
	}

	return counts, nil
}

func (h mailHandler) ListReceivedAddresses(ctx context.Context, req *inbiev1.ListReceivedAddressesRequest) (*inbiev1.ListReceivedAddressesResponse, error) {
	res, err := h.mailService.ListReceivedAddresses(ctx, int(req.GetLimit()))
	if err != nil {
		return nil, serviceError(ctx, h.logger, "list received addresses", err)
	}

	addresses := make([]*inbiev1.ReceivedAddress, len(res))
	for i, a := range res {
		addresses[i] = &inbiev1.ReceivedAddress{
			Email:          a.Email,
			MessageCount:   countToProto(a.MessageCount),
			LastReceivedAt: timestamppb.New(a.LastReceivedAt),
			SpaceId:        a.SpaceID,
		}
	}

	return &inbiev1.ListReceivedAddressesResponse{Addresses: addresses}, nil
}

func (h mailHandler) SetSeen(ctx context.Context, req *inbiev1.SetSeenRequest) (*inbiev1.SetSeenResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.SetSeen(ctx, mail.SetSeenParams{ThreadIDs: ids, Seen: req.GetSeen()}); err != nil {
		return nil, serviceError(ctx, h.logger, "set seen", err)
	}

	return &inbiev1.SetSeenResponse{}, nil
}

func (h mailHandler) SetFlagged(ctx context.Context, req *inbiev1.SetFlaggedRequest) (*inbiev1.SetFlaggedResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.SetFlagged(ctx, mail.SetFlaggedParams{ThreadIDs: ids, Flagged: req.GetFlagged()}); err != nil {
		return nil, serviceError(ctx, h.logger, "set flagged", err)
	}

	return &inbiev1.SetFlaggedResponse{}, nil
}

func (h mailHandler) Archive(ctx context.Context, req *inbiev1.ArchiveRequest) (*inbiev1.ArchiveResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.Archive(ctx, ids)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "archive", err)
	}

	return &inbiev1.ArchiveResponse{Move: moveToProto(res)}, nil
}

func (h mailHandler) Delete(ctx context.Context, req *inbiev1.DeleteRequest) (*inbiev1.DeleteResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.Delete(ctx, ids)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "delete", err)
	}

	return &inbiev1.DeleteResponse{Move: moveToProto(res)}, nil
}

func (h mailHandler) Move(ctx context.Context, req *inbiev1.MoveRequest) (*inbiev1.MoveResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	mailboxID, err := idFromProto("mailbox", req.GetMailboxId())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.Move(ctx, mail.MoveParams{ThreadIDs: ids, MailboxID: domain.MailboxID(mailboxID)})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "move", err)
	}

	return &inbiev1.MoveResponse{Move: moveToProto(res)}, nil
}

func (h mailHandler) SetJunk(ctx context.Context, req *inbiev1.SetJunkRequest) (*inbiev1.SetJunkResponse, error) {
	ids, err := threadIDsFromProto(req.GetThreadIds())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.SetJunk(ctx, mail.SetJunkParams{ThreadIDs: ids, Junk: req.GetJunk()})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "set junk", err)
	}

	return &inbiev1.SetJunkResponse{Move: moveToProto(res)}, nil
}

func (h mailHandler) ListMailboxes(ctx context.Context, _ *inbiev1.ListMailboxesRequest) (*inbiev1.ListMailboxesResponse, error) {
	res, err := h.mailService.ListMailboxes(ctx)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "list mailboxes", err)
	}

	mailboxes := make([]*inbiev1.Mailbox, len(res))
	for i, mb := range res {
		mailboxes[i] = mailboxSummaryToProto(mb)
	}

	return &inbiev1.ListMailboxesResponse{Mailboxes: mailboxes}, nil
}

// attachmentChunkSize is how many bytes of an attachment one response carries.
const attachmentChunkSize = 256 << 10

func (h mailHandler) GetAttachment(ctx context.Context, req *inbiev1.GetAttachmentRequest, stream inbiev1connect.MailServiceGetAttachmentServerStream) error {
	messageID, err := messageIDFromProto(req.GetMessageId())
	if err != nil {
		return err
	}

	params := mail.GetAttachmentParams{MessageID: messageID}
	switch part := req.GetPart().(type) {
	case *inbiev1.GetAttachmentRequest_AttachmentId:
		params.Part = &part.AttachmentId
	case *inbiev1.GetAttachmentRequest_ContentId:
		params.ContentID = strings.Trim(part.ContentId, "<>")
	default:
		return connect.NewError(connect.CodeInvalidArgument, "attachment id or content id is required")
	}

	res, err := h.mailService.GetAttachment(ctx, params)
	if err != nil {
		return serviceError(ctx, h.logger, "get attachment", err)
	}
	defer res.Data.Close()

	attachment := attachmentToProto(res.Attachment)
	attachment.Size = res.Size
	if err := stream.Send(&inbiev1.GetAttachmentResponse{Attachment: attachment}); err != nil {
		return fmt.Errorf("send attachment: %w", err)
	}

	buf := make([]byte, attachmentChunkSize)
	for {
		n, err := io.ReadFull(res.Data, buf)
		if n > 0 {
			if sendErr := stream.Send(&inbiev1.GetAttachmentResponse{Data: buf[:n]}); sendErr != nil {
				return fmt.Errorf("send attachment data: %w", sendErr)
			}
		}

		switch {
		case err == nil:
		case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
			return nil
		default:
			return serviceError(ctx, h.logger, "get attachment", fmt.Errorf("read attachment: %w", err))
		}
	}
}

func (h mailHandler) Undo(ctx context.Context, req *inbiev1.UndoRequest) (*inbiev1.UndoResponse, error) {
	move, err := moveFromProto(req.GetMove())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.Undo(ctx, move); err != nil {
		return nil, serviceError(ctx, h.logger, "undo", err)
	}

	return &inbiev1.UndoResponse{}, nil
}

var sendKinds = map[inbiev1.SendRequest_Kind]mail.SendKind{
	inbiev1.SendRequest_KIND_NEW:     mail.SendKindNew,
	inbiev1.SendRequest_KIND_REPLY:   mail.SendKindReply,
	inbiev1.SendRequest_KIND_FORWARD: mail.SendKindForward,
}

func (h mailHandler) Send(ctx context.Context, req *inbiev1.SendRequest) (*inbiev1.SendResponse, error) {
	params := mail.SendParams{
		Kind:    sendKinds[req.GetKind()],
		From:    req.GetFrom(),
		To:      addressesFromProto(req.GetTo()),
		Cc:      addressesFromProto(req.GetCc()),
		Bcc:     addressesFromProto(req.GetBcc()),
		Subject: req.GetSubject(),
		Body:    req.GetBody(),
	}

	var err error
	params.MessageID, err = optionalMessageIDFromProto(req.GetMessageId())
	if err != nil {
		return nil, err
	}

	params.DraftID, err = optionalMessageIDFromProto(req.GetDraftId())
	if err != nil {
		return nil, err
	}

	params.Attachments, err = outgoingAttachmentsFromProto(req.GetAttachments())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.Send(ctx, params)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "send", err)
	}

	return &inbiev1.SendResponse{Message: outboxMessageToProto(res)}, nil
}

func (h mailHandler) CancelSend(ctx context.Context, req *inbiev1.CancelSendRequest) (*inbiev1.CancelSendResponse, error) {
	id, err := idFromProto("outbox message", req.GetId())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.CancelSend(ctx, domain.OutboxID(id)); err != nil {
		return nil, serviceError(ctx, h.logger, "cancel send", err)
	}

	return &inbiev1.CancelSendResponse{}, nil
}

func (h mailHandler) SaveDraft(ctx context.Context, req *inbiev1.SaveDraftRequest) (*inbiev1.SaveDraftResponse, error) {
	params := mail.SaveDraftParams{
		Kind:    sendKinds[req.GetKind()],
		From:    req.GetFrom(),
		To:      addressesFromProto(req.GetTo()),
		Cc:      addressesFromProto(req.GetCc()),
		Bcc:     addressesFromProto(req.GetBcc()),
		Subject: req.GetSubject(),
		Body:    req.GetBody(),
	}

	var err error
	params.DraftID, err = optionalMessageIDFromProto(req.GetDraftId())
	if err != nil {
		return nil, err
	}

	params.MessageID, err = optionalMessageIDFromProto(req.GetMessageId())
	if err != nil {
		return nil, err
	}

	params.Attachments, err = outgoingAttachmentsFromProto(req.GetAttachments())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.SaveDraft(ctx, params)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "save draft", err)
	}

	return &inbiev1.SaveDraftResponse{Draft: draftToProto(res)}, nil
}

func (h mailHandler) GetDraft(ctx context.Context, req *inbiev1.GetDraftRequest) (*inbiev1.GetDraftResponse, error) {
	id, err := messageIDFromProto(req.GetDraftId())
	if err != nil {
		return nil, err
	}

	res, err := h.mailService.GetDraft(ctx, id)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "get draft", err)
	}

	return &inbiev1.GetDraftResponse{Draft: draftToProto(res)}, nil
}

func (h mailHandler) DeleteDraft(ctx context.Context, req *inbiev1.DeleteDraftRequest) (*inbiev1.DeleteDraftResponse, error) {
	id, err := messageIDFromProto(req.GetDraftId())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.DeleteDraft(ctx, id); err != nil {
		return nil, serviceError(ctx, h.logger, "delete draft", err)
	}

	return &inbiev1.DeleteDraftResponse{}, nil
}

func (h mailHandler) AllowRemoteContent(ctx context.Context, req *inbiev1.AllowRemoteContentRequest) (*inbiev1.AllowRemoteContentResponse, error) {
	id, err := messageIDFromProto(req.GetMessageId())
	if err != nil {
		return nil, err
	}

	if err := h.mailService.AllowRemoteContent(ctx, id); err != nil {
		return nil, serviceError(ctx, h.logger, "allow remote content", err)
	}

	return &inbiev1.AllowRemoteContentResponse{}, nil
}

func (h mailHandler) TrustSender(ctx context.Context, req *inbiev1.TrustSenderRequest) (*inbiev1.TrustSenderResponse, error) {
	res, err := h.mailService.TrustSender(ctx, req.GetSender())
	if err != nil {
		return nil, serviceError(ctx, h.logger, "trust sender", err)
	}

	return &inbiev1.TrustSenderResponse{Sender: trustedSenderToProto(res)}, nil
}

func (h mailHandler) ListTrustedSenders(ctx context.Context, _ *inbiev1.ListTrustedSendersRequest) (*inbiev1.ListTrustedSendersResponse, error) {
	res, err := h.mailService.ListTrustedSenders(ctx)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "list trusted senders", err)
	}

	senders := make([]*inbiev1.TrustedSender, len(res))
	for i, sender := range res {
		senders[i] = trustedSenderToProto(sender)
	}

	return &inbiev1.ListTrustedSendersResponse{Senders: senders}, nil
}

func (h mailHandler) RemoveTrustedSender(ctx context.Context, req *inbiev1.RemoveTrustedSenderRequest) (*inbiev1.RemoveTrustedSenderResponse, error) {
	if err := h.mailService.RemoveTrustedSender(ctx, req.GetSender()); err != nil {
		return nil, serviceError(ctx, h.logger, "remove trusted sender", err)
	}

	return &inbiev1.RemoveTrustedSenderResponse{}, nil
}

func trustedSenderToProto(sender domain.TrustedSender) *inbiev1.TrustedSender {
	return &inbiev1.TrustedSender{Sender: sender.Sender, TrustedAt: timestamppb.New(sender.TrustedAt)}
}

// optionalMessageIDFromProto reads a message ID that may be empty, which is nil.
func optionalMessageIDFromProto(id string) (*domain.MessageID, error) {
	if id == "" {
		return nil, nil
	}

	n, err := messageIDFromProto(id)
	if err != nil {
		return nil, err
	}

	return &n, nil
}

func outgoingAttachmentsFromProto(attachments []*inbiev1.OutgoingAttachment) ([]mail.OutgoingAttachment, error) {
	var out []mail.OutgoingAttachment
	for _, a := range attachments {
		messageID, err := optionalMessageIDFromProto(a.GetMessageId())
		if err != nil {
			return nil, err
		}

		out = append(out, mail.OutgoingAttachment{
			Path:      a.GetPath(),
			Name:      strings.TrimSpace(a.GetName()),
			MessageID: messageID,
			Part:      a.GetAttachmentId(),
		})
	}

	return out, nil
}

var draftKindsToProto = map[domain.DraftKind]inbiev1.SendRequest_Kind{
	domain.DraftKindNew:     inbiev1.SendRequest_KIND_NEW,
	domain.DraftKindReply:   inbiev1.SendRequest_KIND_REPLY,
	domain.DraftKindForward: inbiev1.SendRequest_KIND_FORWARD,
}

func draftToProto(d mail.Draft) *inbiev1.Draft {
	res := &inbiev1.Draft{
		Id:        strconv.FormatInt(int64(d.Draft.ID), 10),
		AccountId: strconv.FormatInt(int64(d.Draft.AccountID), 10),
		Kind:      draftKindsToProto[d.Draft.Kind],
		From:      d.From,
		To:        addressesToProto(d.To),
		Cc:        addressesToProto(d.Cc),
		Bcc:       addressesToProto(d.Bcc),
		Subject:   d.Subject,
		Body:      d.Body,
		SavedAt:   timestamppb.New(d.SavedAt),
	}
	if d.Draft.Answers != nil {
		res.MessageId = strconv.FormatInt(int64(*d.Draft.Answers), 10)
	}

	for _, a := range d.Attachments {
		res.Attachments = append(res.Attachments, attachmentToProto(a))
	}

	return res
}

func addressesToProto(addresses []domain.Address) []*inbiev1.Address {
	out := make([]*inbiev1.Address, len(addresses))
	for i, a := range addresses {
		out[i] = addressToProto(a)
	}

	return out
}

func addressesFromProto(addresses []*inbiev1.Address) []domain.Address {
	out := make([]domain.Address, len(addresses))
	for i, a := range addresses {
		out[i] = domain.Address{Email: strings.TrimSpace(a.GetEmail()), Name: strings.TrimSpace(a.GetName())}
	}

	return out
}

func outboxMessageToProto(m domain.OutboxMessage) *inbiev1.OutboxMessage {
	to := make([]*inbiev1.Address, len(m.To))
	for i, a := range m.To {
		to[i] = addressToProto(a)
	}

	return &inbiev1.OutboxMessage{
		Id:        strconv.FormatInt(int64(m.ID), 10),
		AccountId: strconv.FormatInt(int64(m.AccountID), 10),
		To:        to,
		Subject:   m.Subject,
		SendAt:    timestamppb.New(m.SendAt),
		Error:     m.Error,
		Failed:    m.Failed,
	}
}

// messageIDFromProto reads a message ID; mail received before 1970 has a negative one.
func messageIDFromProto(id string) (domain.MessageID, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("message id %q is not a decimal integer", id))
	}

	return domain.MessageID(n), nil
}

func threadIDsFromProto(ids []string) ([]domain.ThreadID, error) {
	if len(ids) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "thread ids are required")
	}

	out := make([]domain.ThreadID, len(ids))
	for i, raw := range ids {
		id, err := idFromProto("thread", raw)
		if err != nil {
			return nil, err
		}

		out[i] = domain.ThreadID(id)
	}

	return out, nil
}

func moveToProto(move domain.Move) *inbiev1.Move {
	res := &inbiev1.Move{Messages: make([]*inbiev1.MovedMessage, len(move))}
	for i, m := range move {
		moved := &inbiev1.MovedMessage{
			MessageId: strconv.FormatInt(int64(m.MessageID), 10),
			Role:      mailboxRoleToProto(m.Role),
		}
		if m.MailboxID != nil {
			moved.MailboxId = strconv.FormatInt(int64(*m.MailboxID), 10)
		}

		if m.LabelID != nil {
			moved.LabelId = strconv.FormatInt(int64(*m.LabelID), 10)
		}

		res.Messages[i] = moved
	}

	return res
}

func moveFromProto(move *inbiev1.Move) (domain.Move, error) {
	out := make(domain.Move, 0, len(move.GetMessages()))
	for _, m := range move.GetMessages() {
		id, err := messageIDFromProto(m.GetMessageId())
		if err != nil {
			return nil, err
		}

		moved := domain.MovedMessage{MessageID: id}
		if role, ok := mailboxRoleFromProto(m.GetRole()); ok {
			moved.Role = &role
		}

		if m.GetMailboxId() != "" {
			mailboxID, err := idFromProto("mailbox", m.GetMailboxId())
			if err != nil {
				return nil, err
			}

			moved.MailboxID = new(domain.MailboxID(mailboxID))
		}

		if m.GetLabelId() != "" {
			labelID, err := idFromProto("label", m.GetLabelId())
			if err != nil {
				return nil, err
			}

			moved.LabelID = new(domain.MailboxID(labelID))
		}

		out = append(out, moved)
	}

	return out, nil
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
	case *inbiev1.View_SpaceId:
		if kind.SpaceId == "" {
			return mail.View{}, connect.NewError(connect.CodeInvalidArgument, "view space id is required")
		}

		return mail.View{SpaceID: kind.SpaceId}, nil
	case *inbiev1.View_MailboxId:
		id, err := idFromProto("mailbox", kind.MailboxId)
		if err != nil {
			return mail.View{}, err
		}

		return mail.View{MailboxID: new(domain.MailboxID(id))}, nil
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
	case inbiev1.MailboxRole_MAILBOX_ROLE_JUNK:
		return domain.MailboxRoleJunk, true
	default:
		return "", false
	}
}

var mailboxRolesToProto = map[domain.MailboxRole]inbiev1.MailboxRole{
	domain.MailboxRoleInbox:   inbiev1.MailboxRole_MAILBOX_ROLE_INBOX,
	domain.MailboxRoleSent:    inbiev1.MailboxRole_MAILBOX_ROLE_SENT,
	domain.MailboxRoleDrafts:  inbiev1.MailboxRole_MAILBOX_ROLE_DRAFTS,
	domain.MailboxRoleArchive: inbiev1.MailboxRole_MAILBOX_ROLE_ARCHIVE,
	domain.MailboxRoleTrash:   inbiev1.MailboxRole_MAILBOX_ROLE_TRASH,
	domain.MailboxRoleAll:     inbiev1.MailboxRole_MAILBOX_ROLE_ALL,
	domain.MailboxRoleJunk:    inbiev1.MailboxRole_MAILBOX_ROLE_JUNK,
}

func mailboxRoleToProto(role *domain.MailboxRole) inbiev1.MailboxRole {
	if role == nil {
		return inbiev1.MailboxRole_MAILBOX_ROLE_UNSPECIFIED
	}

	return mailboxRolesToProto[*role]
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
		Answered:       t.Answered,
		DeliveredTo:    t.DeliveredTo,
	}
}

func messageToProto(m domain.ThreadMessage) *inbiev1.Message {
	msg := m.Message
	res := &inbiev1.Message{
		Id:                   strconv.FormatInt(int64(msg.ID), 10),
		ThreadId:             strconv.FormatInt(int64(msg.ThreadID), 10),
		AccountId:            strconv.FormatInt(int64(msg.AccountID), 10),
		Subject:              msg.Subject,
		ReceivedAt:           timestamppb.New(msg.ReceivedAt),
		Unread:               !msg.Flags.Seen,
		Flagged:              msg.Flags.Flagged,
		HasAttachments:       msg.HasAttachments,
		Answered:             msg.Flags.Answered,
		MailboxRole:          mailboxRoleToProto(m.Roles.Shown()),
		Trashed:              m.Roles.Trashed(),
		Junk:                 m.Roles.Junk(),
		RemoteContentAllowed: m.RemoteContentAllowed,
		SenderTrusted:        m.SenderTrusted,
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

	if len(res.From) > 0 {
		res.SenderTrustDomain = domain.SenderTrustDomain(res.From[0].GetEmail())
	}

	if m.Body != nil {
		res.Body = &inbiev1.MessageBody{
			Text:        m.Body.Text,
			Quoted:      m.Body.Quoted,
			Attachments: m.Body.AttachmentNames(),
			Html:        m.Body.HTML,
		}

		for _, a := range m.Body.Attachments {
			res.Attachments = append(res.Attachments, attachmentToProto(a))
		}
	}

	return res
}

func attachmentToProto(a domain.Attachment) *inbiev1.Attachment {
	res := &inbiev1.Attachment{
		Id:       a.Part,
		Name:     a.Name,
		MimeType: a.MIMEType,
		Size:     a.Size,
		Inline:   a.Inline,
	}
	if a.ContentID != nil {
		res.ContentId = *a.ContentID
	}

	return res
}

func mailboxSummaryToProto(s domain.MailboxSummary) *inbiev1.Mailbox {
	res := &inbiev1.Mailbox{
		Id:          strconv.FormatInt(int64(s.Mailbox.ID), 10),
		AccountId:   strconv.FormatInt(int64(s.Mailbox.AccountID), 10),
		Name:        s.Mailbox.Name(),
		Path:        s.Mailbox.Path,
		Role:        mailboxRoleToProto(s.Mailbox.Role),
		UnreadCount: countToProto(s.Unread),
		TotalCount:  countToProto(s.Threads),
	}
	if s.ParentID != nil {
		res.ParentId = strconv.FormatInt(int64(*s.ParentID), 10)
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
