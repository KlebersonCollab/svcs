package mcp

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const (
	// HeaderSessionID is the MCP 2025-03-26 Streamable HTTP session header.
	HeaderSessionID = "Mcp-Session-Id"
	// DefaultSessionTTL is the default idle expiration duration for HTTP MCP sessions.
	DefaultSessionTTL = 30 * time.Minute
)

type streamSession struct {
	id       string
	lastSeen time.Time
	events   chan []byte
	closed   chan struct{}
	once     sync.Once
}

func (s *streamSession) close() {
	s.once.Do(func() {
		close(s.closed)
	})
}

// StreamableHTTPHandler implements the MCP 2025-03-26 Streamable HTTP transport on /mcp.
type StreamableHTTPHandler struct {
	server   *Server
	ttl      time.Duration
	now      func() time.Time
	mu       sync.RWMutex
	sessions map[string]*streamSession
}

// NewStreamableHTTPHandler returns an http.Handler serving the /mcp endpoint with DefaultSessionTTL.
func NewStreamableHTTPHandler(srv *Server) *StreamableHTTPHandler {
	return NewStreamableHTTPHandlerWithTTL(srv, DefaultSessionTTL)
}

// NewStreamableHTTPHandlerWithTTL returns an http.Handler serving /mcp with an explicit session TTL.
func NewStreamableHTTPHandlerWithTTL(srv *Server, ttl time.Duration) *StreamableHTTPHandler {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	return &StreamableHTTPHandler{
		server:   srv,
		ttl:      ttl,
		now:      time.Now,
		sessions: make(map[string]*streamSession),
	}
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

	trimmed := bytes.TrimSpace(body)
	if bytes.HasPrefix(trimmed, []byte("[")) {
		h.handleBatchPost(w, r, trimmed)
		return
	}

	var probe jsonRPCRequest
	if err := json.Unmarshal(trimmed, &probe); err != nil {
		resp, _ := h.server.HandleJSON(r.Context(), trimmed)
		writeJSONResponse(w, http.StatusBadRequest, "", resp)
		return
	}

	sessionID := r.Header.Get(HeaderSessionID)
	if probe.Method == "initialize" {
		if sessionID == "" {
			sessionID = newSessionID()
		}
		h.registerSession(sessionID)
		resp, ok := h.server.HandleJSON(r.Context(), trimmed)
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

	resp, ok := h.server.HandleJSON(r.Context(), trimmed)
	if !ok {
		w.Header().Set(HeaderSessionID, sessionID)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSONResponse(w, http.StatusOK, sessionID, resp)
}

func (h *StreamableHTTPHandler) handleBatchPost(w http.ResponseWriter, r *http.Request, body []byte) {
	var items []json.RawMessage
	if err := json.Unmarshal(body, &items); err != nil || len(items) == 0 {
		resp := marshalRPCResponse(jsonRPCResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &RPCError{Code: ErrCodeInvalidRequest, Message: "invalid json-rpc batch"},
		})
		writeJSONResponse(w, http.StatusBadRequest, "", resp)
		return
	}

	hasInit := false
	for _, item := range items {
		var probe jsonRPCRequest
		if json.Unmarshal(item, &probe) == nil && probe.Method == "initialize" {
			hasInit = true
			break
		}
	}

	sessionID := r.Header.Get(HeaderSessionID)
	if hasInit {
		if sessionID == "" {
			sessionID = newSessionID()
		}
		h.registerSession(sessionID)
	} else {
		if sessionID == "" {
			http.Error(w, "missing Mcp-Session-Id header", http.StatusBadRequest)
			return
		}
		if !h.hasSession(sessionID) {
			http.Error(w, "session not found", http.StatusNotFound)
			return
		}
	}

	var responses []json.RawMessage
	for _, item := range items {
		resp, ok := h.server.HandleJSON(r.Context(), item)
		if ok {
			responses = append(responses, resp)
		}
	}
	if len(responses) == 0 {
		w.Header().Set(HeaderSessionID, sessionID)
		w.WriteHeader(http.StatusAccepted)
		return
	}
	out, _ := json.Marshal(responses)
	writeJSONResponse(w, http.StatusOK, sessionID, out)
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

	for {
		select {
		case <-r.Context().Done():
			return
		case <-sess.closed:
			return
		case ev := <-sess.events:
			_, _ = fmt.Fprintf(w, "data: %s\n\n", ev)
			flusher.Flush()
		}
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
	now := h.now()
	h.mu.Lock()
	var expired []*streamSession
	for k, s := range h.sessions {
		if h.ttl > 0 && now.Sub(s.lastSeen) > h.ttl {
			expired = append(expired, s)
			delete(h.sessions, k)
		}
	}
	if sess, exists := h.sessions[id]; exists {
		sess.lastSeen = now
	} else {
		h.sessions[id] = &streamSession{
			id:       id,
			lastSeen: now,
			events:   make(chan []byte, 64),
			closed:   make(chan struct{}),
		}
	}
	h.mu.Unlock()
	for _, s := range expired {
		s.close()
	}
}

func (h *StreamableHTTPHandler) hasSession(id string) bool {
	return h.getSession(id) != nil
}

func (h *StreamableHTTPHandler) getSession(id string) *streamSession {
	now := h.now()
	h.mu.Lock()
	sess, ok := h.sessions[id]
	if !ok {
		h.mu.Unlock()
		return nil
	}
	if h.ttl > 0 && now.Sub(sess.lastSeen) > h.ttl {
		delete(h.sessions, id)
		h.mu.Unlock()
		sess.close()
		return nil
	}
	sess.lastSeen = now
	h.mu.Unlock()
	return sess
}

// PushEvent enqueues a JSON-RPC notification/event onto an active SSE session stream.
func (h *StreamableHTTPHandler) PushEvent(sessionID string, payload []byte) bool {
	sess := h.getSession(sessionID)
	if sess == nil {
		return false
	}
	cp := append([]byte(nil), payload...)
	select {
	case sess.events <- cp:
		return true
	default:
		return false
	}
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
