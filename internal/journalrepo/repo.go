package journalrepo

import (
	"bufio"
	"chronogate/internal/domain"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type Idempotent struct {
	RequestID string          `json:"request_id"`
	Summary   string          `json:"summary"`
	Response  json.RawMessage `json:"response"`
}
type Store struct {
	Dir         string
	mu          sync.RWMutex
	cases       map[string]*domain.DatingCase
	events      map[string][]domain.AuditEvent
	idem        map[string]map[string]Idempotent
	manifests   map[string]domain.EvidenceManifest
	evidence    map[string]map[string]any
	quarantined map[string]string
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	s := &Store{Dir: dir, cases: map[string]*domain.DatingCase{}, events: map[string][]domain.AuditEvent{}, idem: map[string]map[string]Idempotent{}, manifests: map[string]domain.EvidenceManifest{}, evidence: map[string]map[string]any{}, quarantined: map[string]string{}}
	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}
func (s *Store) load() error {
	ents, err := os.ReadDir(s.Dir)
	if err != nil {
		return err
	}
	for _, e := range ents {
		if filepath.Ext(e.Name()) != ".json" || strings.HasSuffix(e.Name(), ".idem.json") || strings.HasSuffix(e.Name(), ".manifest.json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.Dir, e.Name()))
		if err != nil {
			return err
		}
		var c domain.DatingCase
		if json.Unmarshal(b, &c) == nil && c.CaseID != "" {
			s.cases[c.CaseID] = &c
			s.events[c.CaseID] = nil
			s.idem[c.CaseID] = map[string]Idempotent{}
			if ib, er := os.ReadFile(filepath.Join(s.Dir, c.CaseID+".idem.json")); er == nil {
				var im map[string]Idempotent
				if json.Unmarshal(ib, &im) == nil && im != nil {
					s.idem[c.CaseID] = im
				}
			}
			if mb, er := os.ReadFile(filepath.Join(s.Dir, c.CaseID+".manifest.json")); er == nil {
				var manifest domain.EvidenceManifest
				if json.Unmarshal(mb, &manifest) == nil {
					s.manifests[c.CaseID] = manifest
				}
			}
			lb, _ := os.Open(filepath.Join(s.Dir, c.CaseID+".jsonl"))
			if lb != nil {
				sc := bufio.NewScanner(lb)
				for sc.Scan() {
					var ev domain.AuditEvent
					if json.Unmarshal(sc.Bytes(), &ev) == nil {
						s.events[c.CaseID] = append(s.events[c.CaseID], ev)
					}
				}
				lb.Close()
				if sc.Err() != nil {
					s.quarantine(c.CaseID, "审计日志读取失败")
					continue
				}
			}
			if err := s.validateLoaded(&c, s.events[c.CaseID]); err != nil {
				s.quarantine(c.CaseID, err.Error())
				continue
			}
		}
	}
	return nil
}
func (s *Store) Get(id string) (*domain.DatingCase, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if reason, bad := s.quarantined[id]; bad {
		return nil, fmt.Errorf("个案已隔离: %s", reason)
	}
	c, ok := s.cases[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	b, _ := json.Marshal(c)
	var cp domain.DatingCase
	json.Unmarshal(b, &cp)
	return &cp, nil
}
func (s *Store) Events(id string) []domain.AuditEvent {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]domain.AuditEvent(nil), s.events[id]...)
}
func (s *Store) Idempotent(id, req string) (Idempotent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.idem[id][req]
	return v, ok
}
func (s *Store) Commit(c *domain.DatingCase, ev domain.AuditEvent, idem Idempotent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if reason, bad := s.quarantined[c.CaseID]; bad {
		return fmt.Errorf("个案已隔离，拒绝写入: %s", reason)
	}
	if c.Revision != len(s.events[c.CaseID])+1 {
		return errors.New("revision 不连续")
	}
	if err := domain.ValidateSnapshot(*c); err != nil {
		return fmt.Errorf("快照不满足领域不变量: %w", err)
	}
	candidateEvents := append(append([]domain.AuditEvent(nil), s.events[c.CaseID]...), ev)
	if err := domain.ValidateAuditAgainstCase(*c, candidateEvents); err != nil {
		return fmt.Errorf("审计事件不满足领域不变量: %w", err)
	}
	var archiveManifest domain.EvidenceManifest
	if c.State == domain.Archived {
		var err error
		archiveManifest, err = domain.BuildManifest(*c, candidateEvents)
		if err != nil {
			return err
		}
		if archiveManifest.ManifestDigest != c.ManifestDigest {
			return errors.New("归档清单摘要与快照交叉引用不匹配")
		}
	}
	if err := appendJSONLine(filepath.Join(s.Dir, c.CaseID+".jsonl"), ev); err != nil {
		return err
	}
	if err := atomicJSON(filepath.Join(s.Dir, c.CaseID+".json"), c, 0644); err != nil {
		return err
	}
	if c.State == domain.Archived {
		if err := atomicJSON(filepath.Join(s.Dir, c.CaseID+".manifest.json"), archiveManifest, 0644); err != nil {
			return err
		}
		s.manifests[c.CaseID] = archiveManifest
	}
	caseBytes, _ := json.Marshal(c)
	var cp domain.DatingCase
	_ = json.Unmarshal(caseBytes, &cp)
	s.cases[c.CaseID] = &cp
	s.events[c.CaseID] = append(s.events[c.CaseID], ev)
	if s.idem[c.CaseID] == nil {
		s.idem[c.CaseID] = map[string]Idempotent{}
	}
	s.idem[c.CaseID][idem.RequestID] = idem
	if err := atomicJSON(filepath.Join(s.Dir, c.CaseID+".idem.json"), s.idem[c.CaseID], 0644); err != nil {
		return err
	}
	return nil
}

func (s *Store) quarantine(id, reason string) {
	s.quarantined[id] = reason
}

func (s *Store) validateLoaded(c *domain.DatingCase, events []domain.AuditEvent) error {
	if err := domain.ValidateSnapshot(*c); err != nil {
		return err
	}
	if len(events) == 0 {
		return errors.New("审计事件缺失")
	}
	if !domain.VerifyChain(events) {
		return errors.New("审计摘要链损坏")
	}
	if err := domain.ValidateEventTimes(events); err != nil {
		return err
	}
	if c.Revision != events[len(events)-1].Revision {
		return fmt.Errorf("快照 revision %d 与事件 revision %d 不一致", c.Revision, events[len(events)-1].Revision)
	}
	if err := domain.ValidateAuditAgainstCase(*c, events); err != nil {
		return err
	}
	if c.State == domain.Archived {
		if err := domain.ValidateArchive(*c); err != nil {
			return err
		}
		if c.EvidenceDigest() != c.FinalDigest {
			return errors.New("归档最终摘要不匹配")
		}
		manifest, ok := s.manifests[c.CaseID]
		if !ok {
			return errors.New("固化证据清单缺失")
		}
		if !domain.VerifyManifest(manifest) {
			return errors.New("固化证据清单摘要损坏")
		}
		if manifest.ManifestDigest != c.ManifestDigest {
			return errors.New("固化清单与快照摘要不匹配")
		}
		if manifest.SnapshotRevision != c.Revision {
			return errors.New("固化清单与快照 revision 不匹配")
		}
		if len(events) == 0 || manifest.EventChainHead != events[len(events)-1].EventDigest {
			return errors.New("固化清单与事件链头不匹配")
		}
	}
	return nil
}

func (s *Store) Quarantined() map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string]string, len(s.quarantined))
	for id, reason := range s.quarantined {
		out[id] = reason
	}
	return out
}
func (s *Store) Evidence(id string) (map[string]any, error) {
	s.mu.RLock()
	if cached, ok := s.evidence[id]; ok {
		s.mu.RUnlock()
		return cloneEvidenceResult(cached), nil
	}
	original, ok := s.cases[id]
	manifest, hasManifest := s.manifests[id]
	s.mu.RUnlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	b, _ := json.Marshal(original)
	var c domain.DatingCase
	_ = json.Unmarshal(b, &c)
	if c.State != domain.Archived {
		return nil, errors.New("个案尚未归档")
	}
	if !hasManifest {
		return nil, errors.New("固化证据清单缺失")
	}
	report, err := s.Verify(id)
	if err != nil {
		return nil, err
	}
	result := map[string]any{"manifest": manifest, "integrity": report, "revision": report.Revision, "valid": report.Valid, "sections": report.Sections, "first_invalid_revision": report.Chain.FirstInvalidRevision, "final_digest": c.FinalDigest, "manifest_digest": manifest.ManifestDigest, "chain_valid": report.Chain.Valid, "manifest_valid": report.ManifestValid}
	s.mu.Lock()
	if cached, exists := s.evidence[id]; exists {
		result = cached
	} else {
		s.evidence[id] = result
	}
	s.mu.Unlock()
	return cloneEvidenceResult(result), nil
}

