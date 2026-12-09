package api_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/tuanvumaihuynh/inbie/internal/api"
	"github.com/tuanvumaihuynh/inbie/internal/build"
	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/account"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
	"github.com/tuanvumaihuynh/inbie/internal/socket"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

const configFile = "# Work mail.\n" +
	"[spaces.work]\n" +
	"color = \"blue\" # team color\n" +
	"aliases = [\"a@x.com\"]\n"

type testCore struct {
	stop           func() error
	cancel         context.CancelFunc
	socketPath     string
	configPath     string
	configService  *config.Service
	accountService *memoryAccountService
	mailService    *memoryMailService
	syncService    api.SyncService
	client         *connect.Client
}

// memoryAccountService keeps accounts in memory and checks no login.
type memoryAccountService struct {
	api.AccountService

	mu       sync.Mutex
	accounts []domain.Account
}

func (s *memoryAccountService) ListAccounts(context.Context) ([]account.AccountWithStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	res := make([]account.AccountWithStatus, len(s.accounts))
	for i, a := range s.accounts {
		res[i] = account.AccountWithStatus{Account: a, Status: domain.AccountStatus{AccountID: a.ID, State: domain.SyncStateOK}}
	}

	return res, nil
}

func (s *memoryAccountService) AddAccount(_ context.Context, params account.AddAccountParams) (domain.Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	a := domain.Account{
		ID:           domain.AccountID(len(s.accounts) + 1),
		Email:        params.Email,
		IMAPHost:     params.IMAPHost,
		IMAPPort:     params.IMAPPort,
		IMAPSecurity: params.IMAPSecurity,
		Username:     params.Username,
		CreatedAt:    time.Date(2026, 12, 4, 9, 30, 0, 0, time.UTC),
	}
	s.accounts = append(s.accounts, a)

	return a, nil
}

func (s *memoryAccountService) UpdateAccountSignature(_ context.Context, params account.UpdateAccountSignatureParams) (account.AccountWithStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, a := range s.accounts {
		if a.ID == params.ID {
			s.accounts[i].Signature = params.Signature
			return account.AccountWithStatus{Account: s.accounts[i], Status: domain.AccountStatus{AccountID: a.ID, State: domain.SyncStateOK}}, nil
		}
	}

	return account.AccountWithStatus{}, account.ErrAccountNotFound
}

func (s *memoryAccountService) RemoveAccount(_ context.Context, id domain.AccountID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	for i, a := range s.accounts {
		if a.ID == id {
			s.accounts = slices.Delete(s.accounts, i, i+1)
			return nil
		}
	}

	return account.ErrAccountNotFound
}

// memoryMailService holds one thread, with ID 7, and suggests nothing.
type memoryMailService struct {
	api.MailService
}

func (memoryMailService) ListThreads(_ context.Context, params mail.ListThreadsParams) (mail.ListThreadsResult, error) {
	return mail.ListThreadsResult{
		Threads: []domain.ThreadSummary{{ID: 7, AccountID: 1, MessageID: 70, Subject: params.Query}},
	}, nil
}

func (memoryMailService) GetThread(_ context.Context, id domain.ThreadID) ([]domain.ThreadMessage, error) {
	if id != 7 {
		return nil, mail.ErrThreadNotFound
	}

	return []domain.ThreadMessage{{Message: domain.Message{ID: 70, ThreadID: 7, AccountID: 1}}}, nil
}

func (memoryMailService) SuggestSearch(context.Context, string) ([]mail.Suggestion, error) {
	return []mail.Suggestion{}, nil
}

func (memoryMailService) ListOutbox(context.Context) ([]domain.OutboxMessage, error) {
	return nil, nil
}

// attachmentData is the attachment memoryMailService serves, longer than one response.
var attachmentData = bytes.Repeat([]byte("0123456789abcdef"), 40_000)

func (memoryMailService) GetAttachment(_ context.Context, params mail.GetAttachmentParams) (mail.AttachmentFile, error) {
	if params.MessageID != 70 || (params.Part == nil && params.ContentID != "logo@x") || (params.Part != nil && *params.Part != "2") {
		return mail.AttachmentFile{}, mail.ErrAttachmentNotFound
	}

	return mail.AttachmentFile{
		Attachment: domain.Attachment{MessageID: 70, Part: "2", Name: "cv.pdf", MIMEType: "application/pdf", Size: 600_000},
		Size:       int64(len(attachmentData)),
		Data:       io.NopCloser(bytes.NewReader(attachmentData)),
	}, nil
}

