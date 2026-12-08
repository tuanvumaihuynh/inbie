package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"

	"github.com/tuanvumaihuynh/inbie/internal/config"
	inbiev1 "github.com/tuanvumaihuynh/inbie/proto/gen/go/inbie/v1"
)

type configHandler struct {
	logger        *slog.Logger
	configService ConfigService
}

func (h configHandler) GetConfig(context.Context, *inbiev1.GetConfigRequest) (*inbiev1.GetConfigResponse, error) {
	cfg, problems := h.configService.Current()

	return &inbiev1.GetConfigResponse{
		Path:     h.configService.Path(),
		Config:   configToProto(cfg),
		Problems: problemsToProto(problems),
	}, nil
}

func (h configHandler) PutSpace(ctx context.Context, req *inbiev1.PutSpaceRequest) (*inbiev1.PutSpaceResponse, error) {
	space := req.GetSpace()

	err := h.configService.PutSpace(ctx, config.Space{
		ID:      space.GetId(),
		Color:   space.GetColor(),
		Symbol:  space.GetSymbol(),
		Aliases: space.GetAliases(),
		Parent:  space.GetParentId(),
	})
	if err != nil {
		return nil, h.writeError(ctx, "space", space.GetId(), err)
	}

	return &inbiev1.PutSpaceResponse{}, nil
}

func (h configHandler) DeleteSpace(ctx context.Context, req *inbiev1.DeleteSpaceRequest) (*inbiev1.DeleteSpaceResponse, error) {
	err := h.configService.DeleteSpace(ctx, config.DeleteSpaceParams{
		ID:          req.GetId(),
		DeleteInner: req.GetInner() == inbiev1.DeleteSpaceRequest_INNER_DELETE,
	})
	if err != nil {
		return nil, h.writeError(ctx, "space", req.GetId(), err)
	}

	return &inbiev1.DeleteSpaceResponse{}, nil
}

func (h configHandler) PutSplit(ctx context.Context, req *inbiev1.PutSplitRequest) (*inbiev1.PutSplitResponse, error) {
	split := req.GetSplit()

	err := h.configService.PutSplit(ctx, config.Split{
		ID:   split.GetId(),
		From: split.GetFrom(),
	})
	if err != nil {
		return nil, h.writeError(ctx, "split", split.GetId(), err)
	}

	return &inbiev1.PutSplitResponse{}, nil
}

func (h configHandler) DeleteSplit(ctx context.Context, req *inbiev1.DeleteSplitRequest) (*inbiev1.DeleteSplitResponse, error) {
	if err := h.configService.DeleteSplit(ctx, req.GetId()); err != nil {
		return nil, h.writeError(ctx, "split", req.GetId(), err)
	}

	return &inbiev1.DeleteSplitResponse{}, nil
}

func (h configHandler) PutGrant(ctx context.Context, req *inbiev1.PutGrantRequest) (*inbiev1.PutGrantResponse, error) {
	grant := req.GetGrant()

	err := h.configService.PutGrant(ctx, config.Grant{
		ID:     grant.GetId(),
		Spaces: grant.GetSpaces(),
		OTP:    grant.GetOtp(),
	})
	if err != nil {
		return nil, h.writeError(ctx, "grant", grant.GetId(), err)
	}

	return &inbiev1.PutGrantResponse{}, nil
}

func (h configHandler) DeleteGrant(ctx context.Context, req *inbiev1.DeleteGrantRequest) (*inbiev1.DeleteGrantResponse, error) {
	if err := h.configService.DeleteGrant(ctx, req.GetId()); err != nil {
		return nil, h.writeError(ctx, "grant", req.GetId(), err)
	}

	return &inbiev1.DeleteGrantResponse{}, nil
}

// writeError turns an error from a config write into what the client sees. An unexpected
// error is logged here and reaches the client without its details.
func (h configHandler) writeError(ctx context.Context, kind, id string, err error) error {
	if invalidErr, ok := errors.AsType[*config.InvalidError](err); ok {
		return invalidError(invalidErr)
	}

	switch {
	case errors.Is(err, config.ErrTableNotFound):
		return connect.NewError(connect.CodeNotFound, fmt.Sprintf("%s %q not found", kind, id))
	case errors.Is(err, config.ErrNotEditable):
		return connect.NewError(connect.CodeFailedPrecondition, err.Error())
	case errors.Is(err, config.ErrFileChanged):
		return connect.NewError(connect.CodeAborted, err.Error())
	case errors.Is(err, context.Canceled):
		return connect.NewError(connect.CodeCanceled, err.Error())
	case errors.Is(err, context.DeadlineExceeded):
		return connect.NewError(connect.CodeDeadlineExceeded, err.Error())
	}

	h.logger.ErrorContext(ctx, "write config failed",
		slog.String("kind", kind),
		slog.String("id", id),
		slog.Any("error", err),
	)

	return connect.NewError(connect.CodeInternal, "write config failed")
}

// invalidError carries the first error's message alone, for the app to show as it is,
// and every problem with its place in the file as details.
func invalidError(err *config.InvalidError) error {
	res := connect.NewError(connect.CodeInvalidArgument, err.Message())
	for _, p := range problemsToProto(err.Problems) {
		if detail, detailErr := connectproto.NewErrorDetail(p); detailErr == nil {
			res = res.WithDetail(detail)
		}
	}

	return res
}

func configToProto(cfg config.Config) *inbiev1.Config {
	res := &inbiev1.Config{}

	for _, id := range slices.Sorted(maps.Keys(cfg.Spaces)) {
		space := cfg.Spaces[id]
		res.Spaces = append(res.Spaces, &inbiev1.Space{
			Id:       id,
			Color:    space.Color,
			Symbol:   space.Symbol,
			Aliases:  space.Aliases,
			ParentId: space.Parent,
		})
	}

	for _, id := range slices.Sorted(maps.Keys(cfg.Splits)) {
		res.Splits = append(res.Splits, &inbiev1.Split{
			Id:   id,
			From: cfg.Splits[id].From,
		})
	}

	for _, id := range slices.Sorted(maps.Keys(cfg.Grants)) {
		grant := cfg.Grants[id]
		res.Grants = append(res.Grants, &inbiev1.Grant{
			Id:     id,
			Spaces: grant.Spaces,
			Otp:    grant.OTP,
		})
	}

	return res
}

func problemsToProto(problems []config.Problem) []*inbiev1.Problem {
	res := make([]*inbiev1.Problem, 0, len(problems))
	for _, p := range problems {
		res = append(res, &inbiev1.Problem{
			Severity: severityToProto(p.Severity),
			Line:     positionToProto(p.Line),
			Column:   positionToProto(p.Column),
			Message:  p.Message,
		})
	}

	return res
}

func positionToProto(n int) int32 {
	if n < 0 || n > math.MaxInt32 {
		return 0
	}

	return int32(n)
}

func severityToProto(severity config.Severity) inbiev1.Problem_Severity {
	switch severity {
	case config.SeverityError:
		return inbiev1.Problem_SEVERITY_ERROR
	case config.SeverityWarning:
		return inbiev1.Problem_SEVERITY_WARNING
	default:
		return inbiev1.Problem_SEVERITY_UNSPECIFIED
	}
}
