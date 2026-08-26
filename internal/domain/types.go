package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

type State string

const (
	Draft                State = "draft"
	BaselineLocked       State = "baseline_locked"
	PretreatmentVerified State = "pretreatment_verified"
	MeasurementVerified  State = "measurement_verified"
	DeviationResolved    State = "deviation_resolved"
	Approved             State = "approved"
	Archived             State = "archived"
)

type DatingCase struct {
	CaseID               string                       `json:"case_id"`
	SiteContext          string                       `json:"site_context"`
	DatingObjective      string                       `json:"dating_objective"`
	SampleIDs            []string                     `json:"sample_ids"`
	State                State                        `json:"state"`
	Revision             int                          `json:"revision"`
	Operators            []string                     `json:"operators"`
	ResponsibilityMatrix *ResponsibilityMatrix        `json:"responsibility_matrix,omitempty"`
	ReviewerID           string                       `json:"reviewer_id,omitempty"`
	CreatedAt            time.Time                    `json:"created_at"`
	ArchivedAt           *time.Time                   `json:"archived_at,omitempty"`
	Custody              *SampleCustody               `json:"custody,omitempty"`
	Custodies            []SampleCustody              `json:"custodies,omitempty"`
	Pretreatment         *PretreatmentEvidence        `json:"pretreatment,omitempty"`
	Pretreatments        []SamplePretreatmentEvidence `json:"pretreatments,omitempty"`
	Measurement          *MeasurementBatch            `json:"measurement,omitempty"`
	Deviations           []ContaminationDeviation     `json:"deviations,omitempty"`
	Reviews              []ConclusionReview           `json:"reviews,omitempty"`
	FinalDigest          string                       `json:"final_digest,omitempty"`
	ManifestDigest       string                       `json:"manifest_digest,omitempty"`
}
type ResponsibilityMatrix struct {
	SamplingHandoff []string `json:"sampling_handoff"`
	Pretreatment    []string `json:"pretreatment"`
	Measurement     []string `json:"measurement"`
}
type HandoffEvent struct {
	At        time.Time `json:"at"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Condition string    `json:"condition"`
}
type SampleCustody struct {
	SampleID          string         `json:"sample_id"`
	MaterialType      string         `json:"material_type"`
	CollectionContext string         `json:"collection_context"`
	PackageSeal       string         `json:"package_seal"`
	HandoffEvents     []HandoffEvent `json:"handoff_events"`
	ReceivedCondition string         `json:"received_condition"`
	BaselineDigest    string         `json:"baseline_digest"`
	SampleDigest      string         `json:"sample_digest,omitempty"`
}
type PretreatmentEvidence struct {
	Steps        []string `json:"steps"`
	BlankControl string   `json:"blank_control"`
	ReagentLots  []string `json:"reagent_lots"`
	MassBefore   float64  `json:"mass_before"`
	MassAfter    float64  `json:"mass_after"`
	Complete     bool     `json:"complete"`
}
type PretreatmentStep struct {
	Name        string     `json:"name"`
	StepName    string     `json:"step,omitempty"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     time.Time  `json:"ended_at"`
	StartTime   *time.Time `json:"start_time,omitempty"`
	EndTime     *time.Time `json:"end_time,omitempty"`
	ReagentLots []string   `json:"reagent_lots"`
}
type SamplePretreatmentEvidence struct {
	SampleID          string             `json:"sample_id"`
	Steps             []PretreatmentStep `json:"steps"`
	BlankControl      string             `json:"blank_control"`
	ReagentLots       []string           `json:"reagent_lots,omitempty"`
	MassBefore        float64            `json:"mass_before"`
	MassAfter         float64            `json:"mass_after"`
	NormalizedLots    []string           `json:"normalized_reagent_lots"`
	MaterialType      string             `json:"material_type"`
	RuleName          string             `json:"rule_name"`
	MassLoss          float64            `json:"mass_loss"`
	RemainingFraction float64            `json:"remaining_fraction"`
	MissingStepGroups []string           `json:"missing_step_groups,omitempty"`
	Reasons           []string           `json:"reasons,omitempty"`
	Complete          bool               `json:"complete"`
}
type SampleMeasurementStatistics struct {
	SampleID      string  `json:"sample_id"`
	Mean          float64 `json:"mean"`
	Range         float64 `json:"range"`
	Repeatability float64 `json:"repeatability"`
	Count         int     `json:"count"`
}
type MeasurementThresholds struct {
	MinimumReplicates int     `json:"minimum_replicates"`
	BlankMaximum      float64 `json:"blank_maximum"`
	RepeatabilityMax  float64 `json:"repeatability_maximum"`
	ReferenceBiasMax  float64 `json:"reference_bias_maximum"`
	ReferenceRangeMax float64 `json:"reference_range_maximum"`
	UncertaintyMax    float64 `json:"uncertainty_maximum"`
}
type MeasurementBatch struct {
	BatchID                 string                        `json:"batch_id"`
	InstrumentRunID         string                        `json:"instrument_run_id"`
	SampleResults           map[string]float64            `json:"sample_results"`
	ReferenceResults        []float64                     `json:"reference_results"`
	BlankResult             float64                       `json:"blank_result"`
	Repeatability           float64                       `json:"repeatability"`
	Uncertainty             float64                       `json:"uncertainty"`
	GateDecision            string                        `json:"gate_decision"`
	GateReasons             []string                      `json:"gate_reasons,omitempty"`
	Tolerance               float64                       `json:"tolerance"`
	SampleReplicates        map[string][]float64          `json:"sample_replicates,omitempty"`
	ReplicateValues         map[string][]float64          `json:"replicate_values,omitempty"`
	CertifiedReferenceValue float64                       `json:"certified_reference_value,omitempty"`
	ReferenceCertifiedValue float64                       `json:"reference_certified_value,omitempty"`
	InstrumentRunSummary    string                        `json:"instrument_run_summary,omitempty"`
	SampleStatistics        []SampleMeasurementStatistics `json:"sample_statistics,omitempty"`
	ReferenceMean           float64                       `json:"reference_mean,omitempty"`
	ReferenceRange          float64                       `json:"reference_range,omitempty"`
	ReferenceBias           float64                       `json:"reference_bias,omitempty"`
	Thresholds              MeasurementThresholds         `json:"thresholds"`
	RuleVersion             string                        `json:"rule_version,omitempty"`
}
type RetestEvidence struct {
	Values                  []float64            `json:"values"`
	BlankResult             float64              `json:"blank_result"`
	Repeatability           float64              `json:"repeatability"`
	Tolerance               float64              `json:"tolerance"`
	Pass                    bool                 `json:"pass"`
	At                      time.Time            `json:"at"`
	InstrumentRunID         string               `json:"instrument_run_id,omitempty"`
	SampleReplicates        map[string][]float64 `json:"sample_replicates,omitempty"`
	ReferenceResults        []float64            `json:"reference_results,omitempty"`
	CertifiedReferenceValue float64              `json:"certified_reference_value,omitempty"`
	ReferenceCertifiedValue float64              `json:"reference_certified_value,omitempty"`
	Uncertainty             float64              `json:"uncertainty,omitempty"`
	GateReasons             []string             `json:"gate_reasons,omitempty"`
}
type ContaminationDeviation struct {
	DeviationID        string           `json:"deviation_id"`
	TriggerType        string           `json:"trigger_type"`
	AffectedSampleIDs  []string         `json:"affected_sample_ids"`
	Severity           string           `json:"severity"`
	Containment        string           `json:"containment"`
	RootCause          string           `json:"root_cause"`
	CorrectiveAction   string           `json:"corrective_action"`
	RetestEvidence     *RetestEvidence  `json:"retest_evidence,omitempty"`
	RetestAttempts     []RetestEvidence `json:"retest_attempts,omitempty"`
	Status             string           `json:"status"`
	Source             string           `json:"source,omitempty"`
	SourceBatchID      string           `json:"source_batch_id,omitempty"`
	TriggerBasisDigest string           `json:"trigger_basis_digest,omitempty"`
	BusinessKey        string           `json:"business_key,omitempty"`
	EvidenceDigest     string           `json:"evidence_digest,omitempty"`
	Blocking           bool             `json:"blocking"`
}
type AuditEvent struct {
	EventID        string    `json:"event_id"`
	CaseID         string    `json:"case_id"`
	Revision       int       `json:"revision"`
	EventType      string    `json:"event_type"`
	ActorID        string    `json:"actor_id"`
	RequestID      string    `json:"request_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	PayloadDigest  string    `json:"payload_digest"`
	PreviousDigest string    `json:"previous_digest"`
	EventDigest    string    `json:"event_digest"`
}

func Digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (c *DatingCase) ValidateCreate() error {
	if strings.TrimSpace(c.CaseID) == "" || c.SiteContext == "" || c.DatingObjective == "" || len(c.SampleIDs) == 0 {
		return errors.New("case_id、site_context、dating_objective 和 sample_ids 必填")
	}
	return nil
}
func (c *DatingCase) OpenDeviations() int {
	n := 0
	for _, d := range c.Deviations {
		if d.Status != "closed" {
			n++
		}
	}
	return n
}
func (c *DatingCase) EvidenceDigest() string {
	cp := *c
	cp.FinalDigest = ""
	cp.ManifestDigest = ""
	return Digest(cp)
}
func ValidateHandoffs(s SampleCustody) error {
	if s.PackageSeal == "" || s.ReceivedCondition == "" || len(s.HandoffEvents) < 2 {
		return errors.New("封装、接收状态及至少两条交接记录必填")
	}
	prev := time.Time{}
	for _, e := range s.HandoffEvents {
		if e.At.IsZero() {
			return errors.New("交接时间不能为空")
		}
		if !prev.IsZero() && e.At.Before(prev) {
			return errors.New("交接时间顺序错误")
		}
		prev = e.At
	}
	return nil
}
func ValidatePretreatment(p PretreatmentEvidence) error {
	if len(p.Steps) == 0 || p.BlankControl == "" || len(p.ReagentLots) == 0 || p.MassBefore <= 0 || p.MassAfter <= 0 {
		return errors.New("前处理步骤、空白对照、试剂批号和质量必须完整")
	}
	if p.MassAfter > p.MassBefore {
		return errors.New("前处理后质量不可大于前处理前")
	}
	return nil
}
func ValidateMeasurement(m MeasurementBatch) error {
	if m.BatchID == "" || m.InstrumentRunID == "" || len(m.SampleResults) == 0 || len(m.ReferenceResults) == 0 {
		return errors.New("测量批次、仪器运行、样本结果和标准物质结果必填")
	}
	if m.Tolerance <= 0 {
		m.Tolerance = 2
	}
	if m.BlankResult < 0 || m.Repeatability < 0 || m.Uncertainty < 0 {
		return errors.New("空白值、重复性和不确定度不可为负数")
	}
	return nil
}
func SortedMap(m map[string]float64) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
