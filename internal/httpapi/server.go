package httpapi

import (
	"chronogate/internal/application"
	"chronogate/internal/domain"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type Server struct{ App *application.Service }

func New(a *application.Service) *Server { return &Server{App: a} }
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/cases", s.CasesHandler)
	mux.HandleFunc("/v1/cases/", s.CaseHandler)
	return middleware(mux)
}
func write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func decode(w http.ResponseWriter, r *http.Request, v any) error {
	if contentType := r.Header.Get("Content-Type"); contentType != "" && !strings.HasPrefix(contentType, "application/json") {
		return errors.New("Content-Type 必须为 application/json")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return errors.New("请求体只能包含一个 JSON")
	}
	return nil
}
func (s *Server) CasesHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		writeAPIError(w, 405, "method_not_allowed", "仅支持 POST", "")
		return
	}
	var q application.CreateRequest
	if err := decode(w, r, &q); err != nil {
		writeAPIError(w, 400, "invalid_json", err.Error(), q.RequestID)
		return
	}
	c, err := s.App.Create(q)
	if err != nil {
		status, code := mapApplicationError(err)
		writeAPIError(w, status, code, err.Error(), q.RequestID)
		return
	}
	w.Header().Set("X-Revision", "1")
	w.Header().Set("X-Request-ID", q.RequestID)
	write(w, 201, c)
}
func (s *Server) CaseHandler(w http.ResponseWriter, r *http.Request) {
	parsedPath, pathErr := parseCasePath(r.URL.Path)
	if pathErr != nil {
		writeAPIError(w, 404, "route_not_found", pathErr.Error(), "")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 {
		write(w, 404, nil)
		return
	}
	id := parsedPath.CaseID
	if len(parts) == 6 && parts[3] == "deviations" && parts[5] == "retest" {
		if r.Method != "POST" {
			w.Header().Set("Allow", "POST")
			writeAPIError(w, 405, "method_not_allowed", "仅支持 POST", "")
			return
		}
		var cmd application.Command
		if err := decode(w, r, &cmd); err != nil {
			writeAPIError(w, 400, "invalid_json", err.Error(), cmd.RequestID)
			return
		}
		var v domain.RetestEvidence
		if err := decodeBytes(cmd.Data, &v); err != nil {
			writeAPIError(w, 400, "invalid_json", err.Error(), cmd.RequestID)
			return
		}
		if strings.TrimSpace(v.InstrumentRunID) == "" {
			writeAPIError(w, 422, "gate_rejected", "复测 instrument_run_id 必填", cmd.RequestID)
			return
		}
		out, err := s.App.Retest(id, cmd, parts[4], v)
		if err != nil {
			status, code := mapApplicationError(err)
			writeAPIError(w, status, code, err.Error(), cmd.RequestID)
			return
		}
		w.Header().Set("X-Revision", fmtInt(out.Revision))
		w.Header().Set("X-Request-ID", cmd.RequestID)
		write(w, 200, out)
		return
	}
	if len(parts) == 3 && r.Method == "GET" {
		c, e := s.App.Get(id)
		if e != nil {
			write(w, 404, map[string]string{"error": "not found"})
		} else {
			setRevision(w, c.Revision)
			write(w, 200, c)
		}
		return
	}
	if len(parts) == 4 && r.Method == "GET" {
		switch parts[3] {
		case "events":
			write(w, 200, s.App.Events(id))
		case "evidence", "integrity":
			v, e := s.App.EvidenceContext(r.Context(), id)
			if e != nil {
				write(w, 409, map[string]string{"error": e.Error()})
			} else {
				write(w, 200, v)
			}
		default:
			write(w, 404, nil)
		}
		return
	}
	if r.Method != "POST" {
		w.Header().Set("Allow", "POST")
		writeAPIError(w, 405, "method_not_allowed", "仅支持 POST", "")
		return
	}
	var cmd application.Command
	if err := decode(w, r, &cmd); err != nil {
		writeAPIError(w, 400, "invalid_json", err.Error(), cmd.RequestID)
		return
	}
	var out *domain.DatingCase
	var e error
	switch parts[3] {
	case "custody":
		var values []domain.SampleCustody
		var multi bool
		values, multi, e = decodeCustodies(cmd.Data)
		if e == nil {
			out, e = s.App.Custodies(id, cmd, values, multi)
		}
	case "pretreatment":
		if isCollectionPayload(cmd.Data) {
			var values []domain.SamplePretreatmentEvidence
			values, e = decodePretreatments(cmd.Data)
			if e == nil {
				out, e = s.App.SamplePretreatments(id, cmd, values)
			}
		} else {
			var v domain.PretreatmentEvidence
			e = decodeBytes(cmd.Data, &v)
			if e == nil {
				out, e = s.App.Pretreatment(id, cmd, v)
			}
		}
	case "measurement":
		var v domain.MeasurementBatch
		e = decodeBytes(cmd.Data, &v)
		if e == nil {
			out, e = s.App.Measurement(id, cmd, v)
		}
	case "deviations":
		var v domain.ContaminationDeviation
		e = decodeBytes(cmd.Data, &v)
		if e == nil {
			out, e = s.App.Deviation(id, cmd, v)
		}
	case "approve":
		var v domain.ConclusionReview
		e = decodeBytes(cmd.Data, &v)
		if e == nil {
			if v.Decision == "reject" && len(v.Findings) == 0 {
				e = errors.New("reject 必须包含至少一项 findings")
			} else if v.Decision == "approve" && len(v.ResolutionReferences) == 0 {
				if current, getErr := s.App.Get(id); getErr == nil && len(current.Reviews) > 0 && current.Reviews[len(current.Reviews)-1].Decision == "reject" {
					e = errors.New("approve 必须引用最近一次全部驳回事项")
				} else {
					out, e = s.App.Review(id, cmd, v)
				}
			} else {
				out, e = s.App.Review(id, cmd, v)
			}
		}
	case "archive":
		out, e = s.App.Archive(id, cmd)
	default:
		write(w, 404, nil)
		return
	}
	if e != nil {
		status, code := mapApplicationError(e)
		writeAPIError(w, status, code, e.Error(), cmd.RequestID)
		return
	}
	w.Header().Set("X-Revision", fmtInt(out.Revision))
	w.Header().Set("X-Request-ID", cmd.RequestID)
	write(w, 200, out)
}
func decodeBytes(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return errors.New("data 必填")
	}
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(&struct{}{}) != io.EOF {
		return errors.New("data 只能包含一个 JSON")
	}
	return nil
}

