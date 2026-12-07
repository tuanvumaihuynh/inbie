package mail

import (
	"context"
	"errors"
	"fmt"
	"io"
	stdmime "mime"
	"os"
	"path/filepath"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/mime"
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

// maxAttachmentsSize is how many bytes of attachments a message carries at most, which
// common servers accept.
const maxAttachmentsSize = 25 << 20

// OutgoingAttachment is a file a message or a draft carries: the file at Path, read
// when the message is written, or, when Path is empty, the attachment of a stored
// message at Part. An empty Name takes the file's or the attachment's name.
type OutgoingAttachment struct {
	Path      string
	Name      string
	MessageID *domain.MessageID
	Part      string
}

// readAttachments reads the files of attachments, up to maxAttachmentsSize in all.
func (s *Service) readAttachments(ctx context.Context, attachments []OutgoingAttachment) ([]mime.ComposeAttachment, error) {
	var (
		files []mime.ComposeAttachment
		total int64
	)
	for _, a := range attachments {
		var (
			file mime.ComposeAttachment
			err  error
		)
		switch {
		case a.Path != "":
			file, err = readFile(a, maxAttachmentsSize-total)
		case a.MessageID != nil && a.Part != "":
			file, err = s.readStoredAttachment(ctx, a, maxAttachmentsSize-total)
		default:
			err = ErrNoAttachmentSource
		}
		if err != nil {
			return nil, err
		}

		total += int64(len(file.Data))
		files = append(files, file)
	}

	return files, nil
}

// readFile reads the file at a.Path, which must be an absolute path to a regular file,
// or fails with ErrAttachmentsTooLarge when it has more than room bytes.
func readFile(a OutgoingAttachment, room int64) (mime.ComposeAttachment, error) {
	unreadable := apperr.Invalid(fmt.Sprintf("the file %q cannot be read", a.Path))
	if !filepath.IsAbs(a.Path) {
		return mime.ComposeAttachment{}, apperr.Invalid(fmt.Sprintf("the file path %q is not absolute", a.Path))
	}

	// Opening a pipe would wait for a writer, so only a regular file is opened.
	if info, err := os.Stat(a.Path); err != nil || !info.Mode().IsRegular() {
		return mime.ComposeAttachment{}, unreadable
	}

	f, err := os.Open(a.Path)
	if err != nil {
		return mime.ComposeAttachment{}, unreadable
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return mime.ComposeAttachment{}, unreadable
	}

	if info.Size() > room {
		return mime.ComposeAttachment{}, ErrAttachmentsTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(f, room+1))
	if err != nil {
		return mime.ComposeAttachment{}, unreadable
	}

	if int64(len(data)) > room {
		return mime.ComposeAttachment{}, ErrAttachmentsTooLarge
	}

	name := a.Name
	if name == "" {
		name = filepath.Base(a.Path)
	}

	return mime.ComposeAttachment{Name: name, MIMEType: mimeTypeOf(name), Data: data}, nil
}

// readStoredAttachment reads an attachment of a stored message through the attachment
// cache, or fails with ErrAttachmentsTooLarge when it has more than room bytes.
func (s *Service) readStoredAttachment(ctx context.Context, a OutgoingAttachment, room int64) (mime.ComposeAttachment, error) {
	file, err := s.GetAttachment(ctx, GetAttachmentParams{MessageID: *a.MessageID, Part: &a.Part})
	if err != nil {
		return mime.ComposeAttachment{}, err
	}
	defer file.Data.Close()

	if file.Size > room {
		return mime.ComposeAttachment{}, ErrAttachmentsTooLarge
	}

	data, err := io.ReadAll(io.LimitReader(file.Data, room+1))
	if err != nil {
		return mime.ComposeAttachment{}, fmt.Errorf("read attachment: %w", err)
	}

	if int64(len(data)) > room {
		return mime.ComposeAttachment{}, ErrAttachmentsTooLarge
	}

	name := a.Name
	if name == "" {
		name = file.Attachment.Name
	}

	if name == "" {
		name = "attachment"
	}

	mimeType := file.Attachment.MIMEType
	if mimeType == "" {
		mimeType = mimeTypeOf(name)
	}

	return mime.ComposeAttachment{Name: name, MIMEType: mimeType, Data: data}, nil
}

// mimeTypeOf returns the MIME type a file's extension names, or
// application/octet-stream.
func mimeTypeOf(name string) string {
	mediaType, _, err := stdmime.ParseMediaType(stdmime.TypeByExtension(filepath.Ext(name)))
	if err != nil {
		return "application/octet-stream"
	}

	return mediaType
}

// forwardedAttachments returns the files of the message with id that a forward carries:
// its attachments, but not the images its HTML shows.
func (s *Service) forwardedAttachments(ctx context.Context, id domain.MessageID) ([]OutgoingAttachment, error) {
	body, err := s.messageStore.GetMessageBody(ctx, id)
	if err != nil {
		if !errors.Is(err, domain.ErrMessageBodyNotFound) {
			return nil, fmt.Errorf("get message body: %w", err)
		}

		earlier, err := s.messageStore.GetMessageByID(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("get message: %w", err)
		}

		if earlier.HasAttachments {
			return nil, ErrForwardedNotFetched
		}

		return nil, nil
	}

	var out []OutgoingAttachment
	for _, a := range body.Attachments {
		if !a.Inline {
			out = append(out, OutgoingAttachment{Name: a.Name, MessageID: &id, Part: a.Part})
		}
	}

	return out, nil
}
