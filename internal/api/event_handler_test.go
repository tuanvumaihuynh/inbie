package api

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

func TestSyncEventsToProto(t *testing.T) {
	got := syncEventsToProto(inbiesync.Events{
		Progress: []inbiesync.Progress{
			{AccountID: 1, Phase: inbiesync.PhaseHeaders, Done: 300, Total: 1000},
			{AccountID: 2, Phase: inbiesync.PhasePaused, Err: "Gmail does not show Trash over IMAP."},
		},
		Statuses: []domain.AccountStatus{
			{AccountID: 1, State: domain.SyncStateOK},
			{AccountID: 2, State: domain.SyncStateAuthFailed, Message: "The mail server refused the username or password."},
		},
		Threads: []domain.ThreadID{4, 9},
	})

	want := []*inbiev1.StreamEventsResponse{
		{Event: &inbiev1.StreamEventsResponse_SyncProgress{SyncProgress: &inbiev1.SyncProgress{
			AccountId: "1", Phase: inbiev1.SyncProgress_PHASE_HEADERS, Done: 300, Total: 1000,
		}}},
		{Event: &inbiev1.StreamEventsResponse_SyncProgress{SyncProgress: &inbiev1.SyncProgress{
			AccountId: "2", Phase: inbiev1.SyncProgress_PHASE_PAUSED, Error: "Gmail does not show Trash over IMAP.",
		}}},
		{Event: &inbiev1.StreamEventsResponse_AccountStatusChanged{AccountStatusChanged: &inbiev1.AccountStatusChanged{
			AccountId: "1", Status: inbiev1.AccountStatus_ACCOUNT_STATUS_OK,
		}}},
		{Event: &inbiev1.StreamEventsResponse_AccountStatusChanged{AccountStatusChanged: &inbiev1.AccountStatusChanged{
			AccountId: "2", Status: inbiev1.AccountStatus_ACCOUNT_STATUS_AUTH_FAILED,
			StatusMessage: "The mail server refused the username or password.",
		}}},
		{Event: &inbiev1.StreamEventsResponse_ThreadsChanged{ThreadsChanged: &inbiev1.ThreadsChanged{
			ThreadIds: []string{"4", "9"},
		}}},
	}
	require.Len(t, got, len(want))
	for i := range want {
		require.True(t, proto.Equal(want[i], got[i]), "%d: %v", i, got[i])
	}

	require.Empty(t, syncEventsToProto(inbiesync.Events{}))
}
