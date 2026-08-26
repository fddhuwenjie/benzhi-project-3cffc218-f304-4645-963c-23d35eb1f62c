package journalrepo

func (s *Store) RequestCount(id string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.idem[id])
}
