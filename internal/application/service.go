package application

import (
	"chronogate/internal/domain"
	"chronogate/internal/journalrepo"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type Service struct {
	Repo         *journalrepo.Store
	locks        sync.Map
	evidenceOnce sync.Once
	evidenceCtx  context.Context
}

func New(r *journalrepo.Store) *Service { return &Service{Repo: r} }
func newID() string                     { b := make([]byte, 8); _, _ = rand.Read(b); return hex.EncodeToString(b) }
func (s *Service) lock(id string) func() {
	v, _ := s.locks.LoadOrStore(id, &sync.Mutex{})
	m := v.(*sync.Mutex)
	m.Lock()
	return m.Unlock
}

type CreateRequest struct {
	CaseID               string                       `json:"case_id"`
	ExpectedRevision     int                          `json:"expected_revision"`
	RequestID            string                       `json:"request_id"`
	ActorID              string                       `json:"actor_id"`
	SiteContext          string                       `json:"site_context"`
	DatingObjective      string                       `json:"dating_objective"`
	SampleIDs            []string                     `json:"sample_ids"`
	Operators            []string                     `json:"operators"`
	ResponsibilityMatrix *domain.ResponsibilityMatrix `json:"responsibility_matrix,omitempty"`
}
type Command struct {
	ExpectedRevision int             `json:"expected_revision"`
	RequestID        string          `json:"request_id"`
	ActorID          string          `json:"actor_id"`
	Data             json.RawMessage `json:"data"`
}

func (s *Service) Create(r CreateRequest) (*domain.DatingCase, error) {
	if r.ExpectedRevision != 0 {
		return nil, errors.New("建档 expected_revision 必须为 0")
	}
	if r.RequestID == "" || r.ActorID == "" {
		return nil, errors.New("request_id 和 actor_id 必填")
	}
	c := &domain.DatingCase{CaseID: r.CaseID, SiteContext: r.SiteContext, DatingObjective: r.DatingObjective, SampleIDs: append([]string(nil), r.SampleIDs...), Operators: append([]string(nil), r.Operators...), ResponsibilityMatrix: r.ResponsibilityMatrix, State: domain.Draft, Revision: 1, CreatedAt: time.Now().UTC()}
	if err := domain.NormalizeCaseIdentity(c, r.ActorID); err != nil {
		return nil, err
	}
	r.CaseID, r.SiteContext, r.DatingObjective = c.CaseID, c.SiteContext, c.DatingObjective
	r.SampleIDs, r.Operators, r.ResponsibilityMatrix = c.SampleIDs, c.Operators, c.ResponsibilityMatrix
	unlock := s.lock(r.CaseID)
	defer unlock()
	summary := normalizeCreateDigest(r)
	if old, ok := s.Repo.Idempotent(r.CaseID, r.RequestID); ok {
		if old.Summary != summary {
			return nil, errors.New("request_id 重放参数不一致")
		}
		var replay domain.DatingCase
		if json.Unmarshal(old.Response, &replay) == nil {
			return &replay, nil
		}
	}
	if _, err := s.Repo.Get(r.CaseID); err == nil {
		return nil, errors.New("case_id 已存在")
	}
	ev := domain.NewEvent(c, "case_created", r.ActorID, r.RequestID, r, "")
	response, _ := json.Marshal(c)
	if err := s.Repo.Commit(c, ev, journalrepo.Idempotent{RequestID: ev.RequestID, Summary: summary, Response: response}); err != nil {
		return nil, err
	}
	return c, nil
}
func (s *Service) execute(id string, cmd Command, typ string, fn func(*domain.DatingCase) error) (*domain.DatingCase, error) {
	unlock := s.lock(id)
	defer unlock()
	c, err := s.Repo.Get(id)
	if err != nil {
		return nil, errors.New("个案不存在")
	}
	if cmd.RequestID == "" || cmd.ActorID == "" {
		return nil, errors.New("request_id 和 actor_id 必填")
	}
	sum, digestErr := normalizedCommandDigest(id, typ, cmd)
	if digestErr != nil {
		return nil, digestErr
	}
	if old, ok := s.Repo.Idempotent(id, cmd.RequestID); ok {
		if old.Summary != sum {
			return nil, errors.New("request_id 重放参数不一致")
		}
		if len(old.Response) > 0 {
			var replay domain.DatingCase
			if json.Unmarshal(old.Response, &replay) == nil {
				return &replay, nil
			}
		}
		return c, nil
	}
	if cmd.ExpectedRevision != c.Revision {
		return nil, fmt.Errorf("revision 冲突，当前为 %d", c.Revision)
	}
	if err := authorize(c, cmd.ActorID, commandAction(typ)); err != nil {
		return nil, err
	}
	if c.State == domain.Archived {
		return nil, errors.New("个案已归档")
	}
	if err := fn(c); err != nil {
		return nil, err
	}
	c.Revision++
	if typ == "archived" {
		c.FinalDigest = c.EvidenceDigest()
	}
	prev := ""
	evs := s.Repo.Events(id)
	if len(evs) > 0 {
		prev = evs[len(evs)-1].EventDigest
	}
	ev := domain.NewEvent(c, typ, cmd.ActorID, cmd.RequestID, cmd.Data, prev)
	if typ == "archived" {
		c.ManifestDigest = "pending"
		manifest, manifestErr := domain.BuildManifest(*c, append(evs, ev))
		if manifestErr != nil {
			return nil, manifestErr
		}
		c.ManifestDigest = manifest.ManifestDigest
	}
	response, _ := json.Marshal(c)
	if err := s.Repo.Commit(c, ev, journalrepo.Idempotent{RequestID: cmd.RequestID, Summary: sum, Response: response}); err != nil {
		return nil, err
	}
	return c, nil
}
func (s *Service) Custody(id string, cmd Command, v domain.SampleCustody) (*domain.DatingCase, error) {
	return s.Custodies(id, cmd, []domain.SampleCustody{v}, false)
}
func (s *Service) Custodies(id string, cmd Command, values []domain.SampleCustody, multi bool) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "baseline_locked", func(c *domain.DatingCase) error {
		if c.State != domain.Draft {
			return errors.New("当前状态不可冻结基线")
		}
		records, _, err := domain.NormalizeCustodySet(*c, values, multi)
		if err != nil {
			return err
		}
		c.Custodies = records
		if len(records) == 1 {
			item := records[0]
			c.Custody = &item
		} else {
			c.Custody = nil
		}
		c.State = domain.BaselineLocked
		return nil
	})
}
func (s *Service) Pretreatment(id string, cmd Command, v domain.PretreatmentEvidence) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "pretreatment_verified", func(c *domain.DatingCase) error {
		if c.State != domain.BaselineLocked {
			return errors.New("请先冻结基线")
		}
		decision, err := domain.EvaluatePretreatment(c.Custody.MaterialType, v)
		if err != nil {
			return err
		}
		if !decision.Complete {
			return fmt.Errorf("前处理证据不完整: %v", decision.Reasons)
		}
		v.Complete = decision.Complete
		c.Pretreatment = &v
		c.State = domain.PretreatmentVerified
		return nil
	})
}
func (s *Service) SamplePretreatments(id string, cmd Command, values []domain.SamplePretreatmentEvidence) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "pretreatment_verified", func(c *domain.DatingCase) error {
		if c.State != domain.BaselineLocked {
			return errors.New("请先冻结基线")
		}
		decisions, err := domain.EvaluatePretreatmentSet(*c, values)
		if err != nil {
			return err
		}
		c.Pretreatments = decisions
		if len(decisions) == 1 {
			item := decisions[0]
			steps := make([]string, len(item.Steps))
			for i := range item.Steps {
				steps[i] = item.Steps[i].Name
			}
			c.Pretreatment = &domain.PretreatmentEvidence{Steps: steps, BlankControl: item.BlankControl, ReagentLots: item.NormalizedLots, MassBefore: item.MassBefore, MassAfter: item.MassAfter, Complete: true}
		} else {
			c.Pretreatment = nil
		}
		c.State = domain.PretreatmentVerified
		return nil
	})
}
func (s *Service) Measurement(id string, cmd Command, v domain.MeasurementBatch) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "measurement_verified", func(c *domain.DatingCase) error {
		if c.State != domain.PretreatmentVerified {
			return errors.New("请先完成前处理")
		}
		var err error
		v, err = domain.EvaluateMeasurementBatch(*c, v)
		if err != nil {
			return err
		}
		c.Measurement = &v
		if len(v.SampleReplicates) > 0 {
			c.Deviations = append(c.Deviations, domain.AutomaticDeviations(*c, v)...)
		}
		c.State = domain.MeasurementVerified
		return nil
	})
}
func (s *Service) Deviation(id string, cmd Command, v domain.ContaminationDeviation) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "deviation_opened", func(c *domain.DatingCase) error {
		if c.State != domain.MeasurementVerified {
			return errors.New("请先核验测量")
		}
		for i := range c.Deviations {
			current := &c.Deviations[i]
			if v.DeviationID != "" && current.DeviationID == v.DeviationID {
				if current.Status == "closed" {
					return errors.New("已关闭偏差不可更新")
				}
				containment := current.Containment
				if v.Containment != "" {
					containment = v.Containment
				}
				rootCause := current.RootCause
				if v.RootCause != "" {
					if containment == "" {
						return errors.New("隔离措施缺失时不可确认 root_cause")
					}
					rootCause = v.RootCause
				}
				corrective := current.CorrectiveAction
				if v.CorrectiveAction != "" {
					if rootCause == "" {
						return errors.New("根因未确认时不可记录 corrective_action")
					}
					corrective = v.CorrectiveAction
				}
				current.Containment, current.RootCause, current.CorrectiveAction = containment, rootCause, corrective
				return nil
			}
		}
		v.Source = "manual"
		v.BusinessKey = ""
		v.TriggerBasisDigest = ""
		v.RetestEvidence = nil
		v.RetestAttempts = nil
		if err := domain.ValidateDeviation(v, c.SampleIDs); err != nil {
			return err
		}
		if v.SourceBatchID != "" {
			ids := append([]string(nil), v.AffectedSampleIDs...)
			sort.Strings(ids)
			v.BusinessKey = domain.Digest(struct {
				CaseID, BatchID, Trigger string
				Samples                  []string
			}{c.CaseID, v.SourceBatchID, v.TriggerType, ids})
			for _, existing := range c.Deviations {
				if existing.BusinessKey == v.BusinessKey {
					return errors.New("同一测量异常偏差已登记")
				}
			}
		}
		if v.DeviationID == "" {
			v.DeviationID = "dev-" + newID()
		}
		v.Status = "open"
		v.Blocking = true
		c.Deviations = append(c.Deviations, v)
		return nil
	})
}
func (s *Service) Retest(id string, cmd Command, deviationID string, v domain.RetestEvidence) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "deviation_resolved", func(c *domain.DatingCase) error {
		for i := range c.Deviations {
			if c.Deviations[i].DeviationID == deviationID {
				deviation := &c.Deviations[i]
				if strings.TrimSpace(deviation.Containment) == "" || strings.TrimSpace(deviation.RootCause) == "" || strings.TrimSpace(deviation.CorrectiveAction) == "" {
					return errors.New("必须依次完成隔离、根因确认和纠正动作后才能复测")
				}
				if v.InstrumentRunID != "" && c.Measurement != nil && v.InstrumentRunID == c.Measurement.InstrumentRunID {
					return errors.New("复测 instrument_run_id 必须不同于原失败测量")
				}
				checked, err := domain.EvaluateRetestForDeviation(*c, *deviation, v)
				if err != nil {
					return err
				}
				checked.At = time.Now().UTC()
				deviation.RetestAttempts = append(deviation.RetestAttempts, checked)
				if checked.Pass {
					deviation.RetestEvidence = &checked
					deviation.Status = "closed"
				}
				if c.OpenDeviations() == 0 {
					c.State = domain.DeviationResolved
				}
				return nil
			}
		}
		return errors.New("偏差不存在")
	})
}
func (s *Service) Approve(id string, cmd Command) (*domain.DatingCase, error) {
	c, err := s.Get(id)
	if err != nil {
		return nil, err
	}
	review := domain.ConclusionReview{Decision: "approve", PublishedConclusion: c.DatingObjective, MeasurementUncertainty: c.Measurement.Uncertainty, Rationale: "证据链、测量不确定度及偏差关闭情况复核通过"}
	return s.Review(id, cmd, review)
}
func (s *Service) Review(id string, cmd Command, review domain.ConclusionReview) (*domain.DatingCase, error) {
	eventType := "approved"
	if review.Decision == "reject" {
		eventType = "review_rejected"
	}
	return s.execute(id, cmd, eventType, func(c *domain.DatingCase) error {
		if c.State != domain.MeasurementVerified && c.State != domain.DeviationResolved {
			return errors.New("证据链尚未完成")
		}
		eligibility := domain.EvaluateApprovalEligibility(*c)
		if err := eligibility.Error(); err != nil {
			return err
		}
		review.ReviewerID = cmd.ActorID
		review.ReviewedAt = time.Now().UTC()
		review.EvidenceRevision = c.Revision
		if review.Decision == "reject" {
			if len(review.Findings) == 0 {
				review.Findings = []domain.ReviewFinding{{FindingID: "legacy-1", EvidenceSection: "evidence_chain", Reason: review.Rationale, RequiredAction: "按驳回理由补充证据"}}
			}
			for i := range review.Findings {
				review.Findings[i].FindingID = strings.TrimSpace(review.Findings[i].FindingID)
				review.Findings[i].Status = "open"
				review.Findings[i].ResolutionDigest = ""
			}
		} else {
			if len(review.ResolutionReferences) == 0 && len(c.Reviews) > 0 && c.Reviews[len(c.Reviews)-1].Decision == "reject" {
				for _, finding := range c.Reviews[len(c.Reviews)-1].Findings {
					review.ResolutionReferences = append(review.ResolutionReferences, domain.ResolutionReference{FindingID: finding.FindingID, EvidenceDigest: domain.Digest(review.Rationale), EvidenceRevision: c.Revision})
				}
			}
			if err := domain.ValidateAndCloseLatestFindings(c, review.ResolutionReferences); err != nil {
				return err
			}
		}
		if err := domain.ValidateConclusionReview(*c, review); err != nil {
			return err
		}
		c.Reviews = append(c.Reviews, review)
		if review.Decision == "reject" {
			return nil
		}
		c.ReviewerID = cmd.ActorID
		c.State = domain.Approved
		return nil
	})
}
func (s *Service) Archive(id string, cmd Command) (*domain.DatingCase, error) {
	return s.execute(id, cmd, "archived", func(c *domain.DatingCase) error {
		if c.State != domain.Approved {
			return errors.New("仅已签发个案可归档")
		}
		now := time.Now().UTC()
		c.ArchivedAt = &now
		c.State = domain.Archived
		return nil
	})
}
func (s *Service) Get(id string) (*domain.DatingCase, error) { return s.Repo.Get(id) }
func (s *Service) Evidence(id string) (map[string]any, error) {
	return s.EvidenceContext(context.Background(), id)
}
func (s *Service) EvidenceContext(ctx context.Context, id string) (map[string]any, error) {
	s.evidenceOnce.Do(func() {
		s.evidenceCtx = ctx
	})
	return s.Repo.EvidenceContext(s.evidenceCtx, id)
}
func (s *Service) Events(id string) []domain.AuditEvent { return s.Repo.Events(id) }
