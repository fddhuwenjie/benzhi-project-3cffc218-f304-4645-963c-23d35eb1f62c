package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

func StateRank(state State) int {
	switch state {
	case Draft:
		return 1
	case BaselineLocked:
		return 2
	case PretreatmentVerified:
		return 3
	case MeasurementVerified:
		return 4
	case DeviationResolved:
		return 5
	case Approved:
		return 6
	case Archived:
		return 7
	default:
		return 0
	}
}

func ValidateSnapshot(c DatingCase) error {
	if err := ValidateCaseIdentity(c); err != nil {
		return err
	}
	if StateRank(c.State) == 0 {
		return fmt.Errorf("未知个案状态 %q", c.State)
	}
	minimumRevision := map[State]int{Draft: 1, BaselineLocked: 2, PretreatmentVerified: 3, MeasurementVerified: 4, DeviationResolved: 5, Approved: 5, Archived: 6}
	if c.Revision < minimumRevision[c.State] {
		return fmt.Errorf("revision %d 不足以支持状态 %s", c.Revision, c.State)
	}
	if c.CreatedAt.IsZero() {
		return errors.New("created_at 缺失")
	}
	if StateRank(c.State) >= StateRank(BaselineLocked) {
		records := CustodyRecords(c)
		if len(records) == 0 {
			return errors.New("基线状态缺少 custody")
		}
		storedBaseline := records[0].BaselineDigest
		if len(c.Custodies) == 0 && c.Custody != nil && c.Custody.SampleDigest == "" {
			legacy := *c.Custody
			legacy.BaselineDigest = ""
			legacy.SampleDigest = ""
			if storedBaseline == "" || Digest(legacy) != storedBaseline {
				return errors.New("baseline_digest 与交接证据不匹配")
			}
		} else {
			storedSamples := map[string]string{}
			for _, record := range records {
				storedSamples[record.SampleID] = record.SampleDigest
			}
			normalized, baseline, err := NormalizeCustodySet(c, records, len(records) > 1)
			if err != nil {
				return err
			}
			if storedBaseline == "" || storedBaseline != baseline {
				return errors.New("baseline_digest 与交接证据不匹配")
			}
			for _, record := range normalized {
				if storedSamples[record.SampleID] != record.SampleDigest {
					return fmt.Errorf("样本 %s 的 sample_digest 与交接证据不匹配", record.SampleID)
				}
			}
		}
	} else if c.Custody != nil || len(c.Custodies) > 0 {
		return errors.New("draft 状态不可包含冻结基线")
	}
	if StateRank(c.State) >= StateRank(PretreatmentVerified) {
		if len(c.Pretreatments) > 0 {
			copied := make([]SamplePretreatmentEvidence, len(c.Pretreatments))
			for i, item := range c.Pretreatments {
				copied[i] = item
				copied[i].Steps = append([]PretreatmentStep(nil), item.Steps...)
				for j := range copied[i].Steps {
					copied[i].Steps[j].ReagentLots = append([]string(nil), item.Steps[j].ReagentLots...)
				}
				copied[i].ReagentLots = append([]string(nil), item.ReagentLots...)
				copied[i].NormalizedLots = append([]string(nil), item.NormalizedLots...)
				copied[i].MissingStepGroups = append([]string(nil), item.MissingStepGroups...)
				copied[i].Reasons = append([]string(nil), item.Reasons...)
			}
			if _, err := EvaluatePretreatmentSet(c, copied); err != nil {
				return err
			}
		} else {
			if c.Pretreatment == nil || !c.Pretreatment.Complete {
				return errors.New("前处理状态缺少完整证据")
			}
			if err := ValidatePretreatment(*c.Pretreatment); err != nil {
				return err
			}
		}
	} else if c.Pretreatment != nil || len(c.Pretreatments) > 0 {
		return errors.New("当前状态不可包含前处理核验结果")
	}
	if StateRank(c.State) >= StateRank(MeasurementVerified) {
		if c.Measurement == nil {
			return errors.New("测量状态缺少批次证据")
		}
		if len(c.Measurement.SampleReplicates) > 0 {
			recomputed, err := EvaluateMeasurementBatch(c, *c.Measurement)
			if err != nil {
				return err
			}
			if Digest(recomputed) != Digest(*c.Measurement) {
				return errors.New("测量统计或门禁判定与原始值复算不一致")
			}
		} else if _, err := ValidateMeasurementForCase(c, *c.Measurement); err != nil {
			return err
		}
		if c.Measurement.GateDecision != "pass" && c.Measurement.GateDecision != "fail" {
			return errors.New("gate_decision 必须为 pass 或 fail")
		}
	} else if c.Measurement != nil {
		return errors.New("当前状态不可包含测量核验结果")
	}
	if err := validateDeviationSet(c); err != nil {
		return err
	}
	if err := ValidateReviewHistory(c); err != nil {
		return err
	}
	if c.State == DeviationResolved && len(c.Deviations) == 0 {
		return errors.New("deviation_resolved 状态必须存在已关闭偏差")
	}
	if StateRank(c.State) >= StateRank(Approved) {
		if c.ReviewerID == "" {
			return errors.New("已签发状态缺少 reviewer_id")
		}
		if !IsIndependent(c.ReviewerID, c.Operators) {
			return errors.New("reviewer_id 与执行人员未职责分离")
		}
		if err := EvidenceReady(c); err != nil {
			return err
		}
	} else if c.ReviewerID != "" {
		return errors.New("签发前不可设置 reviewer_id")
	}
	if c.State == Archived {
		if c.ArchivedAt == nil || c.ArchivedAt.IsZero() {
			return errors.New("归档状态缺少 archived_at")
		}
		if c.ArchivedAt.Before(c.CreatedAt) {
			return errors.New("archived_at 早于 created_at")
		}
		if c.FinalDigest == "" {
			return errors.New("归档状态缺少 final_digest")
		}
		if c.ManifestDigest == "" {
			return errors.New("归档状态缺少 manifest_digest")
		}
	} else {
		if c.ArchivedAt != nil {
			return errors.New("非归档状态不可设置 archived_at")
		}
		if c.FinalDigest != "" {
			return errors.New("非归档状态不可设置 final_digest")
		}
		if c.ManifestDigest != "" {
			return errors.New("非归档状态不可设置 manifest_digest")
		}
	}
	return nil
}