// startCore serves the API on a socket, with a config service for a file holding data
// and a sync service that syncs nothing. The core stops when the test ends, and the test
// fails if it does not stop cleanly.
func startCore(t *testing.T, data string) testCore {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	return startCoreWithSync(t, data, inbiesync.New(syncConfig, logger, nil, nil, nil, nil, nil, nil, nil))
}

var syncConfig = inbiesync.Config{
	HeaderBatchSize: 10,
	PollInterval:    time.Minute,
	MinRetryDelay:   time.Minute,
	MaxRetryDelay:   time.Minute,
}

func startCoreWithSync(t *testing.T, data string, syncService api.SyncService) testCore {
	t.Helper()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	configPath := filepath.Join(t.TempDir(), "config.toml")
	require.NoError(t, os.WriteFile(configPath, []byte(data), 0o600))

	configService := config.New(configPath, logger)
	require.NoError(t, configService.Load(context.Background()))

	accountService := &memoryAccountService{}
	mailService := &memoryMailService{}

	socketPath := filepath.Join(shortTempDir(t), "inbie.sock")
	service := api.New(
		api.Config{SocketPath: socketPath},
		logger,
		configService,
		accountService,
		mailService,
		syncService,
	)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- service.Run(ctx)
	}()

	stop := sync.OnceValue(func() error {
		service.Stop()
		return <-done
	})
	t.Cleanup(func() {
		cancel()
		require.NoError(t, stop())
	})

	transport := connecthttp.NewTransport(socket.NewHTTPClient(socketPath), socket.BaseURL)
	client := connect.NewClient(transport)

	core := inbiev1connect.NewCoreServiceClient(client)
	require.Eventually(t, func() bool {
		_, err := core.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
		return err == nil
	}, 2*time.Second, 10*time.Millisecond)

	return testCore{
		stop:           stop,
		cancel:         cancel,
		socketPath:     socketPath,
		configPath:     configPath,
		configService:  configService,
		accountService: accountService,
		mailService:    mailService,
		syncService:    syncService,
		client:         client,
	}
}

func TestServiceAnswersGetVersionOverSocket(t *testing.T) {
	core := startCore(t, "")
	client := inbiev1connect.NewCoreServiceClient(core.client)

	res, err := client.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
	require.NoError(t, err)
	require.Equal(t, build.Get().Version, res.GetVersion())
	require.Equal(t, build.Get().GoVersion, res.GetGoVersion())
}

func TestRunRefusesASecondCoreOnTheSocket(t *testing.T) {
	core := startCore(t, "")
	second := api.New(
		api.Config{SocketPath: core.socketPath},
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		core.configService,
		core.accountService,
		core.mailService,
		core.syncService,
	)

	// A second core that got the socket would serve until this ends.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	err := second.Run(ctx)
	require.ErrorIs(t, err, socket.ErrInUse)

	client := inbiev1connect.NewCoreServiceClient(core.client)
	_, err = client.GetVersion(context.Background(), &inbiev1.GetVersionRequest{})
	require.NoError(t, err)
}

func TestGetConfig(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	res, err := client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Equal(t, core.configPath, res.GetPath())
	require.Empty(t, res.GetProblems())
	require.Len(t, res.GetConfig().GetSpaces(), 1)
	require.Equal(t, "work", res.GetConfig().GetSpaces()[0].GetId())
	require.Equal(t, "blue", res.GetConfig().GetSpaces()[0].GetColor())
	require.Equal(t, []string{"a@x.com"}, res.GetConfig().GetSpaces()[0].GetAliases())

	require.NoError(t, os.WriteFile(core.configPath, []byte("[spaces.work]\ncolor = \n"), 0o600))
	require.NoError(t, core.configService.Load(context.Background()))

	res, err = client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Len(t, res.GetConfig().GetSpaces(), 1)
	require.Len(t, res.GetProblems(), 1)
	require.Equal(t, inbiev1.Problem_SEVERITY_ERROR, res.GetProblems()[0].GetSeverity())
	require.Equal(t, int32(2), res.GetProblems()[0].GetLine())
	require.NotEmpty(t, res.GetProblems()[0].GetMessage())
}

