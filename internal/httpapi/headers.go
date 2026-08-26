package httpapi

import "net/http"

func setRevision(w http.ResponseWriter, rev int) { w.Header().Set("X-Revision", fmtInt(rev)) }
