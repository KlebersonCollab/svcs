package mcp

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
)

const (
	// HeaderSessionID is the MCP 2025-03-26 Streamable HTTP session header.
	HeaderSessionID = "Mcp-Session-Id"
)

type streamSession struct {
	id     string
	closed chan struct{}
	once   sync.Once
}

func (s *streamSession) close() {
	s.once.Do(func() {
		close(s.closed)
	})
}

// StreamableHTTPHandler implements the MCP 2025-03-26 Streamable HTTP transport on /mcp.
type StreamableHTTPHandler struct {
	server   *Server
	mu       sync.RWMutex
	sessions map[string]*streamSession
}

// NewStreamableHTTPHandler returns an http.Handler serving the /mcp endpoint.
func NewStreamableHTTPHandler(srv *Server) *StreamableHTTPHandler {
	h := &StreamableHTTPHandler{
		server:   srv,
		sessions: make(map[string]*streamSession),
	}
	return h
}

// ServeHTTP routes /mcp requests across POST, GET, and DELETE.
func (h *StreamableHTTPHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}

	switch r.Method {
	case http.MethodPost:
		h.handlePost(w, r)
	case http.MethodGet:
		h.handleGet(w, r)
	case http.MethodDelete:
		h.handleDelete(w, r)
	default:
		w.Header().Set("Allow", "POST, GET, DELETE")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *StreamableHTTPHandler) handlePost(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}

	var probe jsonRPCRequest
	if err := json.Unmarshal(body, &probe); err != nil {
		resp, _ := h.server.HandleJSON(r.Context(), body)
		writeJSONResponse(w, http.StatusBadRequest, "", resp)
		return
	}

	sessionID := r.Header.Get(HeaderSessionID)
	if probe.Method == "initialize" {
		if sessionID == "" {
			sessionID = newSessionID()
		}
		h.registerSession(sessionID)
		resp, ok := h.server.HandleJSON(r.Context(), body)
		if !ok {
			w.Header().Set(HeaderSessionID, sessionID)
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSONResponse(w, http.StatusOK, sessionID, resp)
		return
	}

	if sessionID == "" {
		http.Error(w, "missing Mcp-Session-Id header", http.StatusBadRequest)
		return
	}
	if !h.hasSession(sessionID) {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	resp, ok := h.server.HandleJSON(r.Context(), body)
	if !ok {
		w.Header().Set(HeaderSessionID, sessionID)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSONResponse(w, http.StatusOK, sessionID, resp)
}

func (h *StreamableHTTPHandler) handleGet(w http.ResponseWriter, r *http.Request) {
	sessionID := r.Header.Get(HeaderSessionID)
	if sessionID == "" {
		http.Error(w, "missing Mcp-Session-Id header", http.StatusBadRequest)
		return
	}
	sess := h.getSession(sessionID)
	if sess == nil {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set(HeaderSessionID, sessionID)
	w.WriteHeader(http.StatusOK)

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()

	select {
	case <-r.Context().Done():
	case <-sess.closed:
	}
}

func (h *StreamableHTTPHandler) handleDelete(w http.ResponseWriter, r *http.Request) {
	sessionID := r.Header.Get(HeaderSessionID)
	if sessionID == "" {
		http.Error(w, "missing Mcp-Session-Id header", http.StatusBadRequest)
		return
	}
	if !h.deleteSession(sessionID) {
		http.Error(w, "session not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *StreamableHTTPHandler) registerSession(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, exists := h.sessions[id]; !exists {
		h.sessions[id] = &streamSession{
			id:     id,
			closed: make(chan struct{}),
		}
	}
}

func (h *StreamableHTTPHandler) hasSession(id string) bool {
	return h.getSession(id) != nil
}

func (h *StreamableHTTPHandler) getSession(id string) *streamSession {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.sessions[id]
}

func (h *StreamableHTTPHandler) deleteSession(id string) bool {
	h.mu.Lock()
	sess, ok := h.sessions[id]
	if ok {
		delete(h.sessions, id)
	}
	h.mu.Unlock()
	if ok {
		sess.close()
	}
	return ok
}

func newSessionID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "svcs-session-fallback"
	}
	return hex.EncodeToString(buf[:])
}

func writeJSONResponse(w http.ResponseWriter, status int, sessionID string, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	if sessionID != "" {
		w.Header().Set(HeaderSessionID, sessionID)
	}
	w.WriteHeader(status)
	_, _ = w.Write(body)
}