func TestPutSpaceKeepsComments(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "work", Color: "green", Aliases: []string{"a@x.com"}},
	})
	require.NoError(t, err)

	_, err = client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "home", Color: "teal", Symbol: "house", Aliases: []string{"b@x.com"}},
	})
	require.NoError(t, err)

	data, err := os.ReadFile(core.configPath)
	require.NoError(t, err)
	require.Equal(t, "# Work mail.\n"+
		"[spaces.work]\n"+
		"color = \"green\" # team color\n"+
		"aliases = [\"a@x.com\"]\n"+
		"\n"+
		"[spaces.home]\n"+
		"color = \"teal\"\n"+
		"symbol = \"house\"\n"+
		"aliases = [\"b@x.com\"]\n", string(data))
}

func TestPutSpaceRejectsAnInvalidSpace(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "work", Color: "mauve", Aliases: []string{"a@x.com"}},
	})
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.ErrorContains(t, err, "color must be one of")

	data, err := os.ReadFile(core.configPath)
	require.NoError(t, err)
	require.Equal(t, configFile, string(data))
}

func TestDeleteSpaceNotFound(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.DeleteSpace(context.Background(), &inbiev1.DeleteSpaceRequest{Id: "home"})
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	require.ErrorContains(t, err, `space "home" not found`)
}

func TestNestedSpacesOverTheAPI(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "dev", Color: "green", Aliases: []string{"dev@x.com"}, ParentId: "work"},
	})
	require.NoError(t, err)

	res, err := client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Equal(t, "dev", res.GetConfig().GetSpaces()[0].GetId())
	require.Equal(t, "work", res.GetConfig().GetSpaces()[0].GetParentId())

	_, err = client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "ops", Color: "red", Aliases: []string{"ops@x.com"}, ParentId: "dev"},
	})
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.ErrorContains(t, err, `space "dev" is inside another space`)

	_, err = client.DeleteSpace(context.Background(), &inbiev1.DeleteSpaceRequest{Id: "work", Inner: inbiev1.DeleteSpaceRequest_INNER_DELETE})
	require.NoError(t, err)

	res, err = client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)
	require.Empty(t, res.GetConfig().GetSpaces())
}

func TestDeletingTheLastInnerSpaceKeepsAnEmptyOuterSpace(t *testing.T) {
	core := startCore(t, configFile)
	client := inbiev1connect.NewConfigServiceClient(core.client)

	_, err := client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "runcoil", Color: "blue"},
	})
	require.NoError(t, err)

	_, err = client.PutSpace(context.Background(), &inbiev1.PutSpaceRequest{
		Space: &inbiev1.Space{Id: "dev", Color: "green", Aliases: []string{"dev@runcoil.com"}, ParentId: "runcoil"},
	})
	require.NoError(t, err)

	_, err = client.DeleteSpace(context.Background(), &inbiev1.DeleteSpaceRequest{Id: "dev"})
	require.NoError(t, err)

	res, err := client.GetConfig(context.Background(), &inbiev1.GetConfigRequest{})
	require.NoError(t, err)

	var ids []string
	for _, space := range res.GetConfig().GetSpaces() {
		ids = append(ids, space.GetId())
	}
	require.Contains(t, ids, "runcoil")
	require.NotContains(t, ids, "dev")
}

// receiveStart reads the events a stream starts with, the config and then the outbox, and
// returns the config.
func receiveStart(t *testing.T, stream inbiev1connect.EventServiceStreamEventsClientStream) *inbiev1.StreamEventsResponse {
	t.Helper()

	config, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, config.GetConfigLoaded(), "the config comes first")

	outbox, err := stream.Receive()
	require.NoError(t, err)
	require.NotNil(t, outbox.GetOutboxChanged(), "the outbox comes next")

	return config
}

