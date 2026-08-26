package journalrepo

func (s *Store) Healthy(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, bad := s.quarantined[id]
	return !bad && len(s.events[id]) > 0
}
