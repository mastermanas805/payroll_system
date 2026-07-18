package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWriteJSON_WritesStatusHeaderAndBody(t *testing.T) {
	type payload struct {
		Name string `json:"name"`
	}

	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusCreated, payload{Name: "alice"})

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusCreated)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
	}

	var got payload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("failed to decode body: %v; body=%s", err, rec.Body.String())
	}
	if got.Name != "alice" {
		t.Fatalf("decoded body = %+v, want Name=alice", got)
	}
}

func TestWriteJSON_NilValueWritesNoBody(t *testing.T) {
	rec := httptest.NewRecorder()
	WriteJSON(rec, http.StatusNoContent, nil)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want %q", ct, "application/json")
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("body = %q, want empty", body)
	}
}

func TestDecode_DecodesJSONBodyIntoStruct(t *testing.T) {
	type payload struct {
		Foo string `json:"foo"`
		Num int    `json:"num"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"foo":"bar","num":42}`))

	var got payload
	if err := Decode(req, &got); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if got.Foo != "bar" || got.Num != 42 {
		t.Fatalf("Decode() = %+v, want {Foo:bar Num:42}", got)
	}
}

func TestDecode_InvalidJSONReturnsError(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{not valid json`))

	var got map[string]any
	if err := Decode(req, &got); err == nil {
		t.Fatal("Decode() error = nil, want an error for invalid JSON")
	}
}