func TestStreamEventsSendsTheConfigThenEachLoad(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)
	configs := inbiev1connect.NewConfigServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	res := receiveStart(t, stream)
	require.Equal(t, core.configPath, res.GetConfigLoaded().GetPath())
	require.Len(t, res.GetConfigLoaded().GetConfig().GetSpaces(), 1)

	_, err = configs.PutSplit(context.Background(), &inbiev1.PutSplitRequest{
		Split: &inbiev1.Split{Id: "feeds", From: []string{"*@substack.com"}},
	})
	require.NoError(t, err)

	res, err = stream.Receive()
	require.NoError(t, err)
	require.Len(t, res.GetConfigLoaded().GetConfig().GetSplits(), 1)
	require.Equal(t, "feeds", res.GetConfigLoaded().GetConfig().GetSplits()[0].GetId())
	require.Empty(t, res.GetConfigLoaded().GetProblems())
}

// syncAccounts lists one account whose password is missing, so its sync fails to
// connect.
type syncAccounts struct {
	inbiesync.AccountStore
}

func (syncAccounts) ListAccounts(context.Context) ([]domain.Account, error) {
	return []domain.Account{{ID: 7, Email: "ana@stint.dev"}}, nil
}

type syncMessages struct {
	inbiesync.MessageStore
}

func (syncMessages) GetMessageBodiesSize(context.Context) (int64, error) {
	return 0, nil
}

func (syncMessages) CountMessagesWithoutBody(context.Context, domain.AccountID) (int64, error) {
	return 0, nil
}

func (syncMessages) ListMessagesWithoutBody(context.Context, domain.MissingBodyFilter) ([]domain.Location, error) {
	return nil, nil
}

// syncOutbox holds no messages.
type syncOutbox struct {
	inbiesync.OutboxStore
}

func (syncOutbox) FailInterruptedSends(context.Context) (bool, error) {
	return false, nil
}

func (syncOutbox) ClaimDueOutboxMessage(context.Context, domain.AccountID, time.Time) (domain.OutboxMessage, error) {
	return domain.OutboxMessage{}, domain.ErrOutboxMessageNotFound
}

func (syncOutbox) GetNextOutboxSendAt(context.Context, domain.AccountID) (time.Time, error) {
	return time.Time{}, domain.ErrOutboxMessageNotFound
}

type noPasswords struct{}

func (noPasswords) ReadPassword(string) (string, error) {
	return "", errors.New("keychain item not found")
}

func TestStreamEventsSendsSyncProgress(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	syncService := inbiesync.New(syncConfig, logger, syncAccounts{}, nil, syncMessages{}, syncOutbox{}, noPasswords{}, nil, nil)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- syncService.Run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	core := startCoreWithSync(t, configFile, syncService)
	events := inbiev1connect.NewEventServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	for {
		res, err := stream.Receive()
		require.NoError(t, err)

		progress := res.GetSyncProgress()
		if progress == nil || progress.GetError() == "" {
			continue
		}

		require.Equal(t, "7", progress.GetAccountId())
		require.Equal(t, inbiev1.SyncProgress_PHASE_CONNECTING, progress.GetPhase())
		require.Contains(t, progress.GetError(), "keychain item not found")

		return
	}
}

func TestStopEndsOpenStreams(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	receiveStart(t, stream)

	start := time.Now()
	require.NoError(t, core.stop())
	require.Less(t, time.Since(start), time.Second)

	_, err = stream.Receive()
	require.ErrorIs(t, err, io.EOF)
}

func TestCancelEndsOpenStreams(t *testing.T) {
	core := startCore(t, configFile)
	events := inbiev1connect.NewEventServiceClient(core.client)

	stream, err := events.StreamEvents(context.Background(), &inbiev1.StreamEventsRequest{})
	require.NoError(t, err)
	defer stream.Close()

	receiveStart(t, stream)

	core.cancel()

	_, err = stream.Receive()
	require.ErrorIs(t, err, io.EOF)
}

