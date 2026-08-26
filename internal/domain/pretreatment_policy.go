package domain

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

type MaterialRule struct {
	MaterialType             string     `json:"material_type"`
	RequiredStepGroups       [][]string `json:"required_step_groups"`
	MinimumRemainingFraction float64    `json:"minimum_remaining_fraction"`
	MaximumRemainingFraction float64    `json:"maximum_remaining_fraction"`
}

type PretreatmentDecision struct {
	Complete          bool     `json:"complete"`
	MaterialType      string   `json:"material_type"`
	MassLoss          float64  `json:"mass_loss"`
	RemainingFraction float64  `json:"remaining_fraction"`
	MissingStepGroups []string `json:"missing_step_groups"`
	Reasons           []string `json:"reasons"`
}

func DefaultMaterialRules() map[string]MaterialRule {
	return map[string]MaterialRule{
		"wood":     {MaterialType: "wood", RequiredStepGroups: [][]string{{"acid wash", "酸洗"}}, MinimumRemainingFraction: 0.05, MaximumRemainingFraction: 1},
		"charcoal": {MaterialType: "charcoal", RequiredStepGroups: [][]string{{"acid wash", "酸洗"}, {"alkali wash", "碱洗"}}, MinimumRemainingFraction: 0.02, MaximumRemainingFraction: 1},
		"bone":     {MaterialType: "bone", RequiredStepGroups: [][]string{{"demineralization", "脱矿"}, {"gelatinization", "明胶化"}}, MinimumRemainingFraction: 0.01, MaximumRemainingFraction: 0.8},
		"shell":    {MaterialType: "shell", RequiredStepGroups: [][]string{{"surface removal", "去除表层"}, {"acid etch", "酸蚀"}}, MinimumRemainingFraction: 0.1, MaximumRemainingFraction: 1},
		"sediment": {MaterialType: "sediment", RequiredStepGroups: [][]string{{"sieving", "筛分"}}, MinimumRemainingFraction: 0.1, MaximumRemainingFraction: 1},
	}
}

func EvaluatePretreatment(materialType string, evidence PretreatmentEvidence) (PretreatmentDecision, error) {
	if err := ValidatePretreatment(evidence); err != nil {
		return PretreatmentDecision{}, err
	}
	material := strings.ToLower(strings.TrimSpace(materialType))
	rules := DefaultMaterialRules()
	rule, known := rules[material]
	if !known {
		rule = MaterialRule{MaterialType: material, RequiredStepGroups: [][]string{{"documented", "记录"}}, MinimumRemainingFraction: 0.01, MaximumRemainingFraction: 1}
	}
	decision := PretreatmentDecision{MaterialType: material, MassLoss: evidence.MassBefore - evidence.MassAfter, RemainingFraction: evidence.MassAfter / evidence.MassBefore}
	normalizedSteps := make(map[string]bool, len(evidence.Steps))
	for _, step := range evidence.Steps {
		value := strings.ToLower(strings.TrimSpace(step))
		if value == "" {
			return decision, errors.New("steps 不可包含空步骤")
		}
		normalizedSteps[value] = true
	}
	for _, alternatives := range rule.RequiredStepGroups {
		found := false
		for _, alternative := range alternatives {
			if normalizedSteps[strings.ToLower(alternative)] {
				found = true
				break
			}
		}
		if !found {
			decision.MissingStepGroups = append(decision.MissingStepGroups, strings.Join(alternatives, "/"))
		}
	}
	if len(decision.MissingStepGroups) > 0 {
		decision.Reasons = append(decision.Reasons, "缺少材料类型要求的前处理步骤")
	}
	if decision.RemainingFraction < rule.MinimumRemainingFraction {
		decision.Reasons = append(decision.Reasons, fmt.Sprintf("剩余质量比例 %.4f 低于下限 %.4f", decision.RemainingFraction, rule.MinimumRemainingFraction))
	}
	if decision.RemainingFraction > rule.MaximumRemainingFraction {
		decision.Reasons = append(decision.Reasons, fmt.Sprintf("剩余质量比例 %.4f 高于上限 %.4f", decision.RemainingFraction, rule.MaximumRemainingFraction))
	}
	if strings.TrimSpace(evidence.BlankControl) == "" {
		decision.Reasons = append(decision.Reasons, "空白对照记录缺失")
	}
	seenLots := map[string]bool{}
	for _, lot := range evidence.ReagentLots {
		lot = strings.TrimSpace(lot)
		if lot == "" {
			decision.Reasons = append(decision.Reasons, "试剂批号包含空值")
			continue
		}
		if seenLots[lot] {
			decision.Reasons = append(decision.Reasons, "试剂批号重复: "+lot)
		}
		seenLots[lot] = true
	}
	if math.IsNaN(decision.RemainingFraction) || math.IsInf(decision.RemainingFraction, 0) {
		return decision, errors.New("质量比例不是有限数值")
	}
	sort.Strings(decision.MissingStepGroups)
	sort.Strings(decision.Reasons)
	decision.Complete = len(decision.Reasons) == 0
	return decision, nil
}

func MaterialRuleNames() []string {
	rules := DefaultMaterialRules()
	names := make([]string, 0, len(rules))
	for name := range rules {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
