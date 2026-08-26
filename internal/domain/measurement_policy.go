package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type MeasurementBasis struct {
	SampleCount    int      `json:"sample_count"`
	ReferenceCount int      `json:"reference_count"`
	ReferenceMean  float64  `json:"reference_mean"`
	ReferenceRange float64  `json:"reference_range"`
	SampleMinimum  float64  `json:"sample_minimum"`
	SampleMaximum  float64  `json:"sample_maximum"`
	Tolerance      float64  `json:"tolerance"`
	Reasons        []string `json:"reasons"`
}

func ValidateMeasurementForCase(c DatingCase, batch MeasurementBatch) (MeasurementBasis, error) {
	if err := ValidateMeasurement(batch); err != nil {
		return MeasurementBasis{}, err
	}
	basis := MeasurementBasis{SampleCount: len(batch.SampleResults), ReferenceCount: len(batch.ReferenceResults), Tolerance: batch.Tolerance}
	caseSamples := map[string]bool{}
	for _, id := range c.SampleIDs {
		caseSamples[id] = true
	}
	for sampleID, value := range batch.SampleResults {
		if !caseSamples[sampleID] {
			return basis, fmt.Errorf("测量结果样本 %s 不属于个案", sampleID)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return basis, fmt.Errorf("样本 %s 的结果不是有限数值", sampleID)
		}
	}
	for _, sampleID := range c.SampleIDs {
		if _, ok := batch.SampleResults[sampleID]; !ok {
			basis.Reasons = append(basis.Reasons, "样本缺少测量结果: "+sampleID)
		}
	}
	if len(batch.ReferenceResults) == 0 {
		return basis, errors.New("reference_results 必填")
	}
	refMin, refMax := batch.ReferenceResults[0], batch.ReferenceResults[0]
	sum := 0.0
	for i, value := range batch.ReferenceResults {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return basis, fmt.Errorf("reference_results[%d] 不是有限数值", i)
		}
		sum += value
		if value < refMin {
			refMin = value
		}
		if value > refMax {
			refMax = value
		}
	}
	basis.ReferenceMean = sum / float64(len(batch.ReferenceResults))
	basis.ReferenceRange = refMax - refMin
	keys := SortedMap(batch.SampleResults)
	if len(keys) > 0 {
		basis.SampleMinimum = batch.SampleResults[keys[0]]
		basis.SampleMaximum = basis.SampleMinimum
	}
	for _, key := range keys {
		value := batch.SampleResults[key]
		if value < basis.SampleMinimum {
			basis.SampleMinimum = value
		}
		if value > basis.SampleMaximum {
			basis.SampleMaximum = value
		}
	}
	if batch.Tolerance > 0 && basis.ReferenceRange > batch.Tolerance {
		basis.Reasons = append(basis.Reasons, fmt.Sprintf("标准物质极差 %.6g 超出容差 %.6g", basis.ReferenceRange, batch.Tolerance))
	}
	sort.Strings(basis.Reasons)
	return basis, nil
}

func MergeMeasurementBasis(batch MeasurementBatch, basis MeasurementBasis) MeasurementBatch {
	batch.GateReasons = append(batch.GateReasons, basis.Reasons...)
	sort.Strings(batch.GateReasons)
	if len(batch.GateReasons) > 0 {
		batch.GateDecision = "fail"
	}
	return batch
}
