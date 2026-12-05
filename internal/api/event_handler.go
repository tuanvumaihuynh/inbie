package api

import (
	"context"
	"fmt"
	"strconv"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type eventHandler struct {
	configService ConfigService
	syncService   SyncService
	stopped       <-chan struct{}
}

func (h eventHandler) StreamEvents(ctx context.Context, _ *inbiev1.StreamEventsRequest, stream inbiev1connect.EventServiceStreamEventsServerStream) error {
	loads := h.configService.Subscribe(ctx)
	syncEvents := h.syncService.Subscribe(ctx)

	for {
		select {
		case <-h.stopped:
			return nil
		case loaded, ok := <-loads:
			if !ok {
				return nil
			}

			err := stream.Send(&inbiev1.StreamEventsResponse{
				Event: &inbiev1.StreamEventsResponse_ConfigLoaded{
					ConfigLoaded: &inbiev1.ConfigLoaded{
						Path:     h.configService.Path(),
						Config:   configToProto(loaded.Config),
						Problems: problemsToProto(loaded.Problems),
					},
				},
			})
			if err != nil {
				return fmt.Errorf("send config loaded: %w", err)
			}
		case <-syncEvents.Ready():
			for _, res := range syncEventsToProto(syncEvents.Take()) {
				if err := stream.Send(res); err != nil {
					return fmt.Errorf("send sync event: %w", err)
				}
			}
		}
	}
}

func syncEventsToProto(events inbiesync.Events) []*inbiev1.StreamEventsResponse {
	var responses []*inbiev1.StreamEventsResponse
	for _, p := range events.Progress {
		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_SyncProgress{SyncProgress: progressToProto(p)},
		})
	}

	if len(events.Threads) > 0 {
		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_ThreadsChanged{ThreadsChanged: &inbiev1.ThreadsChanged{
				ThreadIds: threadIDsToProto(events.Threads),
			}},
		})
	}

	return responses
}

var phases = map[inbiesync.Phase]inbiev1.SyncProgress_Phase{
	inbiesync.PhaseConnecting: inbiev1.SyncProgress_PHASE_CONNECTING,
	inbiesync.PhaseHeaders:    inbiev1.SyncProgress_PHASE_HEADERS,
	inbiesync.PhaseBodies:     inbiev1.SyncProgress_PHASE_BODIES,
	inbiesync.PhaseIdle:       inbiev1.SyncProgress_PHASE_IDLE,
	inbiesync.PhasePaused:     inbiev1.SyncProgress_PHASE_PAUSED,
}

func progressToProto(p inbiesync.Progress) *inbiev1.SyncProgress {
	return &inbiev1.SyncProgress{
		AccountId: strconv.FormatInt(int64(p.AccountID), 10),
		Phase:     phases[p.Phase],
		Done:      p.Done,
		Total:     p.Total,
		Error:     p.Err,
	}
}

func threadIDsToProto(ids []domain.ThreadID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = strconv.FormatInt(int64(id), 10)
	}

	return out
}
