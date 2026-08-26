package domain

func (s SampleCustody) IsSealed() bool { return s.PackageSeal != "" && s.ReceivedCondition != "" }
