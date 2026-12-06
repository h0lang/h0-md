package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Agent-Field/agentfield/sdk/go/agent"
)

const nativeSHA = "3d48841c2fda4c2184e14bcb7cd4ee6866b88d0c9fc2c307cef8f00a3ea4fe86"
const maxInput = 32768

type boundedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, fmt.Errorf("native output exceeds %d bytes", b.limit)
	}
	return b.Buffer.Write(p)
}

func checkNative(path string) error {
	if runtime.GOOS != "windows" || !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".exe") {
		return errors.New("recording requires an absolute Windows .exe path")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	if len(data) != 160256 || hex.EncodeToString(sum[:]) != nativeSHA {
		return errors.New("native size or checksum differs")
	}
	return nil
}

func markdownSkill(path string) agent.HandlerFunc {
	return func(ctx context.Context, input map[string]any) (any, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		text, ok := input["markdown"].(string)
		if !ok || !utf8.ValidString(text) || len(text) > maxInput {
			return nil, errors.New("markdown must be a UTF-8 string of at most 32768 bytes")
		}
		if err := checkNative(path); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, path)
		cmd.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot"), "WINDIR=" + os.Getenv("WINDIR"), "TEMP=" + os.Getenv("TEMP"), "TMP=" + os.Getenv("TMP")}
		cmd.Stdin = strings.NewReader(text)
		stdout := boundedBuffer{limit: 1048576}
		stderr := boundedBuffer{limit: 65536}
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("native render failed: %w; stderr=%q", err, stderr.String())
		}
		if stderr.Len() != 0 {
			return nil, fmt.Errorf("unexpected native stderr: %q", stderr.String())
		}
		if !utf8.Valid(stdout.Bytes()) {
			return nil, errors.New("native HTML is not UTF-8")
		}
		return map[string]any{"html": stdout.String(), "input_bytes": len(text), "native_sha256": nativeSHA}, nil
	}
}

type outcome struct {
	Label  string `json:"label"`
	Route  string `json:"route"`
	Status int    `json:"status"`
	HTML   string `json:"html"`
	Error  string `json:"error,omitempty"`
}
type report struct {
	Passed      bool      `json:"passed"`
	NativeSHA   string    `json:"native_sha256"`
	NativeBytes int       `json:"native_bytes"`
	Outcomes    []outcome `json:"outcomes"`
	Error       string    `json:"error,omitempty"`
}

func replay(path string, r *report) error {
	if err := checkNative(path); err != nil {
		return err
	}
	r.NativeSHA = nativeSHA
	r.NativeBytes = 160256
	a, err := agent.New(agent.Config{NodeID: "h0-markdown-replay", Version: "0.0.1", Logger: log.New(io.Discard, "", 0)})
	if err != nil {
		return err
	}
	if err = a.RegisterSkill("render_markdown", markdownSkill(path), agent.WithDescription("Render bounded Markdown with a pinned native H0 utility; returns unsanitized HTML")); err != nil {
		return err
	}
	fixtures := []struct{ name, input, html string }{
		{"heading", "# Release notes\n", "<h1>Release notes</h1>\n"},
		{"empty", "", ""},
		{"unicode-emphasis", "안녕 **H0**\n", "<p>안녕 <strong>H0</strong></p>\n"},
		{"code-escaping", "```\n<a>&\n```\n", "<pre><code>&lt;a&gt;&amp;\n</code></pre>\n"},
	}
	server := httptest.NewServer(a.Handler())
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second}
	for _, tc := range fixtures {
		value, callErr := a.Execute(context.Background(), "render_markdown", map[string]any{"markdown": tc.input})
		o := outcome{Label: tc.name, Route: "original Agent.Execute"}
		if callErr != nil {
			o.Error = callErr.Error()
			r.Outcomes = append(r.Outcomes, o)
			return callErr
		}
		obj, ok := value.(map[string]any)
		if !ok {
			return errors.New("unexpected SDK result shape")
		}
		var present bool
		o.HTML, present = obj["html"].(string)
		r.Outcomes = append(r.Outcomes, o)
		if !present || o.HTML != tc.html || obj["native_sha256"] != nativeSHA || obj["input_bytes"] != len(tc.input) {
			return fmt.Errorf("direct %s reference mismatch: %q", tc.name, o.HTML)
		}
		data, _ := json.Marshal(map[string]any{"markdown": tc.input})
		response, e := client.Post(server.URL+"/skills/render_markdown", "application/json", bytes.NewReader(data))
		if e != nil {
			return e
		}
		raw, e := io.ReadAll(io.LimitReader(response.Body, 1048577))
		response.Body.Close()
		if e != nil {
			return e
		}
		var result struct {
			HTML       *string `json:"html"`
			NativeSHA  string  `json:"native_sha256"`
			InputBytes int     `json:"input_bytes"`
		}
		e = json.Unmarshal(raw, &result)
		o = outcome{Label: tc.name, Route: "loopback HTTP original Agent.Handler", Status: response.StatusCode}
		if result.HTML != nil {
			o.HTML = *result.HTML
		}
		r.Outcomes = append(r.Outcomes, o)
		if e != nil || response.StatusCode != 200 || result.HTML == nil || *result.HTML != tc.html || result.NativeSHA != nativeSHA || result.InputBytes != len(tc.input) {
			return fmt.Errorf("HTTP %s reference mismatch: %s", tc.name, raw)
		}
	}
	for _, tc := range []struct {
		name  string
		input map[string]any
	}{
		{"missing", map[string]any{}}, {"wrong-type", map[string]any{"markdown": 17}},
		{"oversize", map[string]any{"markdown": strings.Repeat("x", maxInput+1)}},
		{"invalid-utf8", map[string]any{"markdown": string([]byte{0xff})}},
	} {
		_, e := a.Execute(context.Background(), "render_markdown", tc.input)
		if e == nil {
			return fmt.Errorf("%s was not rejected", tc.name)
		}
		r.Outcomes = append(r.Outcomes, outcome{Label: tc.name, Route: "original Agent.Execute validation", Error: e.Error()})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, e := a.Execute(ctx, "render_markdown", map[string]any{"markdown": "# cancelled"})
	if !errors.Is(e, context.Canceled) {
		return fmt.Errorf("pre-cancelled invocation: %v", e)
	}
	r.Outcomes = append(r.Outcomes, outcome{Label: "pre-cancelled", Route: "original Agent.Execute validation", Error: e.Error()})
	return nil
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: replay.exe ABSOLUTE_NATIVE.exe REPORT.json")
		os.Exit(2)
	}
	r := report{}
	err := replay(os.Args[1], &r)
	r.Passed = err == nil
	if err != nil {
		r.Error = err.Error()
	}
	data, e := json.MarshalIndent(r, "", "  ")
	if e == nil {
		e = os.WriteFile(os.Args[2], append(data, '\n'), 0600)
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("passed: %d SDK outcomes\n", len(r.Outcomes))
}
