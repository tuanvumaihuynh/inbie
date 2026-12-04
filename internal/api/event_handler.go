package api

import (
	"context"
	"fmt"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
	"github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1/inbiev1connect"
)

type eventHandler struct {
	configService *config.Service
	stopped       <-chan struct{}
}

func (h eventHandler) StreamEvents(ctx context.Context, _ *inbiev1.StreamEventsRequest, stream inbiev1connect.EventServiceStreamEventsServerStream) error {
	loads, unsubscribe := h.configService.Subscribe()
	defer unsubscribe()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-h.stopped:
			return nil
		case loaded := <-loads:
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
		}
	}
}