// cloneEvidenceResult returns an isolated copy of an evidence result so that
// mutations performed by callers on the returned value (including nested maps
// such as IntegrityReport.Sections) cannot pollute the cached copy reused for
// subsequent responses.
func cloneEvidenceResult(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		switch value := v.(type) {
		case IntegrityReport:
			out[k] = cloneIntegrityReport(value)
		case map[string]SectionDiagnostic:
			copied := make(map[string]SectionDiagnostic, len(value))
			for name, diag := range value {
				copied[name] = diag
			}
			out[k] = copied
		case map[string]string:
			copied := make(map[string]string, len(value))
			for name, digest := range value {
				copied[name] = digest
			}
			out[k] = copied
		default:
			out[k] = v
		}
	}
	return out
}

// cloneIntegrityReport deep-copies the mutable maps and slices held by an
// IntegrityReport so callers receive an independent value.
func cloneIntegrityReport(r IntegrityReport) IntegrityReport {
	if r.Sections != nil {
		copied := make(map[string]SectionDiagnostic, len(r.Sections))
		for name, diag := range r.Sections {
			copied[name] = diag
		}
		r.Sections = copied
	}
	if r.SectionDigests != nil {
		copied := make(map[string]string, len(r.SectionDigests))
		for name, digest := range r.SectionDigests {
			copied[name] = digest
		}
		r.SectionDigests = copied
	}
	if r.Problems != nil {
		r.Problems = append([]string(nil), r.Problems...)
	}
	if r.Chain.EventTypes != nil {
		copied := make(map[string]int, len(r.Chain.EventTypes))
		for name, count := range r.Chain.EventTypes {
			copied[name] = count
		}
		r.Chain.EventTypes = copied
	}
	if r.Chain.Actors != nil {
		r.Chain.Actors = append([]string(nil), r.Chain.Actors...)
	}
	if r.Chain.Problems != nil {
		r.Chain.Problems = append([]string(nil), r.Chain.Problems...)
	}
	return r
}
