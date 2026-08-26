package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type ConclusionReview struct {
	Decision               string                `json:"decision"`
	PublishedConclusion    string                `json:"published_conclusion,omitempty"`
	MeasurementUncertainty float64               `json:"measurement_uncertainty"`
	Rationale              string                `json:"rationale"`
	ReviewerID             string                `json:"reviewer_id"`
	ReviewedAt             time.Time             `json:"reviewed_at"`
	EvidenceRevision       int                   `json:"evidence_revision"`
	Findings               []ReviewFinding       `json:"findings,omitempty"`
	ResolutionReferences   []ResolutionReference `json:"resolution_references,omitempty"`
}
type ReviewFinding struct {
	FindingID        string `json:"finding_id"`
	EvidenceSection  string `json:"evidence_section"`
	Reason           string `json:"reason"`
	RequiredAction   string `json:"required_action"`
	Status           string `json:"status"`
	ResolutionDigest string `json:"resolution_digest,omitempty"`
}
type ResolutionReference struct {
	FindingID        string `json:"finding_id"`
	EvidenceDigest   string `json:"evidence_digest,omitempty"`
	EvidenceSummary  string `json:"evidence_summary,omitempty"`
	EvidenceRevision int    `json:"evidence_revision"`
}

func ValidateConclusionReview(c DatingCase, review ConclusionReview) error {
	if review.Decision != "approve" && review.Decision != "reject" {
		return errors.New("decision 必须为 approve 或 reject")
	}
	if strings.TrimSpace(review.ReviewerID) == "" {
		return errors.New("reviewer_id 必填")
	}
	if !IsIndependent(review.ReviewerID, c.Operators) {
		return errors.New("审核员必须独立于执行人员")
	}
	if review.MeasurementUncertainty < 0 {
		return errors.New("measurement_uncertainty 不可为负数")
	}
	if c.Measurement == nil {
		return errors.New("测量证据缺失")
	}
	if review.MeasurementUncertainty < c.Measurement.Uncertainty {
		return fmt.Errorf("复核不确定度 %.6g 不可低于测量记录 %.6g", review.MeasurementUncertainty, c.Measurement.Uncertainty)
	}
	if strings.TrimSpace(review.Rationale) == "" {
		return errors.New("rationale 必填")
	}
	if review.Decision == "approve" && strings.TrimSpace(review.PublishedConclusion) == "" {
		return errors.New("签发时 published_conclusion 必填")
	}
	if review.Decision == "reject" {
		if len(review.ResolutionReferences) > 0 {
			return errors.New("reject 不可包含 resolution_references")
		}
		if len(review.Findings) == 0 && review.EvidenceRevision > 0 {
			return errors.New("reject 必须包含至少一项 findings")
		}
		seen := map[string]bool{}
		for i, finding := range review.Findings {
			if strings.TrimSpace(finding.FindingID) == "" || strings.TrimSpace(finding.EvidenceSection) == "" || strings.TrimSpace(finding.Reason) == "" || strings.TrimSpace(finding.RequiredAction) == "" {
				return fmt.Errorf("findings[%d] 的 finding_id、evidence_section、reason 和 required_action 必填", i)
			}
			if seen[finding.FindingID] {
				return fmt.Errorf("finding_id %s 重复", finding.FindingID)
			}
			seen[finding.FindingID] = true
			if finding.Status != "open" && finding.Status != "closed" {
				return fmt.Errorf("驳回事项 %s 状态无效", finding.FindingID)
			}
		}
	}
	if review.Decision == "approve" && len(review.Findings) > 0 {
		return errors.New("approve 不可包含 findings")
	}
	if review.ReviewedAt.IsZero() {
		return errors.New("reviewed_at 缺失")
	}
	return nil
}

func ValidateAndCloseLatestFindings(c *DatingCase, references []ResolutionReference) error {
	if len(c.Reviews) == 0 || c.Reviews[len(c.Reviews)-1].Decision != "reject" {
		if len(references) > 0 {
			return errors.New("没有可引用的最近驳回事项")
		}
		return nil
	}
	latest := &c.Reviews[len(c.Reviews)-1]
	wanted := map[string]*ReviewFinding{}
	for i := range latest.Findings {
		wanted[latest.Findings[i].FindingID] = &latest.Findings[i]
	}
	seen := map[string]bool{}
	for i := range references {
		reference := &references[i]
		finding, ok := wanted[reference.FindingID]
		if !ok {
			return fmt.Errorf("resolution_references[%d] 引用未知事项 %s", i, reference.FindingID)
		}
		if seen[reference.FindingID] {
			return fmt.Errorf("驳回事项 %s 重复引用", reference.FindingID)
		}
		seen[reference.FindingID] = true
		if strings.TrimSpace(reference.EvidenceDigest) == "" {
			reference.EvidenceDigest = reference.EvidenceSummary
		}
		reference.EvidenceDigest = strings.TrimSpace(reference.EvidenceDigest)
		reference.EvidenceSummary = ""
		if reference.EvidenceDigest == "" {
			return fmt.Errorf("驳回事项 %s 的 evidence_digest 为空", reference.FindingID)
		}
		if reference.EvidenceRevision != c.Revision {
			return fmt.Errorf("驳回事项 %s 的 evidence_revision %d 与当前证据 revision %d 不匹配", reference.FindingID, reference.EvidenceRevision, c.Revision)
		}
		finding.Status = "closed"
		finding.ResolutionDigest = reference.EvidenceDigest
	}
	missing := []string{}
	for id := range wanted {
		if !seen[id] {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Errorf("未覆盖最近驳回事项: %v", missing)
	}
	return nil
}

func LatestReview(c DatingCase) (ConclusionReview, bool) {
	if len(c.Reviews) == 0 {
		return ConclusionReview{}, false
	}
	return c.Reviews[len(c.Reviews)-1], true
}

func ValidateReviewHistory(c DatingCase) error {
	approved := false
	for index, review := range c.Reviews {
		if err := ValidateConclusionReview(c, review); err != nil {
			return fmt.Errorf("reviews[%d]: %w", index, err)
		}
		if approved {
			return errors.New("签发后不可追加复核记录")
		}
		if review.Decision == "approve" {
			approved = true
		}
	}
	if c.State == Approved || c.State == Archived {
		latest, ok := LatestReview(c)
		if !ok || latest.Decision != "approve" {
			return errors.New("已签发状态缺少 approve 复核记录")
		}
		if latest.ReviewerID != c.ReviewerID {
			return errors.New("末次复核员与 reviewer_id 不一致")
		}
	}
	return nil
}
