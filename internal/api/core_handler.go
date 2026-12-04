package api

import (
	"context"

	"github.com/tuanvumaihuynh/inbie/internal/build"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type coreHandler struct{}

func (coreHandler) GetVersion(context.Context, *inbiev1.GetVersionRequest) (*inbiev1.GetVersionResponse, error) {
	info := build.Get()

	return &inbiev1.GetVersionResponse{
		Version:   info.Version,
		Commit:    info.Commit,
		BuildDate: info.BuildDate,
		GoVersion: info.GoVersion,
	}, nil
}
