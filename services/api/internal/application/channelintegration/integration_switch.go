package channelintegration

// WithIntegrationSwitch injects the marketplace integration switch used by
// background order polling and webhook processing.
func (s *Service) WithIntegrationSwitch(enabled func() bool) *Service {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.enabled = enabled
	return s
}

func (s *core) integrationEnabled() bool {
	s.mu.RLock()
	fn := s.enabled
	s.mu.RUnlock()
	return fn == nil || fn()
}
