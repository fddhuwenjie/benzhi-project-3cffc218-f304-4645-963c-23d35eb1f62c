package domain

func (m MeasurementBatch) Passed() bool {
	return m.GateDecision == "pass" || (m.BlankResult <= m.Tolerance && m.Repeatability <= m.Tolerance)
}
