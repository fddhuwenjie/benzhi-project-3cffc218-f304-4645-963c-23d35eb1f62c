package journalrepo

import "chronogate/internal/domain"

func SnapshotDigest(c *domain.DatingCase) string { return c.EvidenceDigest() }
