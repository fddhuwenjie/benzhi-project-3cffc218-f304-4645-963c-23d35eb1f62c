package httpapi

import (
	"errors"
	"net/http"
	"os"
	"strings"
)

type ErrorBody struct {
	Error APIError `json:"error"`
}
type APIError struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id,omitempty"`
}

func writeAPIError(w http.ResponseWriter, status int, code, message, requestID string) {
	if requestID != "" {
		w.Header().Set("X-Request-ID", requestID)
	}
	write(w, status, ErrorBody{Error: APIError{Code: code, Message: message, RequestID: requestID}})
}

func mapApplicationError(err error) (int, string) {
	if err == nil {
		return http.StatusInternalServerError, "internal_error"
	}
	message := err.Error()
	switch {
	case errors.Is(err, os.ErrNotExist), strings.Contains(message, "不存在"):
		return http.StatusNotFound, "case_not_found"
	case strings.Contains(message, "revision 冲突"):
		return http.StatusConflict, "revision_conflict"
	case strings.Contains(message, "重放参数不一致"):
		return http.StatusConflict, "idempotency_conflict"
	case strings.Contains(message, "已存在"):
		return http.StatusConflict, "already_exists"
	case strings.Contains(message, "同一测量异常偏差已登记"):
		return http.StatusConflict, "duplicate_deviation"
	case strings.Contains(message, "已归档"), strings.Contains(message, "当前状态"), strings.Contains(message, "请先"), strings.Contains(message, "仅已签发"):
		return http.StatusConflict, "state_conflict"
	case strings.Contains(message, "审核员"), strings.Contains(message, "执行人员"), strings.Contains(message, "归档必须"):
		return http.StatusForbidden, "actor_forbidden"
	case strings.Contains(message, "必填"), strings.Contains(message, "必须"), strings.Contains(message, "不可"), strings.Contains(message, "超出"), strings.Contains(message, "缺少"), strings.Contains(message, "未达标"), strings.Contains(message, "重复"), strings.Contains(message, "倒置"), strings.Contains(message, "早于"), strings.Contains(message, "不属于"), strings.Contains(message, "至少"):
		return http.StatusUnprocessableEntity, "gate_rejected"
	default:
		return http.StatusConflict, "command_rejected"
	}
}
