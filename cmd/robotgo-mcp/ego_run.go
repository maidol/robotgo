// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ego-run is a client: it reads a script from a local file, starts it through
// the script MCP endpoint (ego_script_start), polls ego_script_status until
// the task ends and prints the result, so the source never has to be copied
// into a tool call. The server is unchanged.

// Exit codes: the task succeeded; it failed or never started; nothing was
// sent; its outcome is unknown (do not replay it with a new request_id).
const (
	egoRunSucceeded = 0
	egoRunFailed    = 1
	egoRunNotSent   = 2
	egoRunUnknown   = 3
)

const egoRunMaxSource = 64 << 10

const egoRunUsage = "usage: robotgo-mcp ego-run [--request-id <id>] [--timeout-seconds <1-600>] [--confirmed] [--url <mcp url>] <file|->"

type egoRunEnv struct {
	Getenv   func(string) string
	ReadFile func(string) ([]byte, error)
	HTTP     *http.Client  // nil: a plain client
	Poll     time.Duration // 0: one second
}

type egoRunBearer struct {
	token string
	base  http.RoundTripper
}

func (t egoRunBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(r)
}

var egoRunSendAction = regexp.MustCompile(`["']?\baction["']?\s*:\s*["']send["']`)

// egoRunIsSend reports whether the source is a webmail send: its PARAMS block
// sets action to "send".
func egoRunIsSend(src string) bool {
	const begin, end = "// === M3X8 PARAMS BEGIN ===\n", "// === M3X8 PARAMS END ==="
	i := strings.Index(src, begin)
	if i < 0 {
		return false
	}
	j := strings.Index(src[i:], end)
	if j < 0 {
		return false
	}
	return egoRunSendAction.MatchString(src[i : i+j])
}

func egoRunScrub(err error, token string) string {
	return strings.ReplaceAll(err.Error(), token, "<hidden>")
}

func egoRunTerminal(body map[string]any) bool {
	switch body["state"] {
	case "starting", "running", "stopping":
		return false
	}
	return true
}

func egoRunCall(ctx context.Context, s *mcp.ClientSession, name string, args map[string]any) (map[string]any, error) {
	r, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return nil, err
	}
	var text strings.Builder
	for _, c := range r.Content {
		if t, ok := c.(*mcp.TextContent); ok {
			text.WriteString(t.Text)
		}
	}
	if r.IsError {
		return nil, errors.New(text.String())
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(text.String()), &body); err != nil {
		return nil, fmt.Errorf("%s returned no JSON object", name)
	}
	return body, nil
}

func egoRunPrint(w io.Writer, key string, body map[string]any) {
	state, _ := body["state"].(string)
	job, _ := body["job_id"].(string)
	code := "unknown"
	if v, ok := body["exit_code"].(float64); ok {
		code = strconv.FormatFloat(v, 'f', -1, 64)
	}
	head := fmt.Sprintf("state=%s exit_code=%s request_id=%s job_id=%s", state, code, key, job)
	for _, k := range []string{"stdout_truncated", "stderr_truncated", "artifacts_evicted"} {
		if body[k] == true {
			head += " " + k + "=true"
		}
	}
	if body["result_available"] == false {
		head += " result_available=false"
	}
	fmt.Fprintln(w, head)
	if list, ok := body["artifacts"].([]any); ok {
		for _, a := range list {
			m, _ := a.(map[string]any)
			id, _ := m["artifact_id"].(float64)
			size, _ := m["size"].(float64)
			name, _ := m["name"].(string)
			sum, _ := m["sha256"].(string)
			fmt.Fprintf(w, "artifact %d %s %d bytes sha256=%s\n", int(id), name, int(size), sum)
		}
	}
	out, _ := body["stdout"].(string)
	errText, _ := body["stderr"].(string)
	fmt.Fprintf(w, "--- stdout ---\n%s", out)
	if out != "" && !strings.HasSuffix(out, "\n") {
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "--- stderr ---\n%s", errText)
	if errText != "" && !strings.HasSuffix(errText, "\n") {
		fmt.Fprintln(w)
	}
}

