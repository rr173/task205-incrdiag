package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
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

// TestInvalidInputMapsToBadRequest 断言非法输入（路径参数、请求体、字段校验）
// 统一映射为 400 Bad Request，而非 409 或 500。
func TestInvalidInputMapsToBadRequest(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	handler := New(service.New(db)).Handler()

	// 准备一个 receiving 快照与合法文件，用于字段校验回归路径。
	snap, err := service.New(db).Snapshots.Create("seed")
	if err != nil {
		t.Fatalf("create seed snapshot: %v", err)
	}
	validDigest := strings.Repeat("a9", 32)

	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "path id not int64",
			method: http.MethodGet,
			path:   "/api/snapshots/abc",
		},
		{
			name:   "malformed json body",
			method: http.MethodPost,
			path:   "/api/snapshots",
			body:   "{bad json",
		},
		{
			name:   "snapshot name missing",
			method: http.MethodPost,
			path:   "/api/snapshots",
			body:   `{"name":""}`,
		},
		{
			name:   "file digest wrong length",
			method: http.MethodPost,
			path:   "/api/snapshots/" + itoa(snap.ID) + "/files",
			body:   `{"path":"src/main.c","kind":"source","digest":"xyz"}`,
		},
		{
			name:   "file kind unknown",
			method: http.MethodPost,
			path:   "/api/snapshots/" + itoa(snap.ID) + "/files",
			body:   `{"path":"src/main.c","kind":"artifact","digest":"` + validDigest + `"}`,
		},
		{
			name:   "file path missing",
			method: http.MethodPost,
			path:   "/api/snapshots/" + itoa(snap.ID) + "/files",
			body:   `{"kind":"source","digest":"` + validDigest + `"}`,
		},
		{
			name:   "diagnosis ids missing",
			method: http.MethodPost,
			path:   "/api/diagnoses",
			body:   `{"base_snapshot_id":0,"head_snapshot_id":0}`,
		},
		{
			name:   "rule name missing",
			method: http.MethodPost,
			path:   "/api/rules",
			body:   `{"generator_pattern":"gen/*.inc","output_pattern":"gen/*.c"}`,
		},
		{
			name:   "dep edge from/to missing",
			method: http.MethodPost,
			path:   "/api/snapshots/" + itoa(snap.ID) + "/edges",
			body:   `{"from":"","to":""}`,
		},
		{
			name:   "gen mapping output/generator missing",
			method: http.MethodPost,
			path:   "/api/snapshots/" + itoa(snap.ID) + "/genmappings",
			body:   `{"output":"","generator":""}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var body *bytes.Reader
			if tc.body != "" {
				body = bytes.NewReader([]byte(tc.body))
			} else {
				body = bytes.NewReader(nil)
			}
			req := httptest.NewRequest(tc.method, tc.path, body)
			if tc.body != "" {
				req.Header.Set("Content-Type", "application/json")
			}
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, req)
			if res.Code != http.StatusBadRequest {
				t.Fatalf("%s %s body=%q status = %d, want %d",
					tc.method, tc.path, tc.body, res.Code, http.StatusBadRequest)
			}
			var payload map[string]any
			if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
				t.Fatalf("response not json: %v (body=%s)", err, res.Body.String())
			}
			if _, ok := payload["error"]; !ok {
				t.Fatalf("response missing error field: %s", res.Body.String())
			}
		})
	}
}

// TestMissingResourceMapsToNotFound 断言资源不存在仍为 404，
// 与非法输入 400 区分开，避免回归。
func TestMissingResourceMapsToNotFound(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	defer db.Close()

	handler := New(service.New(db)).Handler()
	req := httptest.NewRequest(http.MethodGet, "/api/snapshots/9999", nil)
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatalf("GET missing snapshot status = %d, want %d", res.Code, http.StatusNotFound)
	}
}

// itoa 将 int64 转为十进制字符串（避免引入 strconv 仅为单点用途）。
func itoa(n int64) string { return strconv.FormatInt(n, 10) }
