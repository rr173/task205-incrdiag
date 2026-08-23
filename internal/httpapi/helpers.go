package httpapi

import (
	"net/http"

	"task205-incrdiag/internal/graph"
	"task205-incrdiag/internal/store"
)

// getSnapshotDependents 返回某文件在快照中的直接与传递依赖者。
func (s *Server) getSnapshotDependents(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	path := r.URL.Query().Get("path")
	if path == "" {
		writeErr(w, http.StatusBadRequest, "path query required")
		return
	}
	report, err := s.svc.Snapshots.Report(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	view, err := buildGraphView(report)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"path":              path,
		"dependents":        view.TransitiveDependents(path),
		"direct_dependents": view.DirectDependents(path),
	})
}

// getSnapshotGraph 返回快照依赖图的完整视图。
func (s *Server) getSnapshotGraph(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	report, err := s.svc.Snapshots.Report(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	view, err := buildGraphView(report)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"node_count":    view.NodeCount,
		"edge_count":    view.EdgeCount,
		"paths":         view.SortedPaths(),
		"gen_mappings":  view.GenMappings,
		"edges":         view.Edges,
	})
}

// listDiagnosesBySnapshot 列出与快照相关的诊断。
func (s *Server) listDiagnosesBySnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	list, err := s.svc.Diagnosis.ListBySnapshot(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// buildGraphView 从 DepsReport 构建图视图。
func buildGraphView(report *store.DepsReport) (*graph.View, error) {
	return graph.BuildView(report.Files, report.Edges, report.GenMappings)
}
