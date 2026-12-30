package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamableHTTPInitializeAndToolCalls(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	handler := NewStreamableHTTPHandler(srv)
	ts := httptest.NewServer(handler)
	defer ts.Close()

	mcpURL := ts.URL + "/mcp"

	// 1. POST without Mcp-Session-Id for non-initialize must fail with 400.
	nonInitBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	resp, err := http.Post(mcpURL, "application/json", strings.NewReader(nonInitBody))
	if err != nil {
		t.Fatalf("POST non-init: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("POST without session id status = %d, want 400", resp.StatusCode)
	}

	// 2. POST initialize creates a session and returns Mcp-Session-Id.
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"http-test","version":"1.0"}}}`
	initResp, err := http.Post(mcpURL, "application/json", strings.NewReader(initBody))
	if err != nil {
		t.Fatalf("POST initialize: %v", err)
	}
	defer initResp.Body.Close()
	if initResp.StatusCode != http.StatusOK {
		t.Fatalf("initialize status = %d, want 200", initResp.StatusCode)
	}
	sessionID := initResp.Header.Get(HeaderSessionID)
	if sessionID == "" {
		t.Fatalf("expected non-empty %s header", HeaderSessionID)
	}

	// 3. POST notification returns 202 Accepted.
	notifReq, _ := http.NewRequest(http.MethodPost, mcpURL, strings.NewReader(`{"jsonrpc":"2.0","method":"notifications/initialized"}`))
	notifReq.Header.Set("Content-Type", "application/json")
	notifReq.Header.Set(HeaderSessionID, sessionID)
	notifResp, err := http.DefaultClient.Do(notifReq)
	if err != nil {
		t.Fatalf("POST notification: %v", err)
	}
	_ = notifResp.Body.Close()
	if notifResp.StatusCode != http.StatusAccepted {
		t.Fatalf("notification status = %d, want 202", notifResp.StatusCode)
	}

	// 4. POST tools/call graph.query and namespace.fork with Mcp-Session-Id.
	callReqBody := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"graph.query","arguments":{"symbol":"Compute","depth":1}}}`
	callReq, _ := http.NewRequest(http.MethodPost, mcpURL, strings.NewReader(callReqBody))
	callReq.Header.Set("Content-Type", "application/json")
	callReq.Header.Set(HeaderSessionID, sessionID)
	callResp, err := http.DefaultClient.Do(callReq)
	if err != nil {
		t.Fatalf("POST graph.query: %v", err)
	}
	defer callResp.Body.Close()
	if callResp.StatusCode != http.StatusOK {
		t.Fatalf("graph.query status = %d, want 200", callResp.StatusCode)
	}
	rawBody, _ := io.ReadAll(callResp.Body)
	var rpcResp rpcResponse
	if err := json.Unmarshal(rawBody, &rpcResp); err != nil {
		t.Fatalf("unmarshal graph.query response: %v", err)
	}
	if rpcResp.Error != nil {
		t.Fatalf("graph.query rpc error: %+v", rpcResp.Error)
	}
	if !bytes.Contains(rpcResp.Result, []byte("Helper")) {
		t.Fatalf("expected Helper in graph.query result, got %s", string(rpcResp.Result))
	}

	// 5. POST namespace.fork with Mcp-Session-Id.
	forkBody := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"namespace.fork","arguments":{"intent_id":"http-intent","base_changeset_id":"cs-1"}}}`
	forkReq, _ := http.NewRequest(http.MethodPost, mcpURL, strings.NewReader(forkBody))
	forkReq.Header.Set("Content-Type", "application/json")
	forkReq.Header.Set(HeaderSessionID, sessionID)
	forkResp, err := http.DefaultClient.Do(forkReq)
	if err != nil {
		t.Fatalf("POST namespace.fork: %v", err)
	}
	_ = forkResp.Body.Close()
	if forkResp.StatusCode != http.StatusOK {
		t.Fatalf("namespace.fork status = %d, want 200", forkResp.StatusCode)
	}
}

func TestStreamableHTTPSSEAndSessionDelete(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	handler := NewStreamableHTTPHandler(srv)
	ts := httptest.NewServer(handler)
	defer ts.Close()

	mcpURL := ts.URL + "/mcp"

	// Initialize session.
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`
	initResp, err := http.Post(mcpURL, "application/json", strings.NewReader(initBody))
	if err != nil {
		t.Fatalf("POST initialize: %v", err)
	}
	_ = initResp.Body.Close()
	sessionID := initResp.Header.Get(HeaderSessionID)
	if sessionID == "" {
		t.Fatalf("missing session id")
	}

	// GET /mcp opens SSE stream.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	getReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, mcpURL, nil)
	getReq.Header.Set("Accept", "text/event-stream")
	getReq.Header.Set(HeaderSessionID, sessionID)
	sseResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("GET /mcp SSE: %v", err)
	}
	if sseResp.StatusCode != http.StatusOK {
		_ = sseResp.Body.Close()
		t.Fatalf("GET /mcp status = %d, want 200", sseResp.StatusCode)
	}
	if ct := sseResp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		_ = sseResp.Body.Close()
		t.Fatalf("GET /mcp Content-Type = %q, want text/event-stream", ct)
	}
	reader := bufio.NewReader(sseResp.Body)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = sseResp.Body.Close()
		t.Fatalf("read initial SSE comment: %v", err)
	}
	if !strings.HasPrefix(line, ":") {
		_ = sseResp.Body.Close()
		t.Fatalf("expected SSE keepalive comment, got %q", line)
	}
	_ = sseResp.Body.Close()

	// DELETE /mcp terminates the session.
	delReq, _ := http.NewRequest(http.MethodDelete, mcpURL, nil)
	delReq.Header.Set(HeaderSessionID, sessionID)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE /mcp: %v", err)
	}
	_ = delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK && delResp.StatusCode != http.StatusNoContent {
		t.Fatalf("DELETE /mcp status = %d, want 200 or 204", delResp.StatusCode)
	}

	// Subsequent POST with terminated session ID must return 404.
	afterReq, _ := http.NewRequest(http.MethodPost, mcpURL, strings.NewReader(`{"jsonrpc":"2.0","id":9,"method":"ping"}`))
	afterReq.Header.Set("Content-Type", "application/json")
	afterReq.Header.Set(HeaderSessionID, sessionID)
	afterResp, err := http.DefaultClient.Do(afterReq)
	if err != nil {
		t.Fatalf("POST after DELETE: %v", err)
	}
	_ = afterResp.Body.Close()
	if afterResp.StatusCode != http.StatusNotFound {
		t.Fatalf("POST after DELETE status = %d, want 404", afterResp.StatusCode)
	}
}