func validateDeviationSet(c DatingCase) error {
	seen := map[string]bool{}
	businessKeys := map[string]bool{}
	for _, deviation := range c.Deviations {
		if deviation.DeviationID == "" {
			return errors.New("deviation_id 缺失")
		}
		if seen[deviation.DeviationID] {
			return fmt.Errorf("deviation_id %s 重复", deviation.DeviationID)
		}
		seen[deviation.DeviationID] = true
		if deviation.BusinessKey != "" {
			if businessKeys[deviation.BusinessKey] {
				return fmt.Errorf("偏差业务键 %s 重复", deviation.BusinessKey)
			}
			businessKeys[deviation.BusinessKey] = true
		}
		if err := ValidateDeviation(deviation, c.SampleIDs); err != nil {
			return fmt.Errorf("偏差 %s: %w", deviation.DeviationID, err)
		}
		switch deviation.Status {
		case "open":
			if deviation.RetestEvidence != nil {
				return fmt.Errorf("开放偏差 %s 不可包含复测证据", deviation.DeviationID)
			}
		case "closed":
			if deviation.RetestEvidence == nil || !deviation.RetestEvidence.Pass {
				return fmt.Errorf("关闭偏差 %s 缺少达标复测", deviation.DeviationID)
			}
			if len(deviation.RetestAttempts) == 0 || !deviation.RetestAttempts[len(deviation.RetestAttempts)-1].Pass {
				return fmt.Errorf("关闭偏差 %s 的最新复测尝试未达标", deviation.DeviationID)
			}
		case "":
			return fmt.Errorf("偏差 %s 缺少 status", deviation.DeviationID)
		default:
			return fmt.Errorf("偏差 %s 状态 %q 无效", deviation.DeviationID, deviation.Status)
		}
	}
	if c.Measurement != nil && len(c.Measurement.SampleReplicates) > 0 && c.Measurement.GateDecision == "fail" {
		for _, expected := range AutomaticDeviations(c, *c.Measurement) {
			if !businessKeys[expected.BusinessKey] {
				return fmt.Errorf("失败测量缺少自动偏差 %s", expected.TriggerType)
			}
		}
	}
	if c.State == Approved || c.State == Archived || c.State == DeviationResolved {
		for _, deviation := range c.Deviations {
			if deviation.Status != "closed" {
				return fmt.Errorf("状态 %s 不允许开放偏差", c.State)
			}
		}
	}
	return nil
}

