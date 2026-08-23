package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestHealthAndStatsRoutesExposeServiceState(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	handler := New(service.New(db)).Handler()
	for _, tc := range []struct {
		name string
		path string
	}{
		{name: "health", path: "/api/health"},
		{name: "stats", path: "/api/stats"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tc.path, res.Code, http.StatusOK)
			}
			var payload map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
				t.Fatalf("GET %s returned invalid JSON: %v", tc.path, err)
			}
			if tc.name == "health" && payload["status"] != "ok" {
				t.Fatalf("health payload = %#v, want status ok", payload)
			}
		})
	}
}
