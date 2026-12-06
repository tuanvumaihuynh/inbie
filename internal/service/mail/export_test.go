package mail

import "time"

// SetClock sets the time Send stamps on messages and the zone of the dates it quotes.
func (s *Service) SetClock(now func() time.Time, location *time.Location) {
	s.now = now
	s.location = location
}
