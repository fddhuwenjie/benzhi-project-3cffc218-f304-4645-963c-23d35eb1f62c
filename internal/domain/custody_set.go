package domain

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

func NormalizeCustodySet(c DatingCase, records []SampleCustody, requireFullActions bool) ([]SampleCustody, string, error) {
	if len(records) == 0 {
		return nil, "", errors.New("samples 至少包含一份交接记录")
	}
	known := map[string]bool{}
	for _, id := range c.SampleIDs {
		known[id] = true
	}
	seen := map[string]bool{}
	for i := range records {
		records[i].SampleID = strings.TrimSpace(records[i].SampleID)
		if !known[records[i].SampleID] {
			return nil, "", fmt.Errorf("交接样本 %s 不属于个案", records[i].SampleID)
		}
		if seen[records[i].SampleID] {
			return nil, "", fmt.Errorf("交接样本 %s 重复", records[i].SampleID)
		}
		seen[records[i].SampleID] = true
		if err := ValidateCustodyForCase(c, records[i]); err != nil {
			return nil, "", fmt.Errorf("样本 %s: %w", records[i].SampleID, err)
		}
		if err := validateCustodyActions(records[i], requireFullActions); err != nil {
			return nil, "", fmt.Errorf("样本 %s: %w", records[i].SampleID, err)
		}
		records[i].BaselineDigest = ""
		records[i].SampleDigest = ""
		records[i].SampleDigest = Digest(records[i])
	}
	for _, id := range c.SampleIDs {
		if !seen[id] {
			return nil, "", fmt.Errorf("样本 %s 缺少交接记录", id)
		}
	}
	sort.Slice(records, func(i, j int) bool { return records[i].SampleID < records[j].SampleID })
	items := make([]struct{ SampleID, Digest string }, len(records))
	for i := range records {
		items[i].SampleID, items[i].Digest = records[i].SampleID, records[i].SampleDigest
	}
	baseline := Digest(items)
	for i := range records {
		records[i].BaselineDigest = baseline
	}
	return records, baseline, nil
}

func validateCustodyActions(c SampleCustody, requireFull bool) error {
	order := map[string]int{"collect": 1, "collection": 1, "采样": 1, "采集": 1, "package": 2, "packaging": 2, "封装": 2, "包装": 2, "transport": 3, "运输": 3, "handoff": 3, "交接": 3, "receive": 4, "receipt": 4, "接收": 4, "实验室接收": 4}
	seenStage := map[int]bool{}
	previousStage := 0
	for i, event := range c.HandoffEvents {
		action := strings.ToLower(strings.TrimSpace(event.Action))
		stage := order[action]
		if requireFull && stage == 0 {
			return fmt.Errorf("handoff_events[%d] 动作 %s 无法归入采样、封装、运输或接收", i, event.Action)
		}
		if stage > 0 {
			if stage < previousStage {
				return fmt.Errorf("handoff_events[%d] 动作顺序倒置", i)
			}
			previousStage = stage
			seenStage[stage] = true
		}
		for j := 0; j < i; j++ {
			if event.At.Equal(c.HandoffEvents[j].At) && stage > 0 && order[strings.ToLower(strings.TrimSpace(c.HandoffEvents[j].Action))] != stage {
				return fmt.Errorf("同一时间存在互斥交接动作 %s 与 %s", c.HandoffEvents[j].Action, event.Action)
			}
		}
	}
	if requireFull {
		for stage, name := range map[int]string{1: "采样", 2: "封装", 3: "运输交接", 4: "实验室接收"} {
			if !seenStage[stage] {
				return fmt.Errorf("缺少%s环节", name)
			}
		}
	}
	return nil
}

func CustodyRecords(c DatingCase) []SampleCustody {
	if len(c.Custodies) > 0 {
		return append([]SampleCustody(nil), c.Custodies...)
	}
	if c.Custody != nil {
		return []SampleCustody{*c.Custody}
	}
	return nil
}

func CustodyBySample(c DatingCase, sampleID string) (SampleCustody, bool) {
	for _, custody := range CustodyRecords(c) {
		if custody.SampleID == sampleID {
			return custody, true
		}
	}
	return SampleCustody{}, false
}
