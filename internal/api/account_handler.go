package api

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strconv"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type accountHandler struct {
	logger         *slog.Logger
	accountService AccountService
}

func (h accountHandler) ListAccounts(ctx context.Context, _ *inbiev1.ListAccountsRequest) (*inbiev1.ListAccountsResponse, error) {
	accounts, err := h.accountService.ListAccounts(ctx)
	if err != nil {
		return nil, serviceError(ctx, h.logger, "list accounts", err)
	}

	res := &inbiev1.ListAccountsResponse{Accounts: make([]*inbiev1.Account, 0, len(accounts))}
	for _, a := range accounts {
		res.Accounts = append(res.Accounts, accountToProto(a))
	}

	return res, nil
}

func (h accountHandler) AddAccount(ctx context.Context, req *inbiev1.AddAccountRequest) (*inbiev1.AddAccountResponse, error) {
	res, err := h.accountService.AddAccount(ctx, account.AddAccountParams{
		Email:        req.GetEmail(),
		IMAPHost:     req.GetImapHost(),
		IMAPPort:     int(req.GetImapPort()),
		IMAPSecurity: imapSecurityFromProto(req.GetImapSecurity()),
		Username:     req.GetUsername(),
		Password:     req.GetPassword(),
		SMTPHost:     req.GetSmtpHost(),
		SMTPPort:     int(req.GetSmtpPort()),
		SMTPSecurity: smtpSecurityFromProto(req.GetSmtpSecurity()),
	})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "add account", err)
	}

	return &inbiev1.AddAccountResponse{Account: accountToProto(res)}, nil
}

func (h accountHandler) RemoveAccount(ctx context.Context, req *inbiev1.RemoveAccountRequest) (*inbiev1.RemoveAccountResponse, error) {
	id, err := accountIDFromProto(req.GetId())
	if err != nil {
		return nil, err
	}

	if err := h.accountService.RemoveAccount(ctx, id); err != nil {
		return nil, serviceError(ctx, h.logger, "remove account", err)
	}

	return &inbiev1.RemoveAccountResponse{}, nil
}

func accountIDFromProto(id string) (domain.AccountID, error) {
	n, err := idFromProto("account", id)

	return domain.AccountID(n), err
}

// idFromProto reads the ID of a kind of record, a positive decimal integer.
func idFromProto(kind, id string) (int64, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return 0, connect.NewError(connect.CodeInvalidArgument, fmt.Sprintf("%s id %q is not a positive decimal integer", kind, id))
	}

	return n, nil
}

func accountToProto(a domain.Account) *inbiev1.Account {
	return &inbiev1.Account{
		Id:           strconv.FormatInt(int64(a.ID), 10),
		Email:        a.Email,
		ImapHost:     a.IMAPHost,
		ImapPort:     portToProto(a.IMAPPort),
		ImapSecurity: imapSecurityToProto(a.IMAPSecurity),
		Username:     a.Username,
		CreatedAt:    timestamppb.New(a.CreatedAt),
		SmtpHost:     a.SMTPHost,
		SmtpPort:     portToProto(a.SMTPPort),
		SmtpSecurity: smtpSecurityToProto(a.SMTPSecurity),
	}
}

func portToProto(port int) int32 {
	if port < 0 || port > math.MaxInt32 {
		return 0
	}

	return int32(port)
}

func imapSecurityToProto(security domain.IMAPSecurity) inbiev1.ImapSecurity {
	switch security {
	case domain.IMAPSecurityTLS:
		return inbiev1.ImapSecurity_IMAP_SECURITY_TLS
	case domain.IMAPSecuritySTARTTLS:
		return inbiev1.ImapSecurity_IMAP_SECURITY_STARTTLS
	default:
		return inbiev1.ImapSecurity_IMAP_SECURITY_UNSPECIFIED
	}
}

func imapSecurityFromProto(security inbiev1.ImapSecurity) domain.IMAPSecurity {
	switch security {
	case inbiev1.ImapSecurity_IMAP_SECURITY_TLS:
		return domain.IMAPSecurityTLS
	case inbiev1.ImapSecurity_IMAP_SECURITY_STARTTLS:
		return domain.IMAPSecuritySTARTTLS
	default:
		return ""
	}
}

func smtpSecurityToProto(security domain.SMTPSecurity) inbiev1.SmtpSecurity {
	switch security {
	case domain.SMTPSecurityTLS:
		return inbiev1.SmtpSecurity_SMTP_SECURITY_TLS
	case domain.SMTPSecuritySTARTTLS:
		return inbiev1.SmtpSecurity_SMTP_SECURITY_STARTTLS
	default:
		return inbiev1.SmtpSecurity_SMTP_SECURITY_UNSPECIFIED
	}
}

func smtpSecurityFromProto(security inbiev1.SmtpSecurity) domain.SMTPSecurity {
	switch security {
	case inbiev1.SmtpSecurity_SMTP_SECURITY_TLS:
		return domain.SMTPSecurityTLS
	case inbiev1.SmtpSecurity_SMTP_SECURITY_STARTTLS:
		return domain.SMTPSecuritySTARTTLS
	default:
		return ""
	}
}
