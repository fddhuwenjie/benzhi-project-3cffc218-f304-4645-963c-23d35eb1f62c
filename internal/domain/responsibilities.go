package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// NormalizeCaseIdentity 在建档落盘前生成唯一、稳定的标识基线。
func NormalizeCaseIdentity(c *DatingCase, creator string) error {
	c.CaseID = strings.TrimSpace(c.CaseID)
	c.SiteContext = strings.TrimSpace(c.SiteContext)
	c.DatingObjective = strings.TrimSpace(c.DatingObjective)
	creator = strings.TrimSpace(creator)
	var err error
	c.SampleIDs, err = normalizeUnique("sample_ids", c.SampleIDs)
	if err != nil {
		return err
	}
	c.Operators, err = normalizeUnique("operators", c.Operators)
	if err != nil {
		return err
	}
	if creator == "" {
		return errors.New("actor_id 必填")
	}
	if !contains(c.Operators, creator) {
		return errors.New("创建人必须属于已登记 operators")
	}
	if c.ResponsibilityMatrix != nil {
		matrix := *c.ResponsibilityMatrix
		matrix.SamplingHandoff, err = normalizeUnique("responsibility_matrix.sampling_handoff", matrix.SamplingHandoff)
		if err != nil {
			return err
		}
		matrix.Pretreatment, err = normalizeUnique("responsibility_matrix.pretreatment", matrix.Pretreatment)
		if err != nil {
			return err
		}
		matrix.Measurement, err = normalizeUnique("responsibility_matrix.measurement", matrix.Measurement)
		if err != nil {
			return err
		}
		for name, actors := range map[string][]string{"sampling_handoff": matrix.SamplingHandoff, "pretreatment": matrix.Pretreatment, "measurement": matrix.Measurement} {
			if len(actors) == 0 {
				return fmt.Errorf("responsibility_matrix.%s 至少包含一名责任人", name)
			}
			for _, actor := range actors {
				if !contains(c.Operators, actor) {
					return fmt.Errorf("职责成员 %s 不属于 operators", actor)
				}
			}
		}
		c.ResponsibilityMatrix = &matrix
	}
	return ValidateCaseIdentity(*c)
}

func normalizeUnique(field string, values []string) ([]string, error) {
	if len(values) == 0 {
		return nil, fmt.Errorf("%s 至少包含一项", field)
	}
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil, fmt.Errorf("%s 不可包含空值", field)
		}
		if seen[value] {
			return nil, fmt.Errorf("%s 规范化后标识 %s 重复", field, value)
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out, nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func ResponsibilityActors(c DatingCase, action string) []string {
	if c.ResponsibilityMatrix == nil {
		return c.Operators
	}
	switch action {
	case "custody":
		return c.ResponsibilityMatrix.SamplingHandoff
	case "pretreatment":
		return c.ResponsibilityMatrix.Pretreatment
	case "measurement", "deviation", "retest":
		return c.ResponsibilityMatrix.Measurement
	default:
		return c.Operators
	}
}
