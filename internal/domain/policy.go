package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// GatePolicy 固化测量和复测所使用的边界，避免审核时重新解释原始数据。
type GatePolicy struct {
	DefaultTolerance float64 `json:"default_tolerance"`
	MaxUncertainty   float64 `json:"max_uncertainty"`
	ReferenceMinimum float64 `json:"reference_minimum"`
	ReferenceMaximum float64 `json:"reference_maximum"`
}

func DefaultGatePolicy() GatePolicy {
	return GatePolicy{DefaultTolerance: 2, MaxUncertainty: 10, ReferenceMinimum: 0, ReferenceMaximum: 100}
}

func (p GatePolicy) Evaluate(batch MeasurementBatch) MeasurementBatch {
	if batch.Tolerance <= 0 {
		batch.Tolerance = p.DefaultTolerance
	}
	reasons := make([]string, 0, 4)
	if batch.BlankResult > batch.Tolerance {
		reasons = append(reasons, fmt.Sprintf("blank_result %.6g > tolerance %.6g", batch.BlankResult, batch.Tolerance))
	}
	if batch.Repeatability > batch.Tolerance {
		reasons = append(reasons, fmt.Sprintf("repeatability %.6g > tolerance %.6g", batch.Repeatability, batch.Tolerance))
	}
	if p.MaxUncertainty > 0 && batch.Uncertainty > p.MaxUncertainty {
		reasons = append(reasons, fmt.Sprintf("uncertainty %.6g > maximum %.6g", batch.Uncertainty, p.MaxUncertainty))
	}
	for i, value := range batch.ReferenceResults {
		if value < p.ReferenceMinimum || value > p.ReferenceMaximum {
			reasons = append(reasons, fmt.Sprintf("reference_results[%d] %.6g outside [%.6g, %.6g]", i, value, p.ReferenceMinimum, p.ReferenceMaximum))
		}
	}
	sort.Strings(reasons)
	batch.GateReasons = reasons
	if len(reasons) == 0 {
		batch.GateDecision = "pass"
	} else {
		batch.GateDecision = "fail"
	}
	return batch
}

func (p GatePolicy) EvaluateRetest(e RetestEvidence) (RetestEvidence, error) {
	if len(e.Values) < 2 {
		return e, errors.New("定向复测至少需要两个重复值")
	}
	for _, value := range e.Values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return e, errors.New("复测值必须是有限数值")
		}
	}
	if e.Tolerance <= 0 {
		e.Tolerance = p.DefaultTolerance
	}
	minimum, maximum := e.Values[0], e.Values[0]
	for _, value := range e.Values[1:] {
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	calculatedRepeatability := maximum - minimum
	e.Repeatability = calculatedRepeatability
	e.Pass = e.BlankResult <= e.Tolerance && e.Repeatability <= e.Tolerance && calculatedRepeatability <= e.Tolerance
	return e, nil
}

func ValidateDeviation(d ContaminationDeviation, sampleIDs []string) error {
	if strings.TrimSpace(d.TriggerType) == "" {
		return errors.New("trigger_type 必填")
	}
	if len(d.AffectedSampleIDs) == 0 {
		return errors.New("affected_sample_ids 必填")
	}
	if d.Severity != "low" && d.Severity != "medium" && d.Severity != "high" {
		return errors.New("severity 必须为 low、medium 或 high")
	}
	if d.Source != "automatic" {
		if strings.TrimSpace(d.Containment) == "" {
			return errors.New("containment 必填")
		}
		if strings.TrimSpace(d.RootCause) == "" {
			return errors.New("root_cause 必填")
		}
		if strings.TrimSpace(d.CorrectiveAction) == "" {
			return errors.New("corrective_action 必填")
		}
		if d.TriggerType == "cross_contamination" && strings.TrimSpace(d.EvidenceDigest) == "" {
			return errors.New("人工交叉污染疑点 evidence_digest 必填")
		}
	}
	known := make(map[string]bool, len(sampleIDs))
	for _, id := range sampleIDs {
		known[id] = true
	}
	seen := map[string]bool{}
	for _, id := range d.AffectedSampleIDs {
		if !known[id] {
			return fmt.Errorf("受影响样本 %s 不属于个案", id)
		}
		if seen[id] {
			return fmt.Errorf("受影响样本 %s 重复", id)
		}
		seen[id] = true
	}
	return nil
}

