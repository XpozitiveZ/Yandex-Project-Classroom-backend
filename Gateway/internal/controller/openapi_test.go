package controller

import (
	"Classroom/Gateway/pkg/config"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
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
		Swagger  string                                `json:"swagger"`
		BasePath string                                `json:"basePath"`
		Paths    map[string]map[string]json.RawMessage `json:"paths"`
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

	cfg := &config.Config{}
	cfg.Auth.Enabled = true
	cfg.Courses.Enabled = true
	cfg.Lessons.Enabled = true
	cfg.Tasks.Enabled = true
	mux := http.NewServeMux()
	(&Server{Config: cfg}).RegisterMux(mux)
	for path, operations := range spec.Paths {
		for method := range operations {
			method := strings.ToUpper(method)
			apiPath := spec.BasePath + path
			_, pattern := mux.Handler(httptest.NewRequest(method, apiPath, nil))
			if want := method + " " + apiPath; pattern != want {
				t.Errorf("documented operation %s matches route %q", want, pattern)
			}
		}
	}
}
