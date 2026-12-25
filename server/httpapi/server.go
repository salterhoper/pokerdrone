// Package httpapi exposes the REST + SSE API consumed by the Android app.
package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"pokerdrone/db"
	"pokerdrone/engine"
	"pokerdrone/events"
	"pokerdrone/llm"
)

// Server bundles the HTTP dependencies.
type Server struct {
	store     *db.Store
	bus       *events.Bus
	reg       *llm.Registry
	eng       *engine.Engine
	jwtSecret []byte
}

func New(store *db.Store, bus *events.Bus, reg *llm.Registry, eng *engine.Engine, jwtSecret string) *Server {
	secret := []byte(jwtSecret)
	if len(secret) == 0 {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		secret = []byte(hex.EncodeToString(b))
		log.Printf("httpapi: no JWT secret configured; generated an ephemeral one (sessions reset on restart)")
	}
	return &Server{store: store, bus: bus, reg: reg, eng: eng, jwtSecret: secret}
}

// Handler builds the router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public.
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /setup", s.handleSetup)
	mux.HandleFunc("POST /api/login", s.handleLogin)

	// Authenticated.
	mux.Handle("GET /api/projects", s.auth(s.handleListProjects))
	mux.Handle("POST /api/projects", s.auth(s.handleCreateProject))

	mux.Handle("GET /api/tasks", s.auth(s.handleListTasks))
	mux.Handle("POST /api/tasks", s.auth(s.handleCreateTask))
	mux.Handle("GET /api/tasks/{id}", s.auth(s.handleGetTask))
	mux.Handle("POST /api/tasks/{id}/pause", s.auth(s.handlePauseTask))
	mux.Handle("POST /api/tasks/{id}/resume", s.auth(s.handleResumeTask))
	mux.Handle("GET /api/tasks/{id}/graph", s.auth(s.handleTaskGraph))
	mux.Handle("GET /api/tasks/{id}/assets", s.auth(s.handleTaskAssets))
	mux.Handle("GET /api/tasks/{id}/findings", s.auth(s.handleTaskFindings))
	mux.Handle("GET /api/tasks/{id}/steps", s.auth(s.handleTaskSteps))
	mux.Handle("GET /api/tasks/{id}/scope", s.auth(s.handleListScope))
	mux.Handle("POST /api/tasks/{id}/scope", s.auth(s.handleAddScope))
	mux.Handle("GET /api/tasks/{id}/approvals", s.auth(s.handleListApprovals))
	mux.Handle("PUT /api/tasks/{id}/settings", s.auth(s.handleUpdateTaskSettings))

	// SSE needs token via query param (EventSource can't set headers).
	mux.HandleFunc("GET /api/tasks/{id}/events", s.handleEvents)

	mux.Handle("POST /api/approvals/{id}/approve", s.auth(s.handleApprove))
	mux.Handle("POST /api/approvals/{id}/deny", s.auth(s.handleDeny))

	mux.Handle("GET /api/config/llm", s.auth(s.handleGetLLM))
	mux.Handle("PUT /api/config/llm", s.auth(s.handleSetLLM))
	mux.Handle("GET /api/config/agents", s.auth(s.handleGetAgents))
	mux.Handle("PUT /api/config/agents", s.auth(s.handleSetAgents))

	// Agent roster (per-role model / prompt overrides).
	mux.Handle("GET /api/agents", s.auth(s.handleListAgents))
	mux.Handle("POST /api/agents", s.auth(s.handleCreateAgent))
	mux.Handle("PUT /api/agents/{id}", s.auth(s.handleUpdateAgent))
	mux.Handle("DELETE /api/agents/{id}", s.auth(s.handleDeleteAgent))

	// MCP servers.
	mux.Handle("GET /api/mcp", s.auth(s.handleListMCP))
	mux.Handle("POST /api/mcp", s.auth(s.handleCreateMCP))
	mux.Handle("PUT /api/mcp/{id}", s.auth(s.handleUpdateMCP))
	mux.Handle("DELETE /api/mcp/{id}", s.auth(s.handleDeleteMCP))

	// Skills.
	mux.Handle("GET /api/skills", s.auth(s.handleListSkills))
	mux.Handle("POST /api/skills", s.auth(s.handleCreateSkill))
	mux.Handle("PUT /api/skills/{id}", s.auth(s.handleUpdateSkill))
	mux.Handle("DELETE /api/skills/{id}", s.auth(s.handleDeleteSkill))

	// Device push registration.
	mux.Handle("POST /api/devices", s.auth(s.handleRegisterDevice))
	mux.Handle("DELETE /api/devices/{token}", s.auth(s.handleUnregisterDevice))

	return withCORS(mux)
}

// ---- middleware ----

type ctxKey string

const userKey ctxKey = "user"

func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		uid, err := s.verify(tok)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey, uid)))
	})
}

func bearer(r *http.Request) string {
	h := r.Header.Get("Authorization")
	if strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return r.URL.Query().Get("token") // for SSE
}

func withCORS(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.ServeHTTP(w, r)
	})
}

// ---- JWT ----

func (s *Server) issue(userID, username string) (string, error) {
	claims := jwt.MapClaims{
		"sub": userID, "username": username,
		"exp": time.Now().Add(7 * 24 * time.Hour).Unix(),
		"iat": time.Now().Unix(),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtSecret)
}

var errAuth = errors.New("unauthorized")

func (s *Server) verify(tok string) (string, error) {
	if tok == "" {
		return "", errAuth
	}
	parsed, err := jwt.Parse(tok, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errAuth
		}
		return s.jwtSecret, nil
	})
	if err != nil || !parsed.Valid {
		return "", errAuth
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return "", errAuth
	}
	sub, _ := claims["sub"].(string)
	if sub == "" {
		return "", errAuth
	}
	return sub, nil
}

// ---- auth endpoints ----

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	n, _ := s.store.CountUsers(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "setup_complete": n > 0})
}

type credsReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	n, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if n > 0 {
		writeErr(w, http.StatusConflict, "setup already complete")
		return
	}
	var req credsReq
	if !decode(w, r, &req) {
		return
	}
	if len(req.Username) < 3 || len(req.Password) < 8 {
		writeErr(w, http.StatusBadRequest, "username >=3 and password >=8 chars required")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	u, err := s.store.CreateUser(r.Context(), req.Username, string(hash), "admin")
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tok, _ := s.issue(u.ID, u.Username)
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "username": u.Username})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req credsReq
	if !decode(w, r, &req) {
		return
	}
	u, err := s.store.GetUserByUsername(r.Context(), req.Username)
	if err != nil {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)) != nil {
		writeErr(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	tok, _ := s.issue(u.ID, u.Username)
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "username": u.Username})
}

// ---- JSON helpers ----

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"error": msg})
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	return true
}
