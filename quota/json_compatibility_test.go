package quota

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteLimitErrorPreservesLegacyBytes(t *testing.T) {
	value := &LimitError{}
	var expected bytes.Buffer
	if err := json.NewEncoder(&expected).Encode(value.Body()); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	WriteLimitError(response, value)
	if response.Code != http.StatusPaymentRequired || !bytes.Equal(response.Body.Bytes(), expected.Bytes()) {
		t.Fatalf("response = %d %q, want 402 %q", response.Code, response.Body.Bytes(), expected.Bytes())
	}
}
