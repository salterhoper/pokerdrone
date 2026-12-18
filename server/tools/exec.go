// Package tools runs the concrete actions a worker can take (shell, nmap, HTTP).
// All calls are gated by package guard before reaching here.
package tools

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

const maxOutput = 8000 // truncate tool output to keep LLM context bounded

// Executor runs external tools with timeouts and captured output.
type Executor struct {
	Timeout time.Duration
	HTTP    *http.Client
}

func NewExecutor() *Executor {
	return &Executor{
		Timeout: 90 * time.Second,
		HTTP:    &http.Client{Timeout: 60 * time.Second},
	}
}

func truncate(s string) string {
	if len(s) > maxOutput {
		return s[:maxOutput] + "\n...[truncated]"
	}
	return s
}

// RunBash executes a command through bash -lc with a timeout.
func (e *Executor) RunBash(ctx context.Context, command string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "bash", "-lc", command)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	res := truncate(out.String())
	if cctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("timed out after %s", e.Timeout)
	}
	if err != nil {
		return res, fmt.Errorf("exit: %w", err)
	}
	return res, nil
}

// RunNmap runs nmap against a single target with caller-supplied extra args.
// Dangerous/noisy phases are left to scope+approval gating upstream.
func (e *Executor) RunNmap(ctx context.Context, target, extraArgs string) (string, error) {
	if _, err := exec.LookPath("nmap"); err != nil {
		return "", fmt.Errorf("nmap not installed on server")
	}
	args := strings.Fields(extraArgs)
	args = append(args, target)
	cctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "nmap", args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	res := truncate(out.String())
	if cctx.Err() == context.DeadlineExceeded {
		return res, fmt.Errorf("timed out after %s", e.Timeout)
	}
	if err != nil {
		return res, fmt.Errorf("nmap exit: %w", err)
	}
	return res, nil
}

// HTTPRequest performs a single HTTP request and returns status + headers + body.
func (e *Executor) HTTPRequest(ctx context.Context, method, url, body string) (string, error) {
	if method == "" {
		method = http.MethodGet
	}
	cctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req, err := http.NewRequestWithContext(cctx, strings.ToUpper(method), url, rdr)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "PocketAutopilot/0.1")
	res, err := e.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, maxOutput))
	var sb strings.Builder
	fmt.Fprintf(&sb, "HTTP %s\n", res.Status)
	for k, v := range res.Header {
		fmt.Fprintf(&sb, "%s: %s\n", k, strings.Join(v, ", "))
	}
	sb.WriteString("\n")
	sb.Write(b)
	return truncate(sb.String()), nil
}
