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
		res.Accounts = append(res.Accounts, accountToProto(a.Account, a.Status))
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

	// The sync of a new account starts after it is saved.
	status := domain.AccountStatus{AccountID: res.ID, State: domain.SyncStateSyncing}

	return &inbiev1.AddAccountResponse{Account: accountToProto(res, status)}, nil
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

func (h accountHandler) DiscoverServers(ctx context.Context, req *inbiev1.DiscoverServersRequest) (*inbiev1.DiscoverServersResponse, error) {
	res, err := h.accountService.DiscoverServers(ctx, req.GetEmail())
	if err != nil {
		return nil, serviceError(ctx, h.logger, "discover servers", err)
	}

	return serversToProto(res), nil
}

func (h accountHandler) UpdateAccountPassword(ctx context.Context, req *inbiev1.UpdateAccountPasswordRequest) (*inbiev1.UpdateAccountPasswordResponse, error) {
	id, err := accountIDFromProto(req.GetId())
	if err != nil {
		return nil, err
	}

	res, err := h.accountService.UpdateAccountPassword(ctx, account.UpdateAccountPasswordParams{
		ID:       id,
		Password: req.GetPassword(),
	})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "update account password", err)
	}

	return &inbiev1.UpdateAccountPasswordResponse{Account: accountToProto(res.Account, res.Status)}, nil
}

func (h accountHandler) UpdateAccountSignature(ctx context.Context, req *inbiev1.UpdateAccountSignatureRequest) (*inbiev1.UpdateAccountSignatureResponse, error) {
	id, err := accountIDFromProto(req.GetId())
	if err != nil {
		return nil, err
	}

	res, err := h.accountService.UpdateAccountSignature(ctx, account.UpdateAccountSignatureParams{
		ID:        id,
		Signature: req.GetSignature(),
	})
	if err != nil {
		return nil, serviceError(ctx, h.logger, "update account signature", err)
	}

	return &inbiev1.UpdateAccountSignatureResponse{Account: accountToProto(res.Account, res.Status)}, nil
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

func accountToProto(a domain.Account, status domain.AccountStatus) *inbiev1.Account {
	return &inbiev1.Account{
		Id:            strconv.FormatInt(int64(a.ID), 10),
		Email:         a.Email,
		ImapHost:      a.IMAPHost,
		ImapPort:      portToProto(a.IMAPPort),
		ImapSecurity:  imapSecurityToProto(a.IMAPSecurity),
		Username:      a.Username,
		CreatedAt:     timestamppb.New(a.CreatedAt),
		SmtpHost:      a.SMTPHost,
		SmtpPort:      portToProto(a.SMTPPort),
		SmtpSecurity:  smtpSecurityToProto(a.SMTPSecurity),
		Status:        syncStates[status.State],
		StatusMessage: status.Message,
		Signature:     a.Signature,
	}
}

var syncStates = map[domain.SyncState]inbiev1.AccountStatus{
	domain.SyncStateSyncing:         inbiev1.AccountStatus_ACCOUNT_STATUS_SYNCING,
	domain.SyncStateOK:              inbiev1.AccountStatus_ACCOUNT_STATUS_OK,
	domain.SyncStateAuthFailed:      inbiev1.AccountStatus_ACCOUNT_STATUS_AUTH_FAILED,
	domain.SyncStateConnectionError: inbiev1.AccountStatus_ACCOUNT_STATUS_CONNECTION_ERROR,
	domain.SyncStatePaused:          inbiev1.AccountStatus_ACCOUNT_STATUS_PAUSED,
}

var providers = map[domain.Provider]inbiev1.DiscoverServersResponse_Provider{
	domain.ProviderGmail:  inbiev1.DiscoverServersResponse_PROVIDER_GMAIL,
	domain.ProviderICloud: inbiev1.DiscoverServersResponse_PROVIDER_ICLOUD,
	domain.ProviderOther:  inbiev1.DiscoverServersResponse_PROVIDER_OTHER,
}

var serverSources = map[domain.ServerSource]inbiev1.DiscoverServersResponse_Source{
	domain.ServerSourcePreset:     inbiev1.DiscoverServersResponse_SOURCE_PRESET,
	domain.ServerSourceAutoconfig: inbiev1.DiscoverServersResponse_SOURCE_AUTOCONFIG,
	domain.ServerSourceISPDB:      inbiev1.DiscoverServersResponse_SOURCE_ISPDB,
	domain.ServerSourceSRV:        inbiev1.DiscoverServersResponse_SOURCE_SRV,
	domain.ServerSourceMX:         inbiev1.DiscoverServersResponse_SOURCE_MX,
}

func serversToProto(s domain.MailServers) *inbiev1.DiscoverServersResponse {
	return &inbiev1.DiscoverServersResponse{
		ImapHost:     s.IMAPHost,
		ImapPort:     portToProto(s.IMAPPort),
		ImapSecurity: imapSecurityToProto(s.IMAPSecurity),
		SmtpHost:     s.SMTPHost,
		SmtpPort:     portToProto(s.SMTPPort),
		SmtpSecurity: smtpSecurityToProto(s.SMTPSecurity),
		Username:     s.Username,
		Provider:     providers[s.Provider],
		Source:       serverSources[s.Source],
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
