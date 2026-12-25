package httpapi

import (
	"net/http"

	"pokerdrone/model"
)

// ---- task settings ----

func (s *Server) handleUpdateTaskSettings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Autonomous bool               `json:"autonomous"`
		Settings   model.TaskSettings `json:"settings"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	if err := s.store.UpdateTaskSettings(r.Context(), id, req.Autonomous, req.Settings); err != nil {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	t, _ := s.store.GetTask(r.Context(), id)
	writeJSON(w, http.StatusOK, t)
}

// ---- agents ----

func (s *Server) handleListAgents(w http.ResponseWriter, r *http.Request) {
	a, err := s.store.ListAgents(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleCreateAgent(w http.ResponseWriter, r *http.Request) {
	var a model.Agent
	if !decode(w, r, &a) {
		return
	}
	if !validRole(a.Role) || a.Name == "" {
		writeErr(w, http.StatusBadRequest, "role must be goals|planner|worker and name is required")
		return
	}
	created, err := s.store.CreateAgent(r.Context(), a)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateAgent(w http.ResponseWriter, r *http.Request) {
	var a model.Agent
	if !decode(w, r, &a) {
		return
	}
	a.ID = r.PathValue("id")
	if !validRole(a.Role) || a.Name == "" {
		writeErr(w, http.StatusBadRequest, "role must be goals|planner|worker and name is required")
		return
	}
	if err := s.store.UpdateAgent(r.Context(), a); err != nil {
		writeErr(w, http.StatusNotFound, "agent not found")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAgent(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteAgent(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

func validRole(role string) bool {
	return role == "goals" || role == "planner" || role == "worker"
}

// ---- MCP servers ----

func (s *Server) handleListMCP(w http.ResponseWriter, r *http.Request) {
	servers, err := s.store.ListMCPServers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	for i := range servers {
		servers[i].Headers = redactHeaders(servers[i].Headers)
	}
	writeJSON(w, http.StatusOK, servers)
}

func (s *Server) handleCreateMCP(w http.ResponseWriter, r *http.Request) {
	var m model.MCPServer
	if !decode(w, r, &m) {
		return
	}
	if m.Name == "" {
		writeErr(w, http.StatusBadRequest, "name required")
		return
	}
	if m.Transport == "" {
		m.Transport = model.MCPTransportHTTP
	}
	if m.Transport == model.MCPTransportHTTP && m.URL == "" {
		writeErr(w, http.StatusBadRequest, "http transport requires a url")
		return
	}
	if m.Transport == model.MCPTransportStdio && m.Command == "" {
		writeErr(w, http.StatusBadRequest, "stdio transport requires a command")
		return
	}
	created, err := s.store.CreateMCPServer(r.Context(), m)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.eng.SyncMCP(r.Context())
	created.Headers = redactHeaders(created.Headers)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateMCP(w http.ResponseWriter, r *http.Request) {
	var m model.MCPServer
	if !decode(w, r, &m) {
		return
	}
	m.ID = r.PathValue("id")
	// Preserve stored secret header values when the client sends them redacted (empty).
	if existing, err := s.store.ListMCPServers(r.Context()); err == nil {
		for _, e := range existing {
			if e.ID != m.ID {
				continue
			}
			for k, v := range m.Headers {
				if v == "" {
					if sv, ok := e.Headers[k]; ok {
						m.Headers[k] = sv
					}
				}
			}
		}
	}
	if err := s.store.UpdateMCPServer(r.Context(), m); err != nil {
		writeErr(w, http.StatusNotFound, "mcp server not found")
		return
	}
	s.eng.SyncMCP(r.Context())
	m.Headers = redactHeaders(m.Headers)
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleDeleteMCP(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteMCPServer(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.eng.SyncMCP(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// redactHeaders keeps header names visible but hides secret values.
func redactHeaders(h map[string]string) map[string]string {
	if len(h) == 0 {
		return h
	}
	out := make(map[string]string, len(h))
	for k := range h {
		out[k] = ""
	}
	return out
}

// ---- skills ----

func (s *Server) handleListSkills(w http.ResponseWriter, r *http.Request) {
	sk, err := s.store.ListSkills(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleCreateSkill(w http.ResponseWriter, r *http.Request) {
	var sk model.Skill
	if !decode(w, r, &sk) {
		return
	}
	if sk.Name == "" || sk.Content == "" {
		writeErr(w, http.StatusBadRequest, "name and content required")
		return
	}
	created, err := s.store.CreateSkill(r.Context(), sk)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateSkill(w http.ResponseWriter, r *http.Request) {
	var sk model.Skill
	if !decode(w, r, &sk) {
		return
	}
	sk.ID = r.PathValue("id")
	if err := s.store.UpdateSkill(r.Context(), sk); err != nil {
		writeErr(w, http.StatusNotFound, "skill not found")
		return
	}
	writeJSON(w, http.StatusOK, sk)
}

func (s *Server) handleDeleteSkill(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSkill(r.Context(), r.PathValue("id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}

// ---- device tokens (push registration) ----

func (s *Server) handleRegisterDevice(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Token == "" {
		writeErr(w, http.StatusBadRequest, "token required")
		return
	}
	if err := s.store.UpsertDeviceToken(r.Context(), req.Token, req.Platform); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"registered": true})
}

func (s *Server) handleUnregisterDevice(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteDeviceToken(r.Context(), r.PathValue("token")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"unregistered": true})
}
