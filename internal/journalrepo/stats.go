package journalrepo

type Statistics struct {
	ActiveCases        int `json:"active_cases"`
	QuarantinedCases   int `json:"quarantined_cases"`
	Events             int `json:"events"`
	IdempotentRequests int `json:"idempotent_requests"`
}

func (s *Store) Statistics() Statistics {
	s.mu.RLock()
	defer s.mu.RUnlock()
	stats := Statistics{ActiveCases: len(s.cases) - len(s.quarantined), QuarantinedCases: len(s.quarantined)}
	for id := range s.cases {
		if _, bad := s.quarantined[id]; bad {
			continue
		}
		stats.Events += len(s.events[id])
		stats.IdempotentRequests += len(s.idem[id])
	}
	return stats
}
