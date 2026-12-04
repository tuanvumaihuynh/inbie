package config

func SetBeforeReplace(s *Service, f func()) {
	s.beforeReplace = f
}
