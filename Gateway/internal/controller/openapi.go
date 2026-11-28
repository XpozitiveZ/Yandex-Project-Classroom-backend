package controller

import (
	"net/http"

	_ "embed"
)

//go:embed openapi.json
var openapiJSON []byte

func openapiHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(openapiJSON)
	}
}
