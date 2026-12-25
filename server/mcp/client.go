// Package mcp is a minimal Model Context Protocol client. It speaks JSON-RPC 2.0
// to configured MCP servers over two transports — streamable HTTP and local
// stdio — and exposes their tools to the worker agents.
//
// The implementation is deliberately small: it supports initialize, tools/list
// and tools/call, which is all the engine needs to let an agent discover and
// invoke MCP tools. It is not a full MCP SDK.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Tool is a single MCP-provided tool.
type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

const protocolVersion = "2024-11-05"

// rpcReq / rpcResp model JSON-RPC 2.0 frames.
type rpcReq struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// Client talks to one MCP server. Build it with NewHTTP or NewStdio, then call
// Connect once before ListTools / CallTool.
type Client struct {
	name      string
	transport string

	// http transport
	url     string
	headers map[string]string
	httpc   *http.Client

	// stdio transport
	command string
	args    []string
	cmd     *exec.Cmd
	stdin   io.WriteCloser

	mu        sync.Mutex
	nextID    int
	sessionID string
	connected bool

	// stdio response routing
	pending map[int]chan rpcResp
}

// NewHTTP builds a streamable-HTTP client.
func NewHTTP(name, url string, headers map[string]string) *Client {
	return &Client{
		name: name, transport: "http", url: url, headers: headers,
		httpc:   &http.Client{Timeout: 120 * time.Second},
		pending: map[int]chan rpcResp{},
	}
}

// NewStdio builds a stdio-subprocess client.
func NewStdio(name, command string, args []string) *Client {
	return &Client{
		name: name, transport: "stdio", command: command, args: args,
		pending: map[int]chan rpcResp{},
	}
}

// Name returns the configured server name.
func (c *Client) Name() string { return c.name }

func (c *Client) id() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	return c.nextID
}

// Connect performs the MCP initialize handshake.
func (c *Client) Connect(ctx context.Context) error {
	c.mu.Lock()
	if c.connected {
		c.mu.Unlock()
		return nil
	}
	c.mu.Unlock()

	if c.transport == "stdio" {
		if err := c.startStdio(ctx); err != nil {
			return err
		}
	}

	params := map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "pokerdrone", "version": "0.1"},
	}
	if _, err := c.call(ctx, "initialize", params); err != nil {
		return fmt.Errorf("mcp %s initialize: %w", c.name, err)
	}
	// Best-effort "initialized" notification (no response expected).
	_ = c.notify(ctx, "notifications/initialized", map[string]any{})

	c.mu.Lock()
	c.connected = true
	c.mu.Unlock()
	return nil
}

// ListTools returns the server's advertised tools.
func (c *Client) ListTools(ctx context.Context) ([]Tool, error) {
	raw, err := c.call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out.Tools, nil
}

// CallTool invokes a tool and returns its text content, flattened.
func (c *Client) CallTool(ctx context.Context, name string, args map[string]any) (string, error) {
	raw, err := c.call(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return "", err
	}
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return string(raw), nil
	}
	var sb strings.Builder
	for _, cnt := range out.Content {
		if cnt.Text != "" {
			sb.WriteString(cnt.Text)
			sb.WriteString("\n")
		}
	}
	res := strings.TrimSpace(sb.String())
	if out.IsError {
		return res, fmt.Errorf("tool reported error")
	}
	if res == "" {
		return string(raw), nil
	}
	return res, nil
}

// Close releases resources (stdio subprocess).
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stdin != nil {
		_ = c.stdin.Close()
	}
	if c.cmd != nil && c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	c.connected = false
}

// call dispatches a request/response pair on the active transport.
func (c *Client) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.id()
	req := rpcReq{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	if c.transport == "stdio" {
		return c.callStdio(ctx, id, req)
	}
	return c.callHTTP(ctx, req)
}

func (c *Client) notify(ctx context.Context, method string, params any) error {
	req := rpcReq{JSONRPC: "2.0", Method: method, Params: params}
	if c.transport == "stdio" {
		b, _ := json.Marshal(req)
		return c.writeStdio(b)
	}
	_, err := c.callHTTP(ctx, req)
	return err
}

// ---- HTTP transport ----

func (c *Client) callHTTP(ctx context.Context, req rpcReq) (json.RawMessage, error) {
	b, _ := json.Marshal(req)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json, text/event-stream")
	httpReq.Header.Set("MCP-Protocol-Version", protocolVersion)
	for k, v := range c.headers {
		if k != "" {
			httpReq.Header.Set(k, v)
		}
	}
	c.mu.Lock()
	sid := c.sessionID
	c.mu.Unlock()
	if sid != "" {
		httpReq.Header.Set("Mcp-Session-Id", sid)
	}

	res, err := c.httpc.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if s := res.Header.Get("Mcp-Session-Id"); s != "" {
		c.mu.Lock()
		c.sessionID = s
		c.mu.Unlock()
	}
	if res.StatusCode == http.StatusAccepted || req.ID == 0 {
		return json.RawMessage("{}"), nil // notification ack
	}
	if res.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("mcp http %d: %s", res.StatusCode, string(raw))
	}

	ct := res.Header.Get("Content-Type")
	if strings.Contains(ct, "text/event-stream") {
		return parseSSE(res.Body, req.ID)
	}
	raw, _ := io.ReadAll(res.Body)
	return decodeRPC(raw, req.ID)
}

// parseSSE scans an SSE body for the JSON-RPC response matching id.
func parseSSE(r io.Reader, id int) (json.RawMessage, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" {
			continue
		}
		if res, err := decodeRPC([]byte(data), id); err == nil {
			return res, nil
		}
	}
	return nil, fmt.Errorf("mcp: no matching response in stream")
}

func decodeRPC(raw []byte, id int) (json.RawMessage, error) {
	var resp rpcResp
	if err := json.Unmarshal(raw, &resp); err != nil {
		return nil, fmt.Errorf("mcp decode: %w", err)
	}
	if resp.ID != id {
		return nil, fmt.Errorf("mcp: id mismatch")
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("mcp rpc error %d: %s", resp.Error.Code, resp.Error.Message)
	}
	return resp.Result, nil
}

// ---- stdio transport ----

func (c *Client) startStdio(ctx context.Context) error {
	cmd := exec.Command(c.command, c.args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}
	c.mu.Lock()
	c.cmd = cmd
	c.stdin = stdin
	c.mu.Unlock()

	go c.readStdio(stdout)
	return nil
}

func (c *Client) readStdio(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var resp rpcResp
		if err := json.Unmarshal([]byte(line), &resp); err != nil {
			continue
		}
		c.mu.Lock()
		ch, ok := c.pending[resp.ID]
		if ok {
			delete(c.pending, resp.ID)
		}
		c.mu.Unlock()
		if ok {
			ch <- resp
		}
	}
}

func (c *Client) writeStdio(b []byte) error {
	c.mu.Lock()
	w := c.stdin
	c.mu.Unlock()
	if w == nil {
		return fmt.Errorf("mcp %s: stdio not started", c.name)
	}
	_, err := w.Write(append(b, '\n'))
	return err
}

func (c *Client) callStdio(ctx context.Context, id int, req rpcReq) (json.RawMessage, error) {
	ch := make(chan rpcResp, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	b, _ := json.Marshal(req)
	if err := c.writeStdio(b); err != nil {
		return nil, err
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(120 * time.Second):
		return nil, fmt.Errorf("mcp %s: timeout", c.name)
	case resp := <-ch:
		if resp.Error != nil {
			return nil, fmt.Errorf("mcp rpc error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	}
}
