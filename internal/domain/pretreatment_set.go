package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
)

func EvaluatePretreatmentSet(c DatingCase, evidence []SamplePretreatmentEvidence) ([]SamplePretreatmentEvidence, error) {
	known := map[string]bool{}
	for _, id := range c.SampleIDs {
		known[id] = true
	}
	seen := map[string]bool{}
	problems := []string{}
	for i := range evidence {
		e := &evidence[i]
		e.MaterialType = ""
		e.RuleName = ""
		e.MassLoss = 0
		e.RemainingFraction = 0
		e.NormalizedLots = nil
		e.MissingStepGroups = nil
		e.Reasons = nil
		e.Complete = false
		e.SampleID = strings.TrimSpace(e.SampleID)
		if !known[e.SampleID] {
			problems = append(problems, fmt.Sprintf("样本 %s 不属于个案", e.SampleID))
			continue
		}
		if seen[e.SampleID] {
			problems = append(problems, fmt.Sprintf("样本 %s 前处理证据重复", e.SampleID))
			continue
		}
		seen[e.SampleID] = true
		custody, ok := CustodyBySample(c, e.SampleID)
		if !ok {
			problems = append(problems, fmt.Sprintf("样本 %s 缺少冻结交接基线", e.SampleID))
			continue
		}
		e.MaterialType = strings.ToLower(strings.TrimSpace(custody.MaterialType))
		e.RuleName = "material/" + e.MaterialType + "/v1"
		stepNames := make([]string, 0, len(e.Steps))
		allLots := []string{}
		for stepIndex := range e.Steps {
			step := &e.Steps[stepIndex]
			if strings.TrimSpace(step.Name) == "" {
				step.Name = step.StepName
			}
			step.StepName = ""
			if step.StartedAt.IsZero() && step.StartTime != nil {
				step.StartedAt = *step.StartTime
			}
			if step.EndedAt.IsZero() && step.EndTime != nil {
				step.EndedAt = *step.EndTime
			}
			step.StartTime = nil
			step.EndTime = nil
			step.Name = strings.TrimSpace(step.Name)
			stepNames = append(stepNames, step.Name)
			if step.Name == "" {
				e.Reasons = append(e.Reasons, fmt.Sprintf("steps[%d].name 为空", stepIndex))
			}
			if step.StartedAt.IsZero() || step.EndedAt.IsZero() {
				e.Reasons = append(e.Reasons, fmt.Sprintf("步骤 %s 的开始和结束时间必填", step.Name))
			} else if step.EndedAt.Before(step.StartedAt) {
				e.Reasons = append(e.Reasons, fmt.Sprintf("步骤 %s 结束时间早于开始时间", step.Name))
			}
			lotSeen := map[string]bool{}
			for lotIndex, lot := range step.ReagentLots {
				lot = strings.TrimSpace(lot)
				step.ReagentLots[lotIndex] = lot
				if lot == "" {
					e.Reasons = append(e.Reasons, fmt.Sprintf("步骤 %s 包含空试剂批号", step.Name))
					continue
				}
				if lotSeen[lot] {
					e.Reasons = append(e.Reasons, fmt.Sprintf("步骤 %s 内试剂批号 %s 重复", step.Name, lot))
				}
				lotSeen[lot] = true
				allLots = append(allLots, lot)
			}
			sort.Strings(step.ReagentLots)
		}
		for _, lot := range e.ReagentLots {
			lot = strings.TrimSpace(lot)
			if lot == "" {
				e.Reasons = append(e.Reasons, "reagent_lots 包含空批号")
			} else {
				allLots = append(allLots, lot)
			}
		}
		e.ReagentLots = nil
		if math.IsNaN(e.MassBefore) || math.IsInf(e.MassBefore, 0) || math.IsNaN(e.MassAfter) || math.IsInf(e.MassAfter, 0) {
			e.Reasons = append(e.Reasons, "处理质量必须为有限数值")
		}
		allLots = uniqueSorted(allLots)
		legacy := PretreatmentEvidence{Steps: stepNames, BlankControl: strings.TrimSpace(e.BlankControl), ReagentLots: allLots, MassBefore: e.MassBefore, MassAfter: e.MassAfter}
		decision, err := EvaluatePretreatment(e.MaterialType, legacy)
		if err != nil {
			e.Reasons = append(e.Reasons, err.Error())
		} else {
			e.MassLoss, e.RemainingFraction = decision.MassLoss, decision.RemainingFraction
			e.MissingStepGroups = decision.MissingStepGroups
			e.Reasons = append(e.Reasons, decision.Reasons...)
		}
		e.NormalizedLots = append([]string(nil), allLots...)
		sort.Strings(e.NormalizedLots)
		e.Reasons = uniqueSorted(e.Reasons)
		e.Complete = len(e.Reasons) == 0
		if !e.Complete {
			problems = append(problems, fmt.Sprintf("样本 %s: %s", e.SampleID, strings.Join(e.Reasons, "；")))
		}
	}
	for _, id := range c.SampleIDs {
		if !seen[id] {
			problems = append(problems, fmt.Sprintf("样本 %s 缺少前处理证据", id))
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return nil, fmt.Errorf("前处理证据不完整: %s", strings.Join(problems, " | "))
	}
	sort.Slice(evidence, func(i, j int) bool { return evidence[i].SampleID < evidence[j].SampleID })
	return evidence, nil
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, value := range values {
		if value != "" && !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	sort.Strings(out)
	return out
}
