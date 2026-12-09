package api

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	inbiesync "github.com/tuanvumaihuynh/inbie/internal/sync"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type eventHandler struct {
	logger        *slog.Logger
	configService ConfigService
	mailService   MailService
	syncService   SyncService
	stopped       <-chan struct{}
}

func (h eventHandler) StreamEvents(ctx context.Context, _ *inbiev1.StreamEventsRequest, stream inbiev1connect.EventServiceStreamEventsServerStream) error {
	loads := h.configService.Subscribe(ctx)
	syncEvents := h.syncService.Subscribe(ctx)

	// The current config goes first, before the sync state.
	select {
	case <-h.stopped:
		return nil
	case loaded, ok := <-loads:
		if !ok {
			return nil
		}

		if err := h.sendConfig(stream, loaded); err != nil {
			return err
		}
	}

	for {
		select {
		case <-h.stopped:
			return nil
		case loaded, ok := <-loads:
			if !ok {
				return nil
			}

			if err := h.sendConfig(stream, loaded); err != nil {
				return err
			}
		case <-syncEvents.Ready():
			events := syncEvents.Take()
			responses := syncEventsToProto(events)
			if events.Outbox {
				outbox, err := h.mailService.ListOutbox(ctx)
				if err != nil {
					return serviceError(ctx, h.logger, "list outbox", err)
				}

				responses = append(responses, &inbiev1.StreamEventsResponse{
					Event: &inbiev1.StreamEventsResponse_OutboxChanged{OutboxChanged: outboxToProto(outbox)},
				})
			}

			for _, res := range responses {
				if err := stream.Send(res); err != nil {
					return fmt.Errorf("send sync event: %w", err)
				}
			}
		}
	}
}

func (h eventHandler) sendConfig(stream inbiev1connect.EventServiceStreamEventsServerStream, loaded config.Loaded) error {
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

	return nil
}

func syncEventsToProto(events inbiesync.Events) []*inbiev1.StreamEventsResponse {
	var responses []*inbiev1.StreamEventsResponse
	for _, p := range events.Progress {
		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_SyncProgress{SyncProgress: progressToProto(p)},
		})
	}

	for _, st := range events.Statuses {
		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_AccountStatusChanged{AccountStatusChanged: &inbiev1.AccountStatusChanged{
				AccountId:     strconv.FormatInt(int64(st.AccountID), 10),
				Status:        syncStates[st.State],
				StatusMessage: st.Message,
			}},
		})
	}

	if len(events.Threads) > 0 {
		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_ThreadsChanged{ThreadsChanged: &inbiev1.ThreadsChanged{
				ThreadIds: threadIDsToProto(events.Threads),
			}},
		})
	}

	if len(events.Arrivals) > 0 {
		arrived := &inbiev1.MessagesArrived{Messages: make([]*inbiev1.ArrivedMessage, len(events.Arrivals))}
		for i, a := range events.Arrivals {
			arrived.Messages[i] = &inbiev1.ArrivedMessage{
				AccountId:   strconv.FormatInt(int64(a.AccountID), 10),
				ThreadId:    strconv.FormatInt(int64(a.ThreadID), 10),
				Subject:     a.Subject,
				FromName:    a.From.Name,
				FromEmail:   a.From.Email,
				DeliveredTo: a.DeliveredTo,
			}
		}

		responses = append(responses, &inbiev1.StreamEventsResponse{
			Event: &inbiev1.StreamEventsResponse_MessagesArrived{MessagesArrived: arrived},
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

func outboxToProto(messages []domain.OutboxMessage) *inbiev1.OutboxChanged {
	res := &inbiev1.OutboxChanged{Messages: make([]*inbiev1.OutboxMessage, len(messages))}
	for i, m := range messages {
		res.Messages[i] = outboxMessageToProto(m)
	}

	return res
}
