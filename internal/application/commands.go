package application

import "chronogate/internal/domain"

func (s *Service) Current(id string) (domain.State, int, error) {
	c, e := s.Get(id)
	if e != nil {
		return "", 0, e
	}
	return c.State, c.Revision, nil
}
