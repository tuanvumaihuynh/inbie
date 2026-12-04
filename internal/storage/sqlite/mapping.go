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
	}
}

func mailboxFromRow(row gen.Mailbox) domain.Mailbox {
	return domain.Mailbox{
		ID:              domain.MailboxID(row.ID),
		AccountID:       domain.AccountID(row.AccountID),
		Path:            row.Path,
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

func messageBodyFromRow(row gen.MessageBody) domain.MessageBody {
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

func mailboxUpdateParams(mailbox domain.Mailbox) gen.MailboxUpdateParams {
	return gen.MailboxUpdateParams{
		ID:              int64(mailbox.ID),
		Role:            (*string)(mailbox.Role),
		UidValidity:     mailbox.UIDValidity,
		UidNext:         mailbox.UIDNext,
		HighestModseq:   mailbox.HighestModSeq,
		OldestSyncedUid: mailbox.OldestSyncedUID,
		SyncedAt:        (*sqltype.Time)(mailbox.SyncedAt),
	}
}
