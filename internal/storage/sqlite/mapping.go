package sqlite

import (
	"strings"
	"time"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/gen"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqltype"
)

func accountFromRow(row gen.Account) domain.Account {
	return domain.Account{
		ID:           domain.AccountID(row.ID),
		Email:        row.Email,
		IMAPHost:     row.ImapHost,
		IMAPPort:     int(row.ImapPort),
		IMAPSecurity: domain.IMAPSecurity(row.ImapSecurity),
		Username:     row.Username,
		CreatedAt:    time.Time(row.CreatedAt),
		SMTPHost:     row.SmtpHost,
		SMTPPort:     int(row.SmtpPort),
		SMTPSecurity: domain.SMTPSecurity(row.SmtpSecurity),
		Signature:    row.Signature,
	}
}

func mailboxFromRow(row gen.Mailbox) domain.Mailbox {
	return domain.Mailbox{
		ID:              domain.MailboxID(row.ID),
		AccountID:       domain.AccountID(row.AccountID),
		Path:            row.Path,
		Delimiter:       row.Delimiter,
		Role:            (*domain.MailboxRole)(row.Role),
		UIDValidity:     row.UidValidity,
		UIDNext:         row.UidNext,
		HighestModSeq:   row.HighestModseq,
		OldestSyncedUID: row.OldestSyncedUid,
		SyncedAt:        (*time.Time)(row.SyncedAt),
	}
}

func threadFromRow(row gen.Thread) domain.Thread {
	return domain.Thread{
		ID:            domain.ThreadID(row.ID),
		AccountID:     domain.AccountID(row.AccountID),
		GmailThreadID: row.GmailThreadID,
	}
}

func messageFromRows(row gen.Message, addresses []gen.MessageAddressListByMessageRow, roles []string) domain.Message {
	message := domain.Message{
		ID:              domain.MessageID(row.Rowid),
		AccountID:       domain.AccountID(row.AccountID),
		ThreadID:        domain.ThreadID(row.ThreadID),
		GmailMessageID:  row.GmailMessageID,
		MessageIDHeader: row.MessageID,
		InReplyTo:       row.InReplyTo,
		References:      strings.Fields(row.ReferenceIds),
		Subject:         row.Subject,
		SentAt:          (*time.Time)(row.SentAt),
		ReceivedAt:      time.Time(row.ReceivedAt),
		Size:            row.Size,
		Flags:           domain.MessageFlags{Seen: row.Seen, Flagged: row.Flagged, Answered: row.Answered},
		HasAttachments:  row.HasAttachments,
	}

	for _, a := range addresses {
		message.Addresses = append(message.Addresses, domain.Address{
			Kind:  domain.AddressKind(a.Kind),
			Email: a.Email,
			Name:  a.Name,
		})
	}

	for _, role := range roles {
		message.LabelRoles = append(message.LabelRoles, domain.MailboxRole(role))
	}

	return message
}

func messageBodyFromRow(row gen.MessageBody, attachments []gen.MessageAttachment) domain.MessageBody {
	body := domain.MessageBody{
		MessageID: domain.MessageID(row.MessageRowid),
		Text:      row.Text,
		Quoted:    row.Quoted,
		HTML:      row.Html,
	}
	for _, a := range attachments {
		body.Attachments = append(body.Attachments, attachmentFromRow(a))
	}

	return body
}

func attachmentFromRow(row gen.MessageAttachment) domain.Attachment {
	return domain.Attachment{
		MessageID: domain.MessageID(row.MessageRowid),
		Part:      row.Part,
		Name:      row.Name,
		MIMEType:  row.MimeType,
		Size:      row.Size,
		ContentID: row.ContentID,
		Inline:    row.Inline,
	}
}

func mailboxUpdateParams(mailbox domain.Mailbox) gen.MailboxUpdateParams {
	return gen.MailboxUpdateParams{
		ID:              int64(mailbox.ID),
		Delimiter:       mailbox.Delimiter,
		Role:            (*string)(mailbox.Role),
		UidValidity:     mailbox.UIDValidity,
		UidNext:         mailbox.UIDNext,
		HighestModseq:   mailbox.HighestModSeq,
		OldestSyncedUid: mailbox.OldestSyncedUID,
		SyncedAt:        (*sqltype.Time)(mailbox.SyncedAt),
	}
}

