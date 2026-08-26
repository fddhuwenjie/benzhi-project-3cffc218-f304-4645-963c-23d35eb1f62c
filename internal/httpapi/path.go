package httpapi

import (
	"errors"
	"net/url"
	"strings"
)

type casePath struct {
	CaseID      string
	Action      string
	DeviationID string
	IsRetest    bool
}

func parseCasePath(path string) (casePath, error) {
	cleaned := strings.Trim(path, "/")
	parts := strings.Split(cleaned, "/")
	if len(parts) < 3 || parts[0] != "v1" || parts[1] != "cases" {
		return casePath{}, errors.New("路由不存在")
	}
	caseID, err := url.PathUnescape(parts[2])
	if err != nil || strings.TrimSpace(caseID) == "" || strings.Contains(caseID, "/") {
		return casePath{}, errors.New("case_id 无效")
	}
	result := casePath{CaseID: caseID}
	switch len(parts) {
	case 3:
		return result, nil
	case 4:
		allowed := map[string]bool{"custody": true, "pretreatment": true, "measurement": true, "deviations": true, "approve": true, "archive": true, "events": true, "evidence": true, "integrity": true}
		if !allowed[parts[3]] {
			return casePath{}, errors.New("路由不存在")
		}
		result.Action = parts[3]
		return result, nil
	case 6:
		if parts[3] != "deviations" || parts[5] != "retest" {
			return casePath{}, errors.New("路由不存在")
		}
		deviationID, err := url.PathUnescape(parts[4])
		if err != nil || strings.TrimSpace(deviationID) == "" || strings.Contains(deviationID, "/") {
			return casePath{}, errors.New("deviation_id 无效")
		}
		result.Action = "deviations"
		result.DeviationID = deviationID
		result.IsRetest = true
		return result, nil
	default:
		return casePath{}, errors.New("路由不存在")
	}
}
