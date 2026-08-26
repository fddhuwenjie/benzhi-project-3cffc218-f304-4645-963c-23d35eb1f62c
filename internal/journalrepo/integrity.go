package journalrepo

import (
	"chronogate/internal/domain"
	"encoding/json"
	"errors"
	"fmt"
)

type SectionDiagnostic struct {
	ExpectedDigest string `json:"expected_digest"`
	ActualDigest   string `json:"actual_digest"`
	Valid          bool   `json:"valid"`
}

type IntegrityReport struct {
	CaseID           string                       `json:"case_id"`
	State            domain.State                 `json:"state"`
	Revision         int                          `json:"revision"`
	SnapshotValid    bool                         `json:"snapshot_valid"`
	Chain            domain.AuditChainReport      `json:"chain"`
	ArchiveValid     bool                         `json:"archive_valid"`
	FinalDigestValid bool                         `json:"final_digest_valid"`
	ManifestValid    bool                         `json:"manifest_valid"`
	ManifestDigest   string                       `json:"manifest_digest,omitempty"`
	SectionDigests   map[string]string            `json:"section_digests"`
	Sections         map[string]SectionDiagnostic `json:"sections"`
	Problems         []string                     `json:"problems"`
	Valid            bool                         `json:"valid"`
}

func (s *Store) Verify(id string) (IntegrityReport, error) {
	if cached, ok := s.integrity[id]; ok {
		var report IntegrityReport
		if err := json.Unmarshal(cached, &report); err == nil {
			return report, nil
		}
	}
	s.mu.RLock()
	stored, ok := s.cases[id]
	manifest, hasManifest := s.manifests[id]
	quarantineReason := s.quarantined[id]
	s.mu.RUnlock()
	if !ok {
		return IntegrityReport{}, errors.New("个案不存在")
	}
	b, _ := json.Marshal(stored)
	var copyCase domain.DatingCase
	_ = json.Unmarshal(b, &copyCase)
	c := &copyCase
	events := s.Events(id)
	report := IntegrityReport{CaseID: id, State: c.State, Revision: c.Revision, SectionDigests: domain.EvidenceSectionDigests(*c), Sections: map[string]SectionDiagnostic{}}
	if quarantineReason != "" {
		report.Problems = append(report.Problems, "个案已隔离: "+quarantineReason)
	}
	if err := domain.ValidateSnapshot(*c); err != nil {
		report.Problems = append(report.Problems, "快照: "+err.Error())
	} else {
		report.SnapshotValid = true
	}
	report.Chain = domain.InspectAuditChain(id, events)
	if !report.Chain.Valid {
		for _, problem := range report.Chain.Problems {
			report.Problems = append(report.Problems, "审计链: "+problem)
		}
	}
	if c.State == domain.Archived {
		if err := domain.ValidateArchive(*c); err != nil {
			report.Problems = append(report.Problems, "归档: "+err.Error())
		} else {
			report.ArchiveValid = true
		}
		report.FinalDigestValid = c.FinalDigest != "" && c.EvidenceDigest() == c.FinalDigest
		if !report.FinalDigestValid {
			report.Problems = append(report.Problems, "归档最终摘要不匹配")
		}
		if hasManifest {
			report.ManifestDigest = manifest.ManifestDigest
			report.ManifestValid = domain.VerifyManifest(manifest) && manifest.ManifestDigest == c.ManifestDigest && manifest.SnapshotRevision == c.Revision && manifest.EventChainHead == report.Chain.HeadDigest
			actual := domain.EvidenceSectionDigests(*c)
			manifestEvents := make([]domain.ManifestEvent, 0, len(events))
			for _, event := range events {
				manifestEvents = append(manifestEvents, domain.ManifestEvent{Revision: event.Revision, EventType: event.EventType, ActorID: event.ActorID, RequestID: event.RequestID, OccurredAt: event.OccurredAt, PayloadDigest: event.PayloadDigest, PreviousDigest: event.PreviousDigest, EventDigest: event.EventDigest})
			}
			actual["event_chain"] = domain.Digest(manifestEvents)
			for name, expected := range manifest.SectionDigests {
				value := actual[name]
				report.Sections[name] = SectionDiagnostic{ExpectedDigest: expected, ActualDigest: value, Valid: expected == value}
			}
		} else {
			report.Problems = append(report.Problems, "固化证据清单缺失")
		}
		if !report.ManifestValid {
			report.Problems = append(report.Problems, "证据清单摘要无效")
		}
		for name, section := range report.Sections {
			if !section.Valid {
				report.Problems = append(report.Problems, fmt.Sprintf("章节 %s 摘要不匹配", name))
			}
		}
	} else {
		report.Problems = append(report.Problems, "个案尚未归档")
	}
	sectionsValid := true
	for _, section := range report.Sections {
		if !section.Valid {
			sectionsValid = false
		}
	}
	report.Valid = report.SnapshotValid && report.Chain.Valid && report.ArchiveValid && report.FinalDigestValid && report.ManifestValid && sectionsValid && len(report.Problems) == 0
	if c.State == domain.Archived {
		if cached, err := json.Marshal(report); err == nil {
			s.integrity[id] = cached
		}
	}
	return report, nil
}

func (r IntegrityReport) RequireValid() error {
	if r.Valid {
		return nil
	}
	if len(r.Problems) == 0 {
		return errors.New("完整性校验失败")
	}
	return fmt.Errorf("完整性校验失败: %v", r.Problems)
}
