package domain

func IsIndependent(actor string, operators []string) bool {
	for _, o := range operators {
		if actor == o {
			return false
		}
	}
	return actor != ""
}