func TestAccountServiceOverSocket(t *testing.T) {
	core := startCore(t, "")
	client := inbiev1connect.NewAccountServiceClient(core.client)

	added, err := client.AddAccount(context.Background(), &inbiev1.AddAccountRequest{
		Email:        "ana@stint.dev",
		ImapHost:     "mail.stint.dev",
		ImapPort:     993,
		ImapSecurity: inbiev1.ImapSecurity_IMAP_SECURITY_TLS,
		Username:     "ana",
		Password:     "s3cret",
	})
	require.NoError(t, err)
	require.Equal(t, "1", added.GetAccount().GetId())

	list, err := client.ListAccounts(context.Background(), &inbiev1.ListAccountsRequest{})
	require.NoError(t, err)
	require.Len(t, list.GetAccounts(), 1)
	require.Equal(t, "ana@stint.dev", list.GetAccounts()[0].GetEmail())

	_, err = client.RemoveAccount(context.Background(), &inbiev1.RemoveAccountRequest{Id: "1"})
	require.NoError(t, err)

	_, err = client.RemoveAccount(context.Background(), &inbiev1.RemoveAccountRequest{Id: "1"})
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	list, err = client.ListAccounts(context.Background(), &inbiev1.ListAccountsRequest{})
	require.NoError(t, err)
	require.Empty(t, list.GetAccounts())
}

// shortTempDir returns a folder under /tmp, because the default temp folder on macOS
// makes socket paths longer than the OS accepts.
func shortTempDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "inbie-")
	require.NoError(t, err)
	t.Cleanup(func() { os.RemoveAll(dir) })

	return dir
}

func TestMailServiceOverSocket(t *testing.T) {
	core := startCore(t, "")
	client := inbiev1connect.NewMailServiceClient(core.client)

	threads, err := client.ListThreads(context.Background(), &inbiev1.ListThreadsRequest{
		View:  &inbiev1.View{Kind: &inbiev1.View_AllInboxes_{AllInboxes: &inbiev1.View_AllInboxes{}}},
		Query: "invoice",
	})
	require.NoError(t, err)
	require.Len(t, threads.GetThreads(), 1)
	require.Equal(t, "7", threads.GetThreads()[0].GetId())
	require.Equal(t, "invoice", threads.GetThreads()[0].GetSubject())

	thread, err := client.GetThread(context.Background(), &inbiev1.GetThreadRequest{Id: "7"})
	require.NoError(t, err)
	require.Len(t, thread.GetMessages(), 1)

	_, err = client.GetThread(context.Background(), &inbiev1.GetThreadRequest{Id: "8"})
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	_, err = client.SuggestSearch(context.Background(), &inbiev1.SuggestSearchRequest{Query: "from:le"})
	require.NoError(t, err)
}

func TestGetAttachmentStreamsTheFile(t *testing.T) {
	core := startCore(t, "")
	client := inbiev1connect.NewMailServiceClient(core.client)

	for _, req := range []*inbiev1.GetAttachmentRequest{
		{MessageId: "70", Part: &inbiev1.GetAttachmentRequest_AttachmentId{AttachmentId: "2"}},
		{MessageId: "70", Part: &inbiev1.GetAttachmentRequest_ContentId{ContentId: "<logo@x>"}},
	} {
		stream, err := client.GetAttachment(t.Context(), req)
		require.NoError(t, err)

		var (
			first *inbiev1.Attachment
			data  []byte
			count int
		)
		for {
			res, err := stream.Receive()
			if errors.Is(err, io.EOF) {
				break
			}

			require.NoError(t, err)
			count++
			if count == 1 {
				first = res.GetAttachment()
				assert.Empty(t, res.GetData())

				continue
			}

			assert.Nil(t, res.GetAttachment())
			data = append(data, res.GetData()...)
		}
		require.NoError(t, stream.Close())

		assert.True(t, proto.Equal(&inbiev1.Attachment{Id: "2", Name: "cv.pdf", MimeType: "application/pdf", Size: int64(len(attachmentData))}, first), first)
		assert.Equal(t, attachmentData, data)
		assert.Greater(t, count, 2, "the data comes in several responses")
	}

	stream, err := client.GetAttachment(t.Context(), &inbiev1.GetAttachmentRequest{MessageId: "70", Part: &inbiev1.GetAttachmentRequest_AttachmentId{AttachmentId: "9"}})
	require.NoError(t, err)
	_, err = stream.Receive()
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	require.NoError(t, stream.Close())

	stream, err = client.GetAttachment(t.Context(), &inbiev1.GetAttachmentRequest{MessageId: "70"})
	require.NoError(t, err)
	_, err = stream.Receive()
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.NoError(t, stream.Close())
}
