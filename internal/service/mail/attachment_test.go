package mail_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/tuanvumaihuynh/inbie/internal/domain"
	"github.com/tuanvumaihuynh/inbie/internal/service/mail"
)

type attachmentStore struct {
	fakeMessageStore

	attachments []domain.Attachment
}

func (s *attachmentStore) GetAttachment(_ context.Context, messageID domain.MessageID, part string) (domain.Attachment, error) {
	for _, a := range s.attachments {
		if a.MessageID == messageID && a.Part == part {
			return a, nil
		}
	}

	return domain.Attachment{}, domain.ErrAttachmentNotFound
}

func (s *attachmentStore) GetAttachmentByContentID(_ context.Context, messageID domain.MessageID, contentID string) (domain.Attachment, error) {
	for _, a := range s.attachments {
		if a.MessageID == messageID && a.ContentID != nil && *a.ContentID == contentID {
			return a, nil
		}
	}

	return domain.Attachment{}, domain.ErrAttachmentNotFound
}

func TestGetAttachment(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "2"), []byte("%PDF-1.4"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "1.2"), []byte("png"), 0o600))

	pdf := domain.Attachment{MessageID: 70, Part: "2", Name: "cv.pdf", MIMEType: "application/pdf", Size: 10}
	logo := domain.Attachment{MessageID: 70, Part: "1.2", Name: "logo.png", MIMEType: "image/png", Size: 3, ContentID: new("logo@x"), Inline: true}
	store := &attachmentStore{attachments: []domain.Attachment{pdf, logo}}
	syncService := &fakeSyncService{attachmentDir: dir}
	service := mail.New(discardLogger(), nil, store, nil, nil, nil, nil, nil, syncService)

	read := func(params mail.GetAttachmentParams) (mail.AttachmentFile, string) {
		t.Helper()

		file, err := service.GetAttachment(t.Context(), params)
		require.NoError(t, err)
		defer file.Data.Close()

		data, err := io.ReadAll(file.Data)
		require.NoError(t, err)

		return file, string(data)
	}

	file, data := read(mail.GetAttachmentParams{MessageID: 70, Part: new("2")})
	assert.Equal(t, pdf, file.Attachment)
	assert.Equal(t, int64(8), file.Size, "the size of the decoded file")
	assert.Equal(t, "%PDF-1.4", data)

	file, data = read(mail.GetAttachmentParams{MessageID: 70, ContentID: "logo@x"})
	assert.Equal(t, logo, file.Attachment)
	assert.Equal(t, "png", data)

	_, err := service.GetAttachment(t.Context(), mail.GetAttachmentParams{MessageID: 70, Part: new("9")})
	require.ErrorIs(t, err, mail.ErrAttachmentNotFound)

	_, err = service.GetAttachment(t.Context(), mail.GetAttachmentParams{MessageID: 71, ContentID: "logo@x"})
	require.ErrorIs(t, err, mail.ErrAttachmentNotFound)

	syncService.openErr = domain.ErrAttachmentNotOnServer
	_, err = service.GetAttachment(t.Context(), mail.GetAttachmentParams{MessageID: 70, Part: new("2")})
	require.ErrorIs(t, err, mail.ErrAttachmentNotOnServer)

	syncService.openErr = domain.ErrMessageNotFound
	_, err = service.GetAttachment(t.Context(), mail.GetAttachmentParams{MessageID: 70, Part: new("2")})
	require.ErrorIs(t, err, mail.ErrAttachmentNotFound)
}
