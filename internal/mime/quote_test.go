package mime_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/tuanvumaihuynh/inbie/internal/mime"
)

func TestSplitQuoted(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		wantOwn    string
		wantQuoted string
	}{
		{
			name:    "no quote",
			text:    "Hello\n\nThanks,\nAna\n",
			wantOwn: "Hello\n\nThanks,\nAna",
		},
		{
			name:       "attribution and quote marks",
			text:       "Sure.\n\nOn Wed, Dec 3, 2026 at 9:41 AM Ana <ana@stint.dev> wrote:\n> Renew?\n>> Older\n> End\n",
			wantOwn:    "Sure.",
			wantQuoted: "On Wed, Dec 3, 2026 at 9:41 AM Ana <ana@stint.dev> wrote:\nRenew?\nOlder\nEnd",
		},
		{
			name:       "attribution wrapped over two lines with a blank line before the quote",
			text:       "Sure.\nOn Wed, Dec 3, 2026 at 9:41 AM Ana Example <\nana@stint.dev> wrote:\n\n> Renew?",
			wantOwn:    "Sure.",
			wantQuoted: "On Wed, Dec 3, 2026 at 9:41 AM Ana Example <\nana@stint.dev> wrote:\n\nRenew?",
		},
		{
			name:       "inline replies keep the own lines between quotes",
			text:       "> Question one?\nAnswer one.\n> Question two?\nAnswer two.",
			wantOwn:    "Answer one.\nAnswer two.",
			wantQuoted: "Question one?\nQuestion two?",
		},
		{
			name:       "a line that ends with wrote but no quote follows stays",
			text:       "She wrote:\nnothing",
			wantOwn:    "She wrote:\nnothing",
			wantQuoted: "",
		},
		{
			name:       "reply header quotes the rest",
			text:       "Paid.\n\nFrom: Ops <ops@stint.dev>\nSent: Wednesday, December 3, 2026\nTo: Ana\nSubject: Invoice\n\nPlease pay.",
			wantOwn:    "Paid.",
			wantQuoted: "From: Ops <ops@stint.dev>\nSent: Wednesday, December 3, 2026\nTo: Ana\nSubject: Invoice\n\nPlease pay.",
		},
		{
			name:       "forwarded message separator",
			text:       "FYI\n---------- Forwarded message ---------\nFrom: Lena\nHi",
			wantOwn:    "FYI",
			wantQuoted: "---------- Forwarded message ---------\nFrom: Lena\nHi",
		},
		{
			name:    "from without sent stays",
			text:    "From: the team\nWelcome!",
			wantOwn: "From: the team\nWelcome!",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			own, quoted := mime.SplitQuoted(tt.text)
			assert.Equal(t, tt.wantOwn, own)
			assert.Equal(t, tt.wantQuoted, quoted)
		})
	}
}
