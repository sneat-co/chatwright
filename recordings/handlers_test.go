package recordings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type stubIdentity struct {
	userID string
	ok     bool
}

func (s stubIdentity) UserID(context.Context, string) (string, bool) { return s.userID, s.ok }

func testMux(member, authed bool) (*http.ServeMux, *Service) {
	svc, _ := newSvc(member)
	h := NewHandler(svc, stubIdentity{userID: "u1", ok: authed})
	mux := http.NewServeMux()
	h.Register(mux)
	return mux, svc
}

func doReq(mux *http.ServeMux, method, path, body string, authed bool) *httptest.ResponseRecorder {
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	if authed {
		r.Header.Set("Authorization", "Bearer tok")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, r)
	return rec
}

func TestHandler_SaveRecording(t *testing.T) {
	const path = "/v0/api4chatwright/save-recording"

	if rec := doReq(mustMux(t, true, true), "POST", path, validBundle, true); rec.Code != http.StatusCreated {
		t.Fatalf("authed: expected 201, got %d: %s", rec.Code, rec.Body)
	}
	if rec := doReq(mustMux(t, true, false), "POST", path, validBundle, false); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated: expected 401, got %d", rec.Code)
	}
	if rec := doReq(mustMux(t, true, true), "POST", path, `not json`, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body: expected 400, got %d: %s", rec.Code, rec.Body)
	}
	if rec := doReq(mustMux(t, true, true), "POST", path, `{"format":"https://example.com/other"}`, true); rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong format: expected 400, got %d: %s", rec.Code, rec.Body)
	}

	oversized := strings.Repeat("x", MaxUploadBytes+1)
	if rec := doReq(mustMux(t, true, true), "POST", path, oversized, true); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: expected 413, got %d", rec.Code)
	}
}

func TestHandler_SaveRecording_ResponseShape(t *testing.T) {
	mux, _ := testMux(true, true)
	rec := doReq(mux, "POST", "/v0/api4chatwright/save-recording", validBundle, true)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		SpaceID   string `json:"spaceID"`
		Recording struct {
			ID       string `json:"id"`
			Title    string `json:"title"`
			Platform string `json:"platform"`
		} `json:"recording"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.SpaceID != "personal-u1" {
		t.Fatalf("spaceID = %q, want personal-u1", body.SpaceID)
	}
	if body.Recording.ID == "" {
		t.Fatal("expected a non-empty recording id")
	}
	if body.Recording.Platform != "telegram" {
		t.Fatalf("platform = %q, want telegram", body.Recording.Platform)
	}
}

func TestHandler_ListRecordings(t *testing.T) {
	mux, svc := testMux(true, true)
	if _, err := svc.SaveRecording(context.Background(), "u1", []byte(validBundle)); err != nil {
		t.Fatalf("seed: %v", err)
	}

	rec := doReq(mux, "GET", "/v0/api4chatwright/list-recordings?spaceID=personal-u1", "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Recordings []struct {
			ID string `json:"id"`
		} `json:"recordings"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(body.Recordings) != 1 {
		t.Fatalf("expected 1 recording, got %d", len(body.Recordings))
	}
	// The list response must never carry a bundle body.
	if strings.Contains(rec.Body.String(), `"bundle"`) {
		t.Fatalf("list response leaked a bundle field: %s", rec.Body.String())
	}
}

func TestHandler_ListRecordings_MissingSpaceID(t *testing.T) {
	mux, _ := testMux(true, true)
	rec := doReq(mux, "GET", "/v0/api4chatwright/list-recordings", "", true)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestHandler_ListRecordings_NonMember(t *testing.T) {
	mux, _ := testMux(false, true)
	rec := doReq(mux, "GET", "/v0/api4chatwright/list-recordings?spaceID=personal-u1", "", true)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestHandler_GetRecording(t *testing.T) {
	mux, svc := testMux(true, true)
	saved, err := svc.SaveRecording(context.Background(), "u1", []byte(validBundle))
	if err != nil {
		t.Fatalf("seed: %v", err)
	}

	rec := doReq(mux, "GET", "/v0/api4chatwright/get-recording?spaceID=personal-u1&id="+saved.ID, "", true)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body)
	}
	var body struct {
		Bundle json.RawMessage `json:"bundle"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(body.Bundle) != validBundle {
		t.Fatalf("bundle mismatch:\n got: %s\nwant: %s", body.Bundle, validBundle)
	}
}

func TestHandler_GetRecording_NotFound(t *testing.T) {
	mux, _ := testMux(true, true)
	rec := doReq(mux, "GET", "/v0/api4chatwright/get-recording?spaceID=personal-u1&id=missing", "", true)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func mustMux(t *testing.T, member, authed bool) *http.ServeMux {
	t.Helper()
	mux, _ := testMux(member, authed)
	return mux
}
