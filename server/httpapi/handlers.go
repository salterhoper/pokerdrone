package httpapi

import (
	"net/http"

	"pokerdrone/llm"
	"pokerdrone/model"
)

// ---- projects ----

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	ps, err := s.store.ListProjects(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	p, err := s.store.CreateProject(r.Context(), req.Name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

// ---- tasks ----

type createTaskReq struct {
	ProjectID  string             `json:"project_id"`
	Goal       string             `json:"goal"`
	Authorized bool               `json:"authorized"`
	Autonomous bool               `json:"autonomous"`
	Settings   model.TaskSettings `json:"settings"`
	Scope      []struct {
		Kind    string `json:"kind"`
		Pattern string `json:"pattern"`
	} `json:"scope"`
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req createTaskReq
	if !decode(w, r, &req) {
		return
	}
	if req.Goal == "" {
		writeErr(w, http.StatusBadRequest, "goal required")
		return
	}
	if !req.Authorized {
		writeErr(w, http.StatusBadRequest, "authorization acknowledgement required: set authorized=true to confirm you are permitted to test these targets")
		return
	}
	// Require at least one allow rule so scope is mandatory.
	hasAllow := false
	for _, sc := range req.Scope {
		if sc.Kind == model.ScopeAllow && sc.Pattern != "" {
			hasAllow = true
		}
	}
	if !hasAllow {
		writeErr(w, http.StatusBadRequest, "at least one allow scope rule is required")
		return
	}

	projectID := req.ProjectID
	if projectID == "" {
		p, err := s.store.GetOrCreateDefaultProject(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		projectID = p.ID
	}

	task, err := s.store.CreateTask(r.Context(), projectID, req.Goal, req.Authorized, req.Autonomous, req.Settings)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Seed the goal node and scope rules.
	_, _ = s.store.CreateNode(r.Context(), task.ID, model.NodeGoal, "active", req.Goal, nil)
	for _, sc := range req.Scope {
		if sc.Kind == model.ScopeAllow || sc.Kind == model.ScopeBlock {
			_, _ = s.store.AddScopeRule(r.Context(), task.ID, sc.Kind, sc.Pattern)
		}
	}

	if err := s.eng.StartTask(task.ID); err != nil {
		writeErr(w, http.StatusInternalServerError, "created but failed to start: "+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, task)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	ts, err := s.store.ListTasks(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ts)
}

func (s *Server) handleGetTask(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTask(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handlePauseTask(w http.ResponseWriter, r *http.Request) {
	s.eng.Pause(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"status": "paused"})
}

func (s *Server) handleResumeTask(w http.ResponseWriter, r *http.Request) {
	if err := s.eng.Resume(r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "running"})
}

func (s *Server) handleTaskGraph(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	nodes, err := s.store.ListNodes(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	edges, _ := s.store.ListEdges(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes, "edges": edges})
}

func (s *Server) handleTaskAssets(w http.ResponseWriter, r *http.Request) {
	t, err := s.store.GetTask(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	assets, err := s.store.ListAssetsByProject(r.Context(), t.ProjectID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, assets)
}

func (s *Server) handleTaskFindings(w http.ResponseWriter, r *http.Request) {
	nodes, err := s.store.ListNodes(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]model.ExplorationNode, 0)
	for _, n := range nodes {
		if n.Type == model.NodeFinding {
			out = append(out, n)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleTaskSteps(w http.ResponseWriter, r *http.Request) {
	steps, err := s.store.ListStepsByTask(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, steps)
}

// ---- scope ----

func (s *Server) handleListScope(w http.ResponseWriter, r *http.Request) {
	rules, err := s.store.ListScopeRules(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) handleAddScope(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind    string `json:"kind"`
		Pattern string `json:"pattern"`
	}
	if !decode(w, r, &req) {
		return
	}
	if (req.Kind != model.ScopeAllow && req.Kind != model.ScopeBlock) || req.Pattern == "" {
		writeErr(w, http.StatusBadRequest, "kind must be allow|block and pattern required")
		return
	}
	rule, err := s.store.AddScopeRule(r.Context(), r.PathValue("id"), req.Kind, req.Pattern)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

// ---- approvals ----

func (s *Server) handleListApprovals(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	aps, err := s.store.ListApprovals(r.Context(), r.PathValue("id"), status)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, aps)
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	s.decide(w, r, model.ApprovalApproved)
}
func (s *Server) handleDeny(w http.ResponseWriter, r *http.Request) {
	s.decide(w, r, model.ApprovalDenied)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request, status string) {
	id := r.PathValue("id")
	ap, err := s.store.GetApproval(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "approval not found")
		return
	}
	if err := s.store.SetApprovalStatus(r.Context(), id, status); err != nil {
		writeErr(w, http.StatusConflict, "already decided or not found")
		return
	}
	s.bus.Emit(ap.TaskID, "approval", "approval "+status, map[string]any{"approval_id": id, "status": status})
	s.eng.Wake(ap.TaskID)
	writeJSON(w, http.StatusOK, map[string]any{"status": status})
}

// ---- config ----

func (s *Server) handleGetLLM(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.reg.Settings()) // API key is redacted
}

func (s *Server) handleSetLLM(w http.ResponseWriter, r *http.Request) {
	var req llm.Settings
	if !decode(w, r, &req) {
		return
	}
	if err := s.reg.Set(req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// Persist so it survives restarts (self-hosted DB).
	_ = s.store.SetConfig(r.Context(), "llm", req)
	writeJSON(w, http.StatusOK, s.reg.Settings())
}

func (s *Server) handleGetAgents(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"workers": s.eng.Workers()})
}

func (s *Server) handleSetAgents(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Workers int `json:"workers"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Workers < 1 || req.Workers > 10 {
		writeErr(w, http.StatusBadRequest, "workers must be 1..10")
		return
	}
	s.eng.SetWorkers(req.Workers)
	_ = s.store.SetConfig(r.Context(), "workers", req.Workers)
	writeJSON(w, http.StatusOK, map[string]any{"workers": req.Workers})
}
