// Package httpapi 提供 REST HTTP 层，路由前缀 /api。
package httpapi

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"task205-incrdiag/internal/model"
	"task205-incrdiag/internal/service"
)

// Server HTTP 服务。
type Server struct {
	svc *service.Service
	mux *http.ServeMux
}

// New 构造 HTTP 服务并注册全部路由。
func New(svc *service.Service) *Server {
	s := &Server{svc: svc, mux: http.NewServeMux()}
	s.routes()
	return s
}

// Handler 返回根处理器。
func (s *Server) Handler() http.Handler {
	return s.mux
}

// routes 注册全部 API 路由。
func (s *Server) routes() {
	// 快照
	s.mux.HandleFunc("POST /api/snapshots", s.createSnapshot)
	s.mux.HandleFunc("GET /api/snapshots", s.listSnapshots)
	s.mux.HandleFunc("GET /api/snapshots/{id}", s.getSnapshot)
	s.mux.HandleFunc("POST /api/snapshots/{id}/files", s.addFile)
	s.mux.HandleFunc("GET /api/snapshots/{id}/files", s.listFiles)
	s.mux.HandleFunc("POST /api/snapshots/{id}/edges", s.addEdge)
	s.mux.HandleFunc("GET /api/snapshots/{id}/edges", s.listEdges)
	s.mux.HandleFunc("POST /api/snapshots/{id}/genmappings", s.addGenMapping)
	s.mux.HandleFunc("GET /api/snapshots/{id}/genmappings", s.listGenMappings)
	s.mux.HandleFunc("POST /api/snapshots/{id}/finalize", s.finalizeSnapshot)
	s.mux.HandleFunc("POST /api/snapshots/{id}/archive", s.archiveSnapshot)
	s.mux.HandleFunc("POST /api/snapshots/{id}/apply-rules", s.applyRules)
	s.mux.HandleFunc("GET /api/snapshots/{id}/graph", s.getSnapshotGraph)
	s.mux.HandleFunc("GET /api/snapshots/{id}/dependents", s.getSnapshotDependents)
	s.mux.HandleFunc("GET /api/snapshots/{id}/diagnoses", s.listDiagnosesBySnapshot)

	// 诊断
	s.mux.HandleFunc("POST /api/diagnoses", s.createDiagnosis)
	s.mux.HandleFunc("GET /api/diagnoses", s.listDiagnoses)
	s.mux.HandleFunc("GET /api/diagnoses/{id}", s.getDiagnosis)
	s.mux.HandleFunc("POST /api/diagnoses/{id}/run", s.runDiagnosis)
	s.mux.HandleFunc("GET /api/diagnoses/{id}/paths", s.diagnosisPaths)
	s.mux.HandleFunc("POST /api/diagnoses/{id}/explain", s.explainDiagnosis)
	s.mux.HandleFunc("POST /api/diagnoses/{id}/close", s.closeDiagnosis)

	// 规则
	s.mux.HandleFunc("POST /api/rules", s.createRule)
	s.mux.HandleFunc("GET /api/rules", s.listRules)
	s.mux.HandleFunc("GET /api/rules/{id}", s.getRule)
	s.mux.HandleFunc("PUT /api/rules/{id}", s.updateRule)
	s.mux.HandleFunc("POST /api/rules/{id}/publish", s.publishRule)
	s.mux.HandleFunc("POST /api/rules/{id}/retire", s.retireRule)
	s.mux.HandleFunc("GET /api/rules/{id}/versions", s.ruleVersions)

	// 运维
	s.mux.HandleFunc("GET /api/stats", s.stats)
	s.mux.HandleFunc("GET /api/health", s.health)
}

// ---- 工具 ----

func writeJSON(w http.ResponseWriter, code int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json: %v", err)
	}
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// statusCode 将领域错误映射为 HTTP 状态码：
//   - 资源不存在 -> 404
//   - 冲突       -> 409
//   - 非法输入   -> 400（路径参数、请求体或字段校验失败）
//   - 状态流转/归档冲突 -> 409
//   - 其余       -> 500
func statusCode(err error) int {
	switch {
	case model.IsNotFound(err):
		return http.StatusNotFound
	case model.IsConflict(err):
		return http.StatusConflict
	case model.IsInvalid(err):
		return http.StatusBadRequest
	case model.IsBadState(err), model.IsArchived(err):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func decode(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}
