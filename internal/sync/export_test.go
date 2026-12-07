package sync

import "time"

// SetDraftUploadDelay sets how long a draft waits after its last save before it goes to
// the server.
func (s *Service) SetDraftUploadDelay(d time.Duration) {
	s.draftUploadDelay = d
}
