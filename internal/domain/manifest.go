package domain

import (
	"errors"
	"sort"
	"time"
)

type ManifestSampleResult struct {
	SampleID string  `json:"sample_id"`
	Value    float64 `json:"value"`
}

type ManifestDeviation struct {
	DeviationID       string   `json:"deviation_id"`
	TriggerType       string   `json:"trigger_type"`
	AffectedSampleIDs []string `json:"affected_sample_ids"`
	Severity          string   `json:"severity"`
	Status            string   `json:"status"`
	RetestPass        bool     `json:"retest_pass"`
}

type ManifestEvent struct {
	Revision       int       `json:"revision"`
	EventType      string    `json:"event_type"`
	ActorID        string    `json:"actor_id"`
	RequestID      string    `json:"request_id"`
	OccurredAt     time.Time `json:"occurred_at"`
	PayloadDigest  string    `json:"payload_digest"`
	PreviousDigest string    `json:"previous_digest"`
	EventDigest    string    `json:"event_digest"`
}

type EvidenceManifest struct {
	ManifestVersion     string                 `json:"manifest_version"`
	CaseID              string                 `json:"case_id"`
	State               State                  `json:"state"`
	Revision            int                    `json:"revision"`
	SiteContext         string                 `json:"site_context"`
	DatingObjective     string                 `json:"dating_objective"`
	SampleIDs           []string               `json:"sample_ids"`
	Operators           []string               `json:"operators"`
	ReviewerID          string                 `json:"reviewer_id"`
	PublishedConclusion string                 `json:"published_conclusion"`
	ReviewedUncertainty float64                `json:"reviewed_uncertainty"`
	ReviewDigest        string                 `json:"review_digest"`
	BaselineDigest      string                 `json:"baseline_digest"`
	PretreatmentDigest  string                 `json:"pretreatment_digest"`
	MeasurementDigest   string                 `json:"measurement_digest"`
	SampleResults       []ManifestSampleResult `json:"sample_results"`
	GateDecision        string                 `json:"gate_decision"`
	GateReasons         []string               `json:"gate_reasons"`
	Deviations          []ManifestDeviation    `json:"deviations"`
	Events              []ManifestEvent        `json:"events"`
	CreatedAt           time.Time              `json:"created_at"`
	ArchivedAt          time.Time              `json:"archived_at"`
	FinalDigest         string                 `json:"final_digest"`
	ManifestDigest      string                 `json:"manifest_digest"`
	SectionDigests      map[string]string      `json:"section_digests"`
	EventChainHead      string                 `json:"event_chain_head"`
	SnapshotRevision    int                    `json:"snapshot_revision"`
}

func BuildManifest(c DatingCase, events []AuditEvent) (EvidenceManifest, error) {
	if err := ValidateArchive(c); err != nil {
		return EvidenceManifest{}, err
	}
	if !VerifyChain(events) {
		return EvidenceManifest{}, errors.New("事件摘要链无效")
	}
	manifest := EvidenceManifest{
		ManifestVersion: "chronogate-evidence-v1", CaseID: c.CaseID, State: c.State,
		Revision: c.Revision, SiteContext: c.SiteContext, DatingObjective: c.DatingObjective,
		SampleIDs: append([]string(nil), c.SampleIDs...), Operators: append([]string(nil), c.Operators...),
		ReviewerID: c.ReviewerID, GateDecision: c.Measurement.GateDecision,
		GateReasons: append([]string(nil), c.Measurement.GateReasons...), CreatedAt: c.CreatedAt,
		ArchivedAt: *c.ArchivedAt, FinalDigest: c.FinalDigest,
	}
	custodies := CustodyRecords(c)
	manifest.BaselineDigest = custodies[0].BaselineDigest
	if len(c.Pretreatments) > 0 {
		manifest.PretreatmentDigest = Digest(c.Pretreatments)
	} else {
		manifest.PretreatmentDigest = Digest(c.Pretreatment)
	}
	manifest.MeasurementDigest = Digest(c.Measurement)
	latest, _ := LatestReview(c)
	manifest.PublishedConclusion = latest.PublishedConclusion
	manifest.ReviewedUncertainty = latest.MeasurementUncertainty
	manifest.ReviewDigest = Digest(c.Reviews)
	sort.Strings(manifest.SampleIDs)
	sort.Strings(manifest.Operators)
	sort.Strings(manifest.GateReasons)
	for _, sampleID := range SortedMap(c.Measurement.SampleResults) {
		manifest.SampleResults = append(manifest.SampleResults, ManifestSampleResult{SampleID: sampleID, Value: c.Measurement.SampleResults[sampleID]})
	}
	for _, deviation := range c.Deviations {
		item := ManifestDeviation{DeviationID: deviation.DeviationID, TriggerType: deviation.TriggerType, Severity: deviation.Severity, Status: deviation.Status, AffectedSampleIDs: append([]string(nil), deviation.AffectedSampleIDs...)}
		sort.Strings(item.AffectedSampleIDs)
		item.RetestPass = deviation.RetestEvidence != nil && deviation.RetestEvidence.Pass
		manifest.Deviations = append(manifest.Deviations, item)
	}
	sort.Slice(manifest.Deviations, func(i, j int) bool { return manifest.Deviations[i].DeviationID < manifest.Deviations[j].DeviationID })
	for _, event := range events {
		manifest.Events = append(manifest.Events, ManifestEvent{Revision: event.Revision, EventType: event.EventType, ActorID: event.ActorID, RequestID: event.RequestID, OccurredAt: event.OccurredAt, PayloadDigest: event.PayloadDigest, PreviousDigest: event.PreviousDigest, EventDigest: event.EventDigest})
	}
	manifest.SectionDigests = EvidenceSectionDigests(c)
	manifest.SectionDigests["event_chain"] = Digest(manifest.Events)
	manifest.EventChainHead = events[len(events)-1].EventDigest
	manifest.SnapshotRevision = c.Revision
	manifest.ManifestDigest = Digest(manifestWithoutDigest(manifest))
	return manifest, nil
}

func manifestWithoutDigest(m EvidenceManifest) EvidenceManifest { m.ManifestDigest = ""; return m }

func VerifyManifest(m EvidenceManifest) bool {
	if m.ManifestVersion != "chronogate-evidence-v1" || m.ManifestDigest == "" {
		return false
	}
	return Digest(manifestWithoutDigest(m)) == m.ManifestDigest
}
