package account

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/tuanvumaihuynh/inbie/internal/apperr"
	"github.com/tuanvumaihuynh/inbie/internal/autoconfig"
	"github.com/tuanvumaihuynh/inbie/internal/domain"
)

// DiscoverServers finds the IMAP and SMTP servers of email.
func (s *Service) DiscoverServers(ctx context.Context, email string) (domain.MailServers, error) {
	email, err := checkEmail(email)
	if err != nil {
		return domain.MailServers{}, err
	}

	servers, err := s.serverFinder.FindServers(ctx, email)
	if err != nil {
		if errors.Is(err, autoconfig.ErrNotFound) {
			_, domainPart, _ := strings.Cut(email, "@")

			return domain.MailServers{}, apperr.NotFound(fmt.Sprintf("Inbie couldn't find the mail servers for %s. Enter them yourself.", domainPart))
		}

		if errors.Is(err, autoconfig.ErrMicrosoftOAuth) {
			return domain.MailServers{}, ErrMicrosoftOAuth
		}

		return domain.MailServers{}, fmt.Errorf("find servers: %w", err)
	}

	return servers, nil
}
