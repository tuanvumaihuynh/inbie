package mail

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// The errors GetAttachment returns to clients.
var (
	ErrAttachmentNotFound    = apperr.NotFound("attachment not found")
	ErrAttachmentNotOnServer = apperr.Unavailable("the message is not on the server yet; try again once it syncs")
)

// GetAttachmentParams names an attachment of a message: by its part number, or, when
// Part is nil, by the Content-ID a cid: URL names.
type GetAttachmentParams struct {
	MessageID domain.MessageID
	Part      *string
	ContentID string
}

// AttachmentFile is an attachment's decoded bytes, Size of them. The caller closes
// Data.
type AttachmentFile struct {
	Attachment domain.Attachment
	Size       int64
	Data       io.ReadCloser
}

// GetAttachment opens an attachment's decoded bytes. A part not downloaded yet is
// fetched from the server first.
func (s *Service) GetAttachment(ctx context.Context, params GetAttachmentParams) (AttachmentFile, error) {
	var (
		attachment domain.Attachment
		err        error
	)
	if params.Part != nil {
		attachment, err = s.messageStore.GetAttachment(ctx, params.MessageID, *params.Part)
	} else {
		attachment, err = s.messageStore.GetAttachmentByContentID(ctx, params.MessageID, params.ContentID)
	}
	if err != nil {
		if errors.Is(err, domain.ErrAttachmentNotFound) {
			return AttachmentFile{}, ErrAttachmentNotFound
		}

		return AttachmentFile{}, fmt.Errorf("get attachment: %w", err)
	}

	f, err := s.syncService.OpenAttachment(ctx, attachment)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrMessageNotFound):
			return AttachmentFile{}, ErrAttachmentNotFound
		case errors.Is(err, domain.ErrAttachmentNotOnServer):
			return AttachmentFile{}, ErrAttachmentNotOnServer
		}

		return AttachmentFile{}, fmt.Errorf("open attachment: %w", err)
	}

	info, err := f.Stat()
	if err != nil {
		return AttachmentFile{}, errors.Join(fmt.Errorf("stat attachment: %w", err), f.Close())
	}

	return AttachmentFile{Attachment: attachment, Size: info.Size(), Data: f}, nil
}
