package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

const MeasurementRuleVersion = "measurement-gate/v2"

func EvaluateMeasurementBatch(c DatingCase, batch MeasurementBatch) (MeasurementBatch, error) {
	if len(batch.SampleReplicates) == 0 && len(batch.ReplicateValues) > 0 {
		batch.SampleReplicates = batch.ReplicateValues
	}
	batch.ReplicateValues = nil
	if batch.CertifiedReferenceValue == 0 && batch.ReferenceCertifiedValue != 0 {
		batch.CertifiedReferenceValue = batch.ReferenceCertifiedValue
	}
	batch.ReferenceCertifiedValue = 0
	if len(batch.SampleReplicates) == 0 {
		basis, err := ValidateMeasurementForCase(c, batch)
		if err != nil {
			return batch, err
		}
		batch = DefaultGatePolicy().Evaluate(batch)
		batch = MergeMeasurementBasis(batch, basis)
		batch.RuleVersion = "measurement-gate/legacy-v1"
		batch.Thresholds = thresholds(batch.Tolerance)
		return batch, nil
	}
	batch.SampleStatistics = nil
	batch.GateReasons = nil
	batch.BatchID = strings.TrimSpace(batch.BatchID)
	batch.InstrumentRunID = strings.TrimSpace(batch.InstrumentRunID)
	batch.InstrumentRunSummary = strings.TrimSpace(batch.InstrumentRunSummary)
	if batch.BatchID == "" || batch.InstrumentRunID == "" {
		return batch, errors.New("batch_id 和 instrument_run_id 必填")
	}
	if batch.InstrumentRunSummary == "" {
		return batch, errors.New("instrument_run_summary 必填")
	}
	if batch.CertifiedReferenceValue == 0 {
		return batch, errors.New("certified_reference_value 必填且必须为非零有限数值")
	}
	if math.IsNaN(batch.Tolerance) || math.IsInf(batch.Tolerance, 0) {
		return batch, errors.New("tolerance 必须为有限数值")
	}
	if batch.Tolerance <= 0 {
		batch.Tolerance = DefaultGatePolicy().DefaultTolerance
	}
	batch.Thresholds = thresholds(batch.Tolerance)
	batch.RuleVersion = MeasurementRuleVersion
	known := map[string]bool{}
	for _, id := range c.SampleIDs {
		known[id] = true
	}
	reasons := []string{}
	batch.SampleResults = map[string]float64{}
	maximumRepeatability := 0.0
	for sampleID, values := range batch.SampleReplicates {
		if !known[sampleID] {
			return batch, fmt.Errorf("测量样本 %s 不属于个案", sampleID)
		}
		stat, err := sampleStatistics(sampleID, values)
		if err != nil {
			return batch, err
		}
		batch.SampleStatistics = append(batch.SampleStatistics, stat)
		batch.SampleResults[sampleID] = stat.Mean
		if stat.Count < batch.Thresholds.MinimumReplicates {
			reasons = append(reasons, fmt.Sprintf("样本 %s 重复值数量 %d 少于 %d", sampleID, stat.Count, batch.Thresholds.MinimumReplicates))
		}
		if stat.Repeatability > batch.Thresholds.RepeatabilityMax {
			reasons = append(reasons, fmt.Sprintf("样本 %s 重复性 %.6g 超出阈值 %.6g", sampleID, stat.Repeatability, batch.Thresholds.RepeatabilityMax))
		}
		if stat.Repeatability > maximumRepeatability {
			maximumRepeatability = stat.Repeatability
		}
	}
	for _, id := range c.SampleIDs {
		if _, ok := batch.SampleReplicates[id]; !ok {
			reasons = append(reasons, "样本覆盖缺失: "+id)
		}
	}
	sort.Slice(batch.SampleStatistics, func(i, j int) bool { return batch.SampleStatistics[i].SampleID < batch.SampleStatistics[j].SampleID })
	batch.Repeatability = maximumRepeatability
	if len(batch.ReferenceResults) == 0 {
		return batch, errors.New("reference_results 必填")
	}
	reference, err := sampleStatistics("reference", batch.ReferenceResults)
	if err != nil {
		return batch, err
	}
	batch.ReferenceMean, batch.ReferenceRange = reference.Mean, reference.Range
	batch.ReferenceBias = math.Abs(reference.Mean - batch.CertifiedReferenceValue)
	if reference.Count < batch.Thresholds.MinimumReplicates {
		reasons = append(reasons, fmt.Sprintf("标准物质重复值数量 %d 少于 %d", reference.Count, batch.Thresholds.MinimumReplicates))
	}
	if batch.ReferenceBias > batch.Thresholds.ReferenceBiasMax {
		reasons = append(reasons, fmt.Sprintf("标准物质偏差 %.6g 超出阈值 %.6g", batch.ReferenceBias, batch.Thresholds.ReferenceBiasMax))
	}
	if batch.ReferenceRange > batch.Thresholds.ReferenceRangeMax {
		reasons = append(reasons, fmt.Sprintf("标准物质极差 %.6g 超出阈值 %.6g", batch.ReferenceRange, batch.Thresholds.ReferenceRangeMax))
	}
	for name, value := range map[string]float64{"blank_result": batch.BlankResult, "uncertainty": batch.Uncertainty, "certified_reference_value": batch.CertifiedReferenceValue} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return batch, fmt.Errorf("%s 必须为有限数值", name)
		}
	}
	if batch.BlankResult < 0 || batch.BlankResult > batch.Thresholds.BlankMaximum {
		reasons = append(reasons, fmt.Sprintf("空白值 %.6g 超出范围 [0, %.6g]", batch.BlankResult, batch.Thresholds.BlankMaximum))
	}
	if batch.Uncertainty < 0 || batch.Uncertainty > batch.Thresholds.UncertaintyMax {
		reasons = append(reasons, fmt.Sprintf("不确定度 %.6g 超出范围 [0, %.6g]", batch.Uncertainty, batch.Thresholds.UncertaintyMax))
	}
	batch.GateReasons = uniqueSorted(reasons)
	if len(batch.GateReasons) == 0 {
		batch.GateDecision = "pass"
	} else {
		batch.GateDecision = "fail"
	}
	return batch, nil
}