func ValidateAuditAgainstCase(c DatingCase, events []AuditEvent) error {
	if len(events) != c.Revision {
		return fmt.Errorf("事件数量 %d 与 revision %d 不一致", len(events), c.Revision)
	}
	if !VerifyChain(events) {
		return errors.New("事件摘要链无效")
	}
	if err := ValidateEventTimes(events); err != nil {
		return err
	}
	if events[0].EventType != "case_created" {
		return errors.New("首个事件必须为 case_created")
	}
	expectedLast := map[State]string{Draft: "case_created", BaselineLocked: "baseline_locked", PretreatmentVerified: "pretreatment_verified", MeasurementVerified: "measurement_verified", DeviationResolved: "deviation_resolved", Approved: "approved", Archived: "archived"}
	lastType := events[len(events)-1].EventType
	if (c.State == MeasurementVerified && (lastType == "deviation_opened" || lastType == "deviation_resolved" || lastType == "review_rejected")) || (c.State == DeviationResolved && lastType == "review_rejected") {
		// 打开偏差不会改变测量已核验状态，直到全部复测关闭。
	} else if lastType != expectedLast[c.State] {
		return fmt.Errorf("状态 %s 与末事件 %s 不一致", c.State, lastType)
	}
	requestIDs := map[string]bool{}
	for _, event := range events {
		if event.CaseID != c.CaseID {
			return fmt.Errorf("事件 %s case_id 不匹配", event.EventID)
		}
		if strings.TrimSpace(event.ActorID) == "" || strings.TrimSpace(event.RequestID) == "" {
			return fmt.Errorf("事件 %s 缺少 actor_id 或 request_id", event.EventID)
		}
		if requestIDs[event.RequestID] {
			return fmt.Errorf("request_id %s 在事件链中重复", event.RequestID)
		}
		requestIDs[event.RequestID] = true
	}
	return nil
}

func EvidenceSectionDigests(c DatingCase) map[string]string {
	sections := map[string]string{"identity": Digest(struct {
		CaseID, SiteContext, DatingObjective string
		SampleIDs                            []string
		Operators                            []string
		Responsibilities                     *ResponsibilityMatrix
	}{c.CaseID, c.SiteContext, c.DatingObjective, append([]string(nil), c.SampleIDs...), append([]string(nil), c.Operators...), c.ResponsibilityMatrix})}
	if records := CustodyRecords(c); len(records) > 0 {
		sections["custody"] = Digest(records)
	} else {
		sections["custody"] = Digest([]SampleCustody(nil))
	}
	if len(c.Pretreatments) > 0 {
		sections["pretreatment"] = Digest(c.Pretreatments)
	} else if c.Pretreatment != nil {
		sections["pretreatment"] = Digest(c.Pretreatment)
	} else {
		sections["pretreatment"] = Digest([]SamplePretreatmentEvidence(nil))
	}
	if c.Measurement != nil {
		sections["measurement"] = Digest(c.Measurement)
	} else {
		sections["measurement"] = Digest((*MeasurementBatch)(nil))
	}
	if len(c.Deviations) > 0 {
		copyDeviations := append([]ContaminationDeviation(nil), c.Deviations...)
		sort.Slice(copyDeviations, func(i, j int) bool { return copyDeviations[i].DeviationID < copyDeviations[j].DeviationID })
		sections["deviations"] = Digest(copyDeviations)
	} else {
		sections["deviations"] = Digest([]ContaminationDeviation(nil))
	}
	if len(c.Reviews) > 0 {
		sections["reviews"] = Digest(c.Reviews)
	} else {
		sections["reviews"] = Digest([]ConclusionReview(nil))
	}
	return sections
}
