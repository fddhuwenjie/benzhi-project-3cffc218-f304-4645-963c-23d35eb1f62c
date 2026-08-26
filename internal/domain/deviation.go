package domain

func (d ContaminationDeviation) Closed() bool {
	return d.Status == "closed" && d.RetestEvidence != nil && d.RetestEvidence.Pass
}