func runEgoRun(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env egoRunEnv) int {
	flags := flag.NewFlagSet("ego-run", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	url := flags.String("url", "http://127.0.0.1:7788/mcp", "script MCP endpoint")
	key := flags.String("request-id", "", "idempotency key; reuse it to read the same task again")
	timeout := flags.Int("timeout-seconds", 0, "task timeout, 1-600 (server default when 0)")
	confirmed := flags.Bool("confirmed", false, "the user confirmed this send")
	if err := flags.Parse(args); err != nil || flags.NArg() != 1 || *timeout < 0 || *timeout > 600 || len(*key) > 128 {
		fmt.Fprintln(stderr, egoRunUsage)
		return egoRunNotSent
	}
	var src []byte
	var err error
	if p := flags.Arg(0); p == "-" {
		src, err = io.ReadAll(io.LimitReader(stdin, egoRunMaxSource+1))
	} else {
		src, err = env.ReadFile(p)
	}
	if err != nil {
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: cannot read %s; nothing was sent\n", flags.Arg(0))
		return egoRunNotSent
	}
	if len(src) > egoRunMaxSource {
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: source is over the %d-byte limit; nothing was sent\n", egoRunMaxSource)
		return egoRunNotSent
	}
	if egoRunIsSend(string(src)) && !*confirmed {
		fmt.Fprintln(stderr, "robotgo-mcp ego-run: this source sends mail; ask the user first, then add --confirmed; nothing was sent")
		return egoRunNotSent
	}
	token := strings.TrimSpace(env.Getenv("ROBOTGO_EGO_SCRIPT_TOKEN"))
	if token == "" {
		fmt.Fprintln(stderr, "robotgo-mcp ego-run: ROBOTGO_EGO_SCRIPT_TOKEN is not set; nothing was sent")
		return egoRunNotSent
	}
	if *key == "" {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			fmt.Fprintln(stderr, "robotgo-mcp ego-run: cannot make a request_id; nothing was sent")
			return egoRunNotSent
		}
		*key = "ego-run-" + hex.EncodeToString(b)
	}
	fmt.Fprintf(stderr, "robotgo-mcp ego-run: request_id=%s\n", *key)

	hc := env.HTTP
	if hc == nil {
		hc = &http.Client{}
	}
	base := hc.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client := &http.Client{Transport: egoRunBearer{token: token, base: base}, Timeout: hc.Timeout}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "robotgo-mcp-ego-run", Version: "1"}, nil).
		Connect(ctx, &mcp.StreamableClientTransport{Endpoint: *url, HTTPClient: client}, nil)
	if err != nil {
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: cannot reach %s: %s; check the tunnel and the script bearer; nothing was sent\n", *url, egoRunScrub(err, token))
		return egoRunNotSent
	}
	defer session.Close()

	startArgs := map[string]any{"request_id": *key, "source": string(src)}
	if *timeout > 0 {
		startArgs["timeout_seconds"] = *timeout
	}
	body, err := egoRunCall(ctx, session, "ego_script_start", startArgs)
	if err != nil {
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: start: %s\n", egoRunScrub(err, token))
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: to read this task, rerun with --request-id %s; do not use a new id\n", *key)
		return egoRunUnknown
	}
	job, _ := body["job_id"].(string)
	poll := env.Poll
	if poll <= 0 {
		poll = time.Second
	}
	stopped := func() int {
		fmt.Fprintf(stderr, "robotgo-mcp ego-run: stopped waiting; the task was not cancelled; rerun with --request-id %s to read it (job_id=%s)\n", *key, job)
		return egoRunUnknown
	}
	for !egoRunTerminal(body) {
		select {
		case <-ctx.Done():
			return stopped()
		case <-time.After(poll):
		}
		if body, err = egoRunCall(ctx, session, "ego_script_status", map[string]any{"job_id": job}); err != nil {
			if ctx.Err() != nil {
				return stopped()
			}
			fmt.Fprintf(stderr, "robotgo-mcp ego-run: status: %s; rerun with --request-id %s to read it (job_id=%s)\n", egoRunScrub(err, token), *key, job)
			return egoRunUnknown
		}
	}
	egoRunPrint(stdout, *key, body)
	switch body["state"] {
	case "succeeded":
		return egoRunSucceeded
	case "failed", "not_started":
		return egoRunFailed
	}
	return egoRunUnknown
}