func TestStreamableHTTPBatchTTLAndSSEPush(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	handler := NewStreamableHTTPHandlerWithTTL(srv, 60*time.Millisecond)
	ts := httptest.NewServer(handler)
	defer ts.Close()

	mcpURL := ts.URL + "/mcp"

	// 1. Batch JSON-RPC containing initialize + tools/list.
	batchBody := `[
		{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}},
		{"jsonrpc":"2.0","id":2,"method":"tools/list"}
	]`
	batchResp, err := http.Post(mcpURL, "application/json", strings.NewReader(batchBody))
	if err != nil {
		t.Fatalf("POST batch: %v", err)
	}
	defer batchResp.Body.Close()
	if batchResp.StatusCode != http.StatusOK {
		t.Fatalf("batch status = %d, want 200", batchResp.StatusCode)
	}
	sessionID := batchResp.Header.Get(HeaderSessionID)
	if sessionID == "" {
		t.Fatalf("missing session id from batch initialize")
	}
	rawBatch, _ := io.ReadAll(batchResp.Body)
	var batchItems []rpcResponse
	if err := json.Unmarshal(rawBatch, &batchItems); err != nil || len(batchItems) != 2 {
		t.Fatalf("expected 2 batch responses, got %s (%v)", string(rawBatch), err)
	}

	// 2. SSE PushEvent delivers data frame over GET /mcp.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	getReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, mcpURL, nil)
	getReq.Header.Set(HeaderSessionID, sessionID)
	sseResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("GET /mcp: %v", err)
	}
	defer sseResp.Body.Close()

	reader := bufio.NewReader(sseResp.Body)
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatalf("read sse comment: %v", err)
	}
	if _, err := reader.ReadString('\n'); err != nil {
		t.Fatalf("read sse blank line: %v", err)
	}

	if !handler.PushEvent(sessionID, []byte(`{"jsonrpc":"2.0","method":"notifications/updated"}`)) {
		t.Fatalf("PushEvent returned false for active session")
	}
	dataLine, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read pushed SSE event: %v", err)
	}
	if !strings.HasPrefix(dataLine, "data: ") || !strings.Contains(dataLine, "notifications/updated") {
		t.Fatalf("unexpected pushed SSE line: %q", dataLine)
	}
	cancel()

	// 3. Session expires after TTL.
	time.Sleep(100 * time.Millisecond)
	expiredReq, _ := http.NewRequest(http.MethodPost, mcpURL, strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`))
	expiredReq.Header.Set("Content-Type", "application/json")
	expiredReq.Header.Set(HeaderSessionID, sessionID)
	expiredResp, err := http.DefaultClient.Do(expiredReq)
	if err != nil {
		t.Fatalf("POST expired session: %v", err)
	}
	_ = expiredResp.Body.Close()
	if expiredResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expired session status = %d, want 404", expiredResp.StatusCode)
	}
}