// snippetRunes is the length of a snippet.
const snippetRunes = 200

func threadSummaryFromRows(row gen.MessageListByIDsWithSnippetRow, states []gen.MessageListStatesByThreadsRow) domain.ThreadSummary {
	summary := domain.ThreadSummary{
		ID:           domain.ThreadID(row.ThreadID),
		AccountID:    domain.AccountID(row.AccountID),
		MessageID:    domain.MessageID(row.Rowid),
		Subject:      row.Subject,
		Snippet:      snippetFromText(row.Snippet),
		ReceivedAt:   time.Time(row.ReceivedAt),
		Participants: []domain.Address{},
		MessageCount: len(states),
	}

	if i := newestReceivedState(states); i >= 0 {
		summary.Answered = states[i].Answered
		summary.DeliveredTo = states[i].DeliveredTo
	}

	seen := map[string]bool{}
	for _, state := range states {
		summary.Unread = summary.Unread || !state.Seen
		summary.Flagged = summary.Flagged || state.Flagged
		summary.HasAttachments = summary.HasAttachments || state.HasAttachments
		if state.FromEmail == "" || seen[state.FromEmail] {
			continue
		}

		seen[state.FromEmail] = true
		summary.Participants = append(summary.Participants, domain.Address{
			Kind:  domain.AddressKindFrom,
			Email: state.FromEmail,
			Name:  state.FromName,
		})
	}

	return summary
}

// newestReceivedState returns the index of the newest message that is not sent mail or a
// draft, the newest message when all are, or -1 for none. states are oldest first.
func newestReceivedState(states []gen.MessageListStatesByThreadsRow) int {
	for i := len(states) - 1; i >= 0; i-- {
		if states[i].Sent == 0 {
			return i
		}
	}

	return len(states) - 1
}

// snippetFromText folds the white space of text and cuts it to snippetRunes.
func snippetFromText(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if runes := []rune(text); len(runes) > snippetRunes {
		return string(runes[:snippetRunes])
	}

	return text
}

func threadMessagesFromRows(rows []gen.Message, addresses []gen.MessageAddress, bodies []gen.MessageBody, attachments []gen.MessageAttachment, roles []gen.MessageLabelRole) []domain.ThreadMessage {
	attachmentsByMessage := map[int64][]gen.MessageAttachment{}
	for _, a := range attachments {
		attachmentsByMessage[a.MessageRowid] = append(attachmentsByMessage[a.MessageRowid], a)
	}

	rolesByMessage := map[int64]domain.MessageRoles{}
	for _, r := range roles {
		rolesByMessage[r.MessageRowid] = append(rolesByMessage[r.MessageRowid], domain.MailboxRole(r.Role))
	}

	byMessage := map[int64][]gen.MessageAddressListByMessageRow{}
	for _, a := range addresses {
		byMessage[a.MessageRowid] = append(byMessage[a.MessageRowid], gen.MessageAddressListByMessageRow{
			Kind:     a.Kind,
			Position: a.Position,
			Email:    a.Email,
			Name:     a.Name,
		})
	}

	bodyByMessage := make(map[int64]gen.MessageBody, len(bodies))
	for _, b := range bodies {
		bodyByMessage[b.MessageRowid] = b
	}

	messages := make([]domain.ThreadMessage, 0, len(rows))
	for _, row := range rows {
		m := domain.ThreadMessage{Message: messageFromRows(row, byMessage[row.Rowid], nil), Roles: rolesByMessage[row.Rowid]}
		if b, ok := bodyByMessage[row.Rowid]; ok {
			body := messageBodyFromRow(b, attachmentsByMessage[row.Rowid])
			m.Body = &body
		}

		messages = append(messages, m)
	}

	return messages
}
