package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAPIEndpointServesEmbeddedSpec(t *testing.T) {
	rec := httptest.NewRecorder()
	openapiHandler()(rec, httptest.NewRequest(http.MethodGet, "/api/swagger/openapi.json", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type = %q, want application/json", ct)
	}

	var spec struct {
		Swagger  string         `json:"swagger"`
		BasePath string         `json:"basePath"`
		Paths    map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("spec is not valid JSON: %v", err)
	}
	if spec.Swagger != "2.0" {
		t.Errorf("swagger = %q, want 2.0", spec.Swagger)
	}
	if spec.BasePath != "/api" {
		t.Errorf("basePath = %q, want /api", spec.BasePath)
	}
	if len(spec.Paths) == 0 {
		t.Error("spec has no paths")
	}
}
