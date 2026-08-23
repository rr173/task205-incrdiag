package httpapi

import (
	"net/http"

	"task205-incrdiag/internal/model"
)

// ---- 快照 ----

func (s *Server) createSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	snap, err := s.svc.Snapshots.Create(req.Name)
	if err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request) {
	snaps, err := s.svc.Snapshots.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snaps)
}

func (s *Server) getSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	snap, err := s.svc.Snapshots.Get(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) addFile(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var f model.FileEntry
	if err := decode(r, &f); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	f.SnapshotID = id
	if err := s.svc.Snapshots.AddFile(id, &f); err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, f)
}

func (s *Server) listFiles(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	files, err := s.svc.Snapshots.Files(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, files)
}

func (s *Server) addEdge(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var e model.DepEdge
	if err := decode(r, &e); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	e.SnapshotID = id
	if e.Kind == "" {
		e.Kind = model.EdgeDeclared
	}
	if e.State == "" {
		e.State = model.EdgeActive
	}
	if err := s.svc.Snapshots.AddEdge(id, &e); err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (s *Server) listEdges(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	edges, err := s.svc.Snapshots.Edges(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, edges)
}

func (s *Server) addGenMapping(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var m model.GenMapping
	if err := decode(r, &m); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	m.SnapshotID = id
	if !m.Declared {
		// 未声明映射用于模拟"生成器边缺失"场景。
		m.Declared = false
	}
	if err := s.svc.Snapshots.AddGenMapping(id, &m); err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, m)
}

func (s *Server) listGenMappings(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	maps, err := s.svc.Snapshots.GenMappings(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, maps)
}

func (s *Server) finalizeSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	snap, err := s.svc.Snapshots.Finalize(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) archiveSnapshot(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	snap, err := s.svc.Snapshots.Archive(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) applyRules(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	n, err := s.svc.ApplyRulesToSnapshot(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"applied": n, "snapshot_id": id})
}
