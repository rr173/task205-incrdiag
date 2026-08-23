package httpapi

import (
	"net/http"

	"task205-incrdiag/internal/model"
)

// ---- 诊断 ----

func (s *Server) createDiagnosis(w http.ResponseWriter, r *http.Request) {
	var req struct {
		BaseSnapshotID int64 `json:"base_snapshot_id"`
		HeadSnapshotID int64 `json:"head_snapshot_id"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	if req.BaseSnapshotID <= 0 || req.HeadSnapshotID <= 0 {
		writeErr(w, http.StatusBadRequest, "base and head snapshot ids required")
		return
	}
	d, err := s.svc.Diagnosis.Create(req.BaseSnapshotID, req.HeadSnapshotID)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) listDiagnoses(w http.ResponseWriter, r *http.Request) {
	list, err := s.svc.Diagnosis.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) getDiagnosis(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.svc.Diagnosis.Get(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) runDiagnosis(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, an, err := s.svc.Diagnosis.Run(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"diagnosis":       d,
		"analysis":        an,
	})
}

func (s *Server) diagnosisPaths(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	paths, err := s.svc.Diagnosis.Paths(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, paths)
}

func (s *Server) explainDiagnosis(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		Explanation string `json:"explanation"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	d, err := s.svc.Diagnosis.Explain(id, req.Explanation)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) closeDiagnosis(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	d, err := s.svc.Diagnosis.Close(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// ---- 规则 ----

func (s *Server) createRule(w http.ResponseWriter, r *http.Request) {
	var req model.Rule
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	rule, err := s.svc.Rules.Create(&req)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) listRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.svc.Rules.List()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) getRule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	rule, err := s.svc.Rules.Get(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) updateRule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	var req struct {
		GeneratorPattern string `json:"generator_pattern"`
		OutputPattern    string `json:"output_pattern"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	rule, err := s.svc.Rules.Update(id, req.GeneratorPattern, req.OutputPattern)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) publishRule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	rule, err := s.svc.Rules.Publish(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) retireRule(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	rule, err := s.svc.Rules.Retire(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) ruleVersions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	versions, err := s.svc.Rules.Versions(id)
	if err != nil {
		writeErr(w, statusCode(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, versions)
}

// ---- 运维 ----

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.svc.Stats()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "task205-incrdiag"})
}