func isCollectionPayload(raw json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		return true
	}
	var probe map[string]json.RawMessage
	if json.Unmarshal(raw, &probe) != nil {
		return false
	}
	_, samples := probe["samples"]
	_, evidence := probe["evidence"]
	_, pretreatments := probe["pretreatments"]
	return samples || evidence || pretreatments
}

func decodeCustodies(raw json.RawMessage) ([]domain.SampleCustody, bool, error) {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var values []domain.SampleCustody
		err := decodeBytes(raw, &values)
		return values, true, err
	}
	var probe map[string]json.RawMessage
	if json.Unmarshal(raw, &probe) == nil {
		if _, ok := probe["samples"]; ok {
			var wrapper struct {
				Samples []domain.SampleCustody `json:"samples"`
			}
			err := decodeBytes(raw, &wrapper)
			if err != nil {
				return nil, true, err
			}
			return wrapper.Samples, true, nil
		}
		if _, ok := probe["custodies"]; ok {
			var wrapper struct {
				Custodies []domain.SampleCustody `json:"custodies"`
			}
			err := decodeBytes(raw, &wrapper)
			if err != nil {
				return nil, true, err
			}
			return wrapper.Custodies, true, nil
		}
	}
	var value domain.SampleCustody
	err := decodeBytes(raw, &value)
	return []domain.SampleCustody{value}, false, err
}

func decodePretreatments(raw json.RawMessage) ([]domain.SamplePretreatmentEvidence, error) {
	trimmed := strings.TrimSpace(string(raw))
	if strings.HasPrefix(trimmed, "[") {
		var values []domain.SamplePretreatmentEvidence
		err := decodeBytes(raw, &values)
		return values, err
	}
	var probe map[string]json.RawMessage
	_ = json.Unmarshal(raw, &probe)
	if _, ok := probe["samples"]; ok {
		var wrapper struct {
			Samples []domain.SamplePretreatmentEvidence `json:"samples"`
		}
		err := decodeBytes(raw, &wrapper)
		return wrapper.Samples, err
	}
	if _, ok := probe["pretreatments"]; ok {
		var wrapper struct {
			Pretreatments []domain.SamplePretreatmentEvidence `json:"pretreatments"`
		}
		err := decodeBytes(raw, &wrapper)
		return wrapper.Pretreatments, err
	}
	var wrapper struct {
		Evidence []domain.SamplePretreatmentEvidence `json:"evidence"`
	}
	err := decodeBytes(raw, &wrapper)
	return wrapper.Evidence, err
}
func fmtInt(i int) string {
	if i == 0 {
		return "0"
	}
	b := make([]byte, 0, 8)
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}
