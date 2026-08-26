package domain

import (
	"fmt"
	"sort"
)

type EligibilityCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}
type EligibilityReport struct {
	Eligible        bool               `json:"eligible"`
	State           State              `json:"state"`
	Revision        int                `json:"revision"`
	Checks          []EligibilityCheck `json:"checks"`
	BlockingReasons []string           `json:"blocking_reasons"`
}

func EvaluateApprovalEligibility(c DatingCase) EligibilityReport {
	report := EligibilityReport{State: c.State, Revision: c.Revision}
	add := func(name string, passed bool, detail string) {
		report.Checks = append(report.Checks, EligibilityCheck{Name: name, Passed: passed, Detail: detail})
		if !passed {
			report.BlockingReasons = append(report.BlockingReasons, detail)
		}
	}
	add("state", c.State == MeasurementVerified || c.State == DeviationResolved, fmt.Sprintf("当前状态 %s 必须为 measurement_verified 或 deviation_resolved", c.State))
	custodies := CustodyRecords(c)
	add("custody", len(custodies) > 0 && custodies[0].BaselineDigest != "", "来源交接基线必须存在且带摘要")
	pretreatmentComplete := len(c.Pretreatments) > 0
	if !pretreatmentComplete {
		pretreatmentComplete = c.Pretreatment != nil && c.Pretreatment.Complete
	}
	add("pretreatment", pretreatmentComplete, "前处理证据必须通过材料规则核验")
	add("measurement", c.Measurement != nil, "测量批次及原始门禁依据必须存在")
	gatePassed := c.Measurement != nil && c.Measurement.GateDecision == "pass"
	gateResolved := c.Measurement != nil && c.Measurement.GateDecision == "fail" && c.State == DeviationResolved
	add("measurement_gate", gatePassed || gateResolved, "失败测量门禁必须通过偏差闭环解决")
	add("deviations", c.OpenDeviations() == 0, "全部污染偏差必须关闭")
	retestsPassed := true
	for _, deviation := range c.Deviations {
		if deviation.Status != "closed" || deviation.RetestEvidence == nil || !deviation.RetestEvidence.Pass {
			retestsPassed = false
			break
		}
	}
	add("retests", retestsPassed, "每个偏差必须具有达标的定向复测证据")
	sort.Strings(report.BlockingReasons)
	report.Eligible = len(report.BlockingReasons) == 0
	return report
}

func (r EligibilityReport) Error() error {
	if r.Eligible {
		return nil
	}
	return fmt.Errorf("个案不具备签发资格: %v", r.BlockingReasons)
}