func thresholds(tolerance float64) MeasurementThresholds {
	return MeasurementThresholds{MinimumReplicates: 2, BlankMaximum: tolerance, RepeatabilityMax: tolerance, ReferenceBiasMax: tolerance, ReferenceRangeMax: tolerance, UncertaintyMax: DefaultGatePolicy().MaxUncertainty}
}

func sampleStatistics(sampleID string, values []float64) (SampleMeasurementStatistics, error) {
	if len(values) == 0 {
		return SampleMeasurementStatistics{}, fmt.Errorf("样本 %s 重复值不可为空", sampleID)
	}
	minimum, maximum, sum := values[0], values[0], 0.0
	for i, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return SampleMeasurementStatistics{}, fmt.Errorf("样本 %s 重复值[%d] 不是有限数值", sampleID, i)
		}
		sum += value
		if value < minimum {
			minimum = value
		}
		if value > maximum {
			maximum = value
		}
	}
	rangeValue := maximum - minimum
	return SampleMeasurementStatistics{SampleID: sampleID, Mean: sum / float64(len(values)), Range: rangeValue, Repeatability: rangeValue, Count: len(values)}, nil
}

func AutomaticDeviations(c DatingCase, batch MeasurementBatch) []ContaminationDeviation {
	if batch.GateDecision != "fail" {
		return nil
	}
	groups := map[string]map[string]bool{}
	all := map[string]bool{}
	for _, id := range c.SampleIDs {
		all[id] = true
	}
	add := func(typ string, affected map[string]bool) {
		if groups[typ] == nil {
			groups[typ] = map[string]bool{}
		}
		for id := range affected {
			groups[typ][id] = true
		}
	}
	if batch.BlankResult < 0 || batch.BlankResult > batch.Thresholds.BlankMaximum {
		add("blank_anomaly", all)
	}
	measured := map[string]bool{}
	for _, stat := range batch.SampleStatistics {
		measured[stat.SampleID] = true
		if stat.Count < batch.Thresholds.MinimumReplicates || stat.Repeatability > batch.Thresholds.RepeatabilityMax {
			add("repeatability_anomaly", map[string]bool{stat.SampleID: true})
		}
	}
	missing := map[string]bool{}
	for _, id := range c.SampleIDs {
		if !measured[id] {
			missing[id] = true
		}
	}
	if len(missing) > 0 {
		add("sample_coverage_anomaly", missing)
	}
	if len(batch.ReferenceResults) < batch.Thresholds.MinimumReplicates || batch.ReferenceBias > batch.Thresholds.ReferenceBiasMax || batch.ReferenceRange > batch.Thresholds.ReferenceRangeMax {
		add("reference_anomaly", all)
	}
	if batch.Uncertainty < 0 || batch.Uncertainty > batch.Thresholds.UncertaintyMax {
		add("measurement_tolerance", all)
	}
	types := make([]string, 0, len(groups))
	for typ := range groups {
		types = append(types, typ)
	}
	sort.Strings(types)
	out := []ContaminationDeviation{}
	for _, typ := range types {
		ids := []string{}
		for id := range groups[typ] {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		key := Digest(struct {
			CaseID, BatchID, Trigger string
			Samples                  []string
		}{c.CaseID, batch.BatchID, typ, ids})
		out = append(out, ContaminationDeviation{DeviationID: "auto-" + key[:16], TriggerType: typ, AffectedSampleIDs: ids, Severity: "high", Status: "open", Source: "automatic", SourceBatchID: batch.BatchID, TriggerBasisDigest: Digest(batch.GateReasons), BusinessKey: key, Blocking: true})
	}
	return out
}
