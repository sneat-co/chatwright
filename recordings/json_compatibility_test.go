package recordings

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWriteJSONPreservesLegacyBytes(t *testing.T) {
	value := struct {
		Items   []string          `json:"items"`
		Labels  map[string]string `json:"labels"`
		Enabled bool              `json:"enabled,omitempty"`
		At      time.Time         `json:"at,omitempty"`
		Bundle  json.RawMessage   `json:"bundle"`
	}{Bundle: json.RawMessage(`{"html":"<bundle>&"}`)}
	var expected bytes.Buffer
	if err := json.NewEncoder(&expected).Encode(value); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	writeJSON(response, http.StatusOK, value)
	if !bytes.Equal(response.Body.Bytes(), expected.Bytes()) {
		t.Fatalf("response = %q, legacy = %q", response.Body.Bytes(), expected.Bytes())
	}
}

func TestBundleParserPreservesLegacyValidity(t *testing.T) {
	body := []byte(`{"FORMAT":"ignored","format":"` + FormatPrefix + `","metadata":{"title":"`)
	body = append(body, 0xff)
	body = append(body, []byte(`"}}`)...)
	var expected bundleEnvelope
	if err := json.Unmarshal(body, &expected); err != nil {
		t.Fatal(err)
	}
	got, err := parseBundleEnvelope(body)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format != expected.Format || got.Metadata.Title != expected.Metadata.Title {
		t.Fatalf("envelope = %+v, legacy = %+v", got, expected)
	}
	if _, err := parseBundleEnvelope(append(body, []byte(" {}")...)); err == nil {
		t.Fatal("accepted trailing JSON document")
	}
}
