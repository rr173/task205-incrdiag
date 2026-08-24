package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"task205-incrdiag/internal/service"
	"task205-incrdiag/internal/store"
)

func TestBug04_InvalidRequestsRemainBadRequest(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()
	handler := New(service.New(db)).Handler()
	cases := []struct {
		name string
		method string
		path string
		body []byte
	}{
		{name: "empty snapshot name", method: http.MethodPost, path: "/api/snapshots", body: []byte(`{"name":""}`)},
		{name: "missing diagnosis ids", method: http.MethodPost, path: "/api/diagnoses", body: []byte(`{"base_snapshot_id":0,"head_snapshot_id":0}`)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(tc.body))
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", res.Code, http.StatusBadRequest)
			}
		})
	}
}
