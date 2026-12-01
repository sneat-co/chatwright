package quota

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
)

// WriteLimitError writes err's wire-contract body as an HTTP 402 (Payment
// Required) response — the exact shape this repo's README "Wire contract"
// section documents:
//
//	{code:"limit_reached", feature, used, limit, plan, upgradeUrl}
//
// Callers (e.g. recordings' handlers) call this after Check returns a
// *LimitError.
func WriteLimitError(w http.ResponseWriter, err *LimitError) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusPaymentRequired)
	_ = json.MarshalEncode(jsontext.NewEncoder(w), err.Body(), jsonv1.DefaultOptionsV1())
}
