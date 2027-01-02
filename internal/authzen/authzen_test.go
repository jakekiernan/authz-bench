package authzen

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jakekiernan/authz-bench/internal/domains"
)

func TestFromQueryRoundTrip(t *testing.T) {
	q := domains.Query{Domain: domains.Drive, Principal: "user6", Action: "edit", Resource: "folder:f1"}
	got, err := ToAuthz(FromQuery(q))
	if err != nil {
		t.Fatal(err)
	}
	if got.Domain != q.Domain || got.Principal != q.Principal || got.Action != q.Action || got.Resource != q.Resource {
		t.Fatalf("got %+v", got)
	}
}

func TestValidateMissingSubject(t *testing.T) {
	req := EvaluationRequest{
		Action:   Action{Name: "view"},
		Resource: Resource{Type: "project", ID: "p0"},
	}
	if err := req.Validate(); err == nil {
		t.Fatal("expected missing subject")
	}
}

func TestHTTPDenyIs200(t *testing.T) {
	h := Handler{Eval: func(_ *http.Request, _ EvaluationRequest) (Decision, error) {
		return Decision{Decision: false}, nil
	}}
	body, _ := json.Marshal(FromQuery(domains.Query{
		Domain: domains.SaaS, Principal: "u0", Action: "view", Resource: "p0",
	}))
	r := httptest.NewRequest(http.MethodPost, "/access/v1/evaluation", bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var dec Decision
	if err := json.Unmarshal(w.Body.Bytes(), &dec); err != nil {
		t.Fatal(err)
	}
	if dec.Decision {
		t.Fatal("expected deny")
	}
}

func TestHTTPMissingField400(t *testing.T) {
	h := Handler{Eval: func(_ *http.Request, _ EvaluationRequest) (Decision, error) {
		t.Fatal("eval should not run")
		return Decision{}, nil
	}}
	r := httptest.NewRequest(http.MethodPost, "/access/v1/evaluation", bytes.NewReader([]byte(`{"action":{"name":"view"}}`)))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status %d", w.Code)
	}
}
