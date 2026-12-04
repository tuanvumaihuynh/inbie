package sqlite

import (
	"strings"
	"time"
	"uuid"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/storage/sqlite/sqlc"
)

func accountFromRow(row sqlc.Account) domain.Account {
	return domain.Account{
		ID:           uuid.UUID(row.ID),
		Email:        row.Email,
		IMAPHost:     row.ImapHost,
		IMAPPort:     int(row.ImapPort),
		IMAPSecurity: domain.IMAPSecurity(row.ImapSecurity),
		Username:     row.Username,
		CreatedAt:    time.Time(row.CreatedAt),
	}
}

func mailboxFromRow(row sqlc.Mailbox) domain.Mailbox {
	return domain.Mailbox{
		ID:              uuid.UUID(row.ID),
		AccountID:       uuid.UUID(row.AccountID),
		Path:            row.Path,
		Role:            (*domain.MailboxRole)(row.Role),
		UIDValidity:     row.UidValidity,
		UIDNext:         row.UidNext,
		HighestModSeq:   row.HighestModseq,
		OldestSyncedUID: row.OldestSyncedUid,
		SyncedAt:        (*time.Time)(row.SyncedAt),
	}
}

func threadFromRow(row sqlc.Thread) domain.Thread {
	return domain.Thread{
		ID:            uuid.UUID(row.ID),
		AccountID:     uuid.UUID(row.AccountID),
		GmailThreadID: row.GmailThreadID,
	}
}

func messageFromRows(row sqlc.Message, addresses []sqlc.MessageAddressListByMessageRow, roles []string) domain.Message {
	message := domain.Message{
		ID:              domain.MessageID(row.Rowid),
		AccountID:       uuid.UUID(row.AccountID),
		ThreadID:        uuid.UUID(row.ThreadID),
		GmailMessageID:  row.GmailMessageID,
		MessageIDHeader: row.MessageID,
		InReplyTo:       row.InReplyTo,
		References:      strings.Fields(row.ReferenceIds),
		Subject:         row.Subject,
		SentAt:          (*time.Time)(row.SentAt),
		ReceivedAt:      time.Time(row.ReceivedAt),
		Size:            row.Size,
		Flags:           domain.MessageFlags{Seen: row.Seen, Flagged: row.Flagged},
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

func messageBodyFromRow(row sqlc.MessageBody) domain.MessageBody {
	var attachments []string
	if row.Attachments != "" {
		attachments = strings.Split(row.Attachments, "\n")
	}

	return domain.MessageBody{
		MessageID:   domain.MessageID(row.MessageRowid),
		Text:        row.Text,
		Quoted:      row.Quoted,
		Attachments: attachments,
		HTML:        row.Html,
	}
}