func ValidateCaseIdentity(c DatingCase) error {
	if err := c.ValidateCreate(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, sampleID := range c.SampleIDs {
		if strings.TrimSpace(sampleID) == "" || sampleID != strings.TrimSpace(sampleID) {
			return errors.New("sample_ids 不可包含空值")
		}
		if seen[sampleID] {
			return fmt.Errorf("样本标识 %s 重复", sampleID)
		}
		seen[sampleID] = true
	}
	if len(c.Operators) == 0 {
		return errors.New("operators 至少包含一名执行人员")
	}
	seen = map[string]bool{}
	for _, actor := range c.Operators {
		if strings.TrimSpace(actor) == "" || actor != strings.TrimSpace(actor) {
			return errors.New("operators 不可包含空值")
		}
		if seen[actor] {
			return fmt.Errorf("人员标识 %s 重复", actor)
		}
		seen[actor] = true
	}
	if c.ResponsibilityMatrix != nil {
		for name, members := range map[string][]string{"sampling_handoff": c.ResponsibilityMatrix.SamplingHandoff, "pretreatment": c.ResponsibilityMatrix.Pretreatment, "measurement": c.ResponsibilityMatrix.Measurement} {
			if len(members) == 0 {
				return fmt.Errorf("responsibility_matrix.%s 至少包含一名责任人", name)
			}
			local := map[string]bool{}
			for _, member := range members {
				if strings.TrimSpace(member) == "" || member != strings.TrimSpace(member) {
					return fmt.Errorf("responsibility_matrix.%s 不可包含空值", name)
				}
				if local[member] {
					return fmt.Errorf("responsibility_matrix.%s 人员 %s 重复", name, member)
				}
				local[member] = true
				if !seen[member] {
					return fmt.Errorf("职责成员 %s 不属于 operators", member)
				}
			}
		}
	}
	return nil
}

func ValidateCustodyForCase(c DatingCase, custody SampleCustody) error {
	if err := ValidateHandoffs(custody); err != nil {
		return err
	}
	known := false
	for _, sampleID := range c.SampleIDs {
		if sampleID == custody.SampleID {
			known = true
			break
		}
	}
	if !known {
		return errors.New("交接样本不属于个案")
	}
	if strings.TrimSpace(custody.MaterialType) == "" {
		return errors.New("material_type 必填")
	}
	if strings.TrimSpace(custody.CollectionContext) == "" {
		return errors.New("collection_context 必填")
	}
	for i, event := range custody.HandoffEvents {
		if strings.TrimSpace(event.Actor) == "" || strings.TrimSpace(event.Action) == "" || strings.TrimSpace(event.Condition) == "" {
			return fmt.Errorf("handoff_events[%d] 的 actor、action 和 condition 必填", i)
		}
	}
	return nil
}

func EvidenceReady(c DatingCase) error {
	if records := CustodyRecords(c); len(records) == 0 || records[0].BaselineDigest == "" {
		return errors.New("来源交接基线缺失")
	}
	if (len(c.Pretreatments) == 0) && (c.Pretreatment == nil || !c.Pretreatment.Complete) {
		return errors.New("前处理证据未核验")
	}
	if c.Measurement == nil {
		return errors.New("测量证据缺失")
	}
	if c.Measurement.GateDecision == "fail" && c.State != DeviationResolved && c.State != Approved && c.State != Archived {
		return errors.New("失败测量门禁尚未通过偏差闭环解决")
	}
	for _, d := range c.Deviations {
		if !d.Closed() {
			return fmt.Errorf("偏差 %s 尚未以达标复测关闭", d.DeviationID)
		}
	}
	return nil
}

func ValidateArchive(c DatingCase) error {
	if c.State != Archived {
		return errors.New("个案不是 archived 状态")
	}
	if c.ArchivedAt == nil || c.ArchivedAt.IsZero() {
		return errors.New("archived_at 缺失")
	}
	if c.ReviewerID == "" {
		return errors.New("reviewer_id 缺失")
	}
	if c.FinalDigest == "" {
		return errors.New("final_digest 缺失")
	}
	if c.ManifestDigest == "" {
		return errors.New("manifest_digest 缺失")
	}
	return EvidenceReady(c)
}

func ValidateEventTimes(events []AuditEvent) error {
	var previous time.Time
	for _, event := range events {
		if event.OccurredAt.IsZero() {
			return fmt.Errorf("事件 %s 时间缺失", event.EventID)
		}
		if !previous.IsZero() && event.OccurredAt.Before(previous) {
			return fmt.Errorf("事件 %s 时间早于前序事件", event.EventID)
		}
		previous = event.OccurredAt
	}
	return nil
}
