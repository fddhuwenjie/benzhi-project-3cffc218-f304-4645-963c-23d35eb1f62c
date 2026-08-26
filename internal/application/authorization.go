package application

import (
	"chronogate/internal/domain"
	"errors"
	"fmt"
)

type Action string

type authorityKey struct {
	actor  string
	action Action
}

const (
	ActionCustody      Action = "custody"
	ActionPretreatment Action = "pretreatment"
	ActionMeasurement  Action = "measurement"
	ActionDeviation    Action = "deviation"
	ActionRetest       Action = "retest"
	ActionApprove      Action = "approve"
	ActionArchive      Action = "archive"
)

func authorize(c *domain.DatingCase, actor string, action Action) error {
	if actor == "" {
		return errors.New("actor_id 必填")
	}
	switch action {
	case ActionCustody, ActionPretreatment, ActionMeasurement, ActionDeviation, ActionRetest:
		for _, operator := range domain.ResponsibilityActors(*c, string(action)) {
			if actor == operator {
				return nil
			}
		}
		return fmt.Errorf("执行人员 %s 未登记在 operators 中", actor)
	case ActionApprove:
		if !domain.IsIndependent(actor, c.Operators) {
			return errors.New("审核员必须独立于采样、前处理和测量执行人员")
		}
		return nil
	case ActionArchive:
		if c.ReviewerID == "" || actor != c.ReviewerID {
			return errors.New("归档必须由签发审核员执行")
		}
		return nil
	default:
		return errors.New("未知授权动作")
	}
}

func (s *Service) authorize(c *domain.DatingCase, actor string, action Action) error {
	key := authorityKey{actor: actor, action: action}
	if _, ok := s.authorities.Load(key); ok {
		return nil
	}
	if err := authorize(c, actor, action); err != nil {
		return err
	}
	s.authorities.Store(key, struct{}{})
	return nil
}

func commandAction(eventType string) Action {
	switch eventType {
	case "baseline_locked":
		return ActionCustody
	case "pretreatment_verified":
		return ActionPretreatment
	case "measurement_verified":
		return ActionMeasurement
	case "deviation_opened":
		return ActionDeviation
	case "deviation_resolved":
		return ActionRetest
	case "approved":
		return ActionApprove
	case "review_rejected":
		return ActionApprove
	case "archived":
		return ActionArchive
	default:
		return ""
	}
}
