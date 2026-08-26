package domain

import (
	"errors"
	"fmt"
	"sort"
)

func EvaluateRetestForDeviation(c DatingCase, deviation ContaminationDeviation, evidence RetestEvidence) (RetestEvidence, error) {
	if evidence.CertifiedReferenceValue == 0 && evidence.ReferenceCertifiedValue != 0 {
		evidence.CertifiedReferenceValue = evidence.ReferenceCertifiedValue
	}
	evidence.ReferenceCertifiedValue = 0
	if len(evidence.SampleReplicates) == 0 {
		if len(deviation.AffectedSampleIDs) > 1 {
			return evidence, errors.New("多样本偏差复测必须使用 sample_replicates 覆盖 affected_sample_ids")
		}
		return DefaultGatePolicy().EvaluateRetest(evidence)
	}
	evidence.Values = nil
	evidence.GateReasons = nil
	if evidence.InstrumentRunID == "" {
		return evidence, errors.New("复测 instrument_run_id 必填")
	}
	known := map[string]bool{}
	for _, id := range deviation.AffectedSampleIDs {
		known[id] = true
	}
	for id := range evidence.SampleReplicates {
		if !known[id] {
			return evidence, fmt.Errorf("复测样本 %s 不属于偏差影响范围", id)
		}
	}
	missing := []string{}
	for id := range known {
		if _, ok := evidence.SampleReplicates[id]; !ok {
			missing = append(missing, id)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return evidence, fmt.Errorf("复测未覆盖 affected_sample_ids: %v", missing)
	}
	mini := c
	mini.SampleIDs = append([]string(nil), deviation.AffectedSampleIDs...)
	batch := MeasurementBatch{BatchID: "retest-" + deviation.DeviationID, InstrumentRunID: evidence.InstrumentRunID, InstrumentRunSummary: "偏差定向复测", SampleReplicates: evidence.SampleReplicates, ReferenceResults: evidence.ReferenceResults, CertifiedReferenceValue: evidence.CertifiedReferenceValue, BlankResult: evidence.BlankResult, Uncertainty: evidence.Uncertainty, Tolerance: evidence.Tolerance}
	checked, err := EvaluateMeasurementBatch(mini, batch)
	if err != nil {
		return evidence, err
	}
	evidence.Repeatability = checked.Repeatability
	evidence.Tolerance = checked.Tolerance
	evidence.GateReasons = append([]string(nil), checked.GateReasons...)
	evidence.Pass = checked.GateDecision == "pass"
	return evidence, nil
}
