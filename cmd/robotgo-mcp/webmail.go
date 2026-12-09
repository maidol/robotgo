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
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	egowebmail "github.com/go-vgo/robotgo/docs/ego-webmail"
)

// webmail is a client: it fills the embedded m3x8 template the way pack.mjs
// does, submits each source through ego-run's start-and-poll path and prints
// only the template's M3X8_RESULT line and the final state.

const webmailUsage = "usage: robotgo-mcp webmail probe|compose|send --space <id> [--subject-file <file>] [--body-file <file>] [--attach <file>]... [--site <id>] [--tab <label>] [--confirmed] [--request-id <id>] [--timeout-seconds <1-600>] [--url <mcp url>]"

// webmailParams is the template's PARAMS object, keys in pack.mjs's order.
type webmailParams struct {
	Action      string              `json:"action"`
	SpaceID     int                 `json:"spaceId"`
	Tab         string              `json:"tab,omitempty"`
	Site        string              `json:"site,omitempty"`
	Subject     *string             `json:"subject,omitempty"`
	Body        *string             `json:"body,omitempty"`
	Attachments []webmailAttachment `json:"attachments"`
}

// webmailAttachment carries gzb64 and sha256 for compose, only the name for
// send.
type webmailAttachment struct {
	Name   string `json:"name"`
	Gzb64  string `json:"gzb64,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
}

// webmailSource is one filled template: pack.mjs would write it to Name.
type webmailSource struct {
	Name  string
	Text  string
	Files []string
}

type webmailList []string

func (l *webmailList) String() string     { return strings.Join(*l, ",") }
func (l *webmailList) Set(v string) error { *l = append(*l, v); return nil }

var webmailBlock = regexp.MustCompile(`// === M3X8 PARAMS BEGIN ===\n[\s\S]*?// === M3X8 PARAMS END ===\n`)

// webmailText reads a subject or body file as pack.mjs does: one trailing
// newline (\n or \r\n) is dropped.
func webmailText(b []byte) string {
	s := string(b)
	if strings.HasSuffix(s, "\n") {
		s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	}
	return s
}

// webmailPack is pack.mjs in Go. Compose attachments are gzipped (level 9),
// base64-encoded and checksummed, then split greedily, in the order given,
// so that no source passes budget bytes; send packs only the names and must
// fit in one source.
func webmailPack(tmpl string, base webmailParams, paths []string, read func(string) ([]byte, error), budget int) ([]webmailSource, error) {
	block := webmailBlock.FindAllStringIndex(tmpl, -1)
	if len(block) != 1 {
		return nil, errors.New("template must have exactly one PARAMS block")
	}
	names := make([]string, len(paths))
	seen := map[string]bool{}
	for i, p := range paths {
		names[i] = filepath.Base(p)
		if seen[names[i]] {
			return nil, errors.New("two files share a name")
		}
		seen[names[i]] = true
	}
	fill := func(list []webmailAttachment) (string, error) {
		p := base
		p.Attachments = append([]webmailAttachment{}, list...)
		var js bytes.Buffer
		enc := json.NewEncoder(&js)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(p); err != nil {
			return "", err
		}
		params := "// === M3X8 PARAMS BEGIN ===\nconst PARAMS = " + strings.TrimSuffix(js.String(), "\n") + ";\n// === M3X8 PARAMS END ===\n"
		return tmpl[:block[0][0]] + params + tmpl[block[0][1]:], nil
	}
	entries := make([]webmailAttachment, len(paths))
	for i, p := range paths {
		entries[i].Name = names[i]
		if base.Action != "compose" { // probe and send check names; only compose uploads
			continue
		}
		data, err := read(p)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s", p)
		}
		var gz bytes.Buffer
		w, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
		w.Write(data)
		w.Close()
		sum := sha256.Sum256(data)
		entries[i].Gzb64 = base64.StdEncoding.EncodeToString(gz.Bytes())
		entries[i].SHA256 = hex.EncodeToString(sum[:])
	}
	size := func(list []webmailAttachment) (int, error) {
		text, err := fill(list)
		return len(text), err
	}
	var batches [][]webmailAttachment
	var cur []webmailAttachment
	for _, e := range entries {
		n, err := size([]webmailAttachment{e})
		if err != nil {
			return nil, err
		}
		if n > budget {
			return nil, fmt.Errorf("%s does not fit in one %d-byte source even alone", e.Name, budget)
		}
		if len(cur) > 0 {
			if n, err = size(append(append([]webmailAttachment{}, cur...), e)); err != nil {
				return nil, err
			}
			if n > budget {
				batches, cur = append(batches, cur), nil
			}
		}
		cur = append(cur, e)
	}
	if len(cur) > 0 || len(batches) == 0 {
		batches = append(batches, cur)
	}
	if base.Action != "compose" && len(batches) > 1 {
		return nil, fmt.Errorf("the send attachment list does not fit in one %d-byte source", budget)
	}
	if n, err := size(batches[0]); err != nil {
		return nil, err
	} else if n > budget {
		return nil, fmt.Errorf("the template does not fit in one %d-byte source", budget)
	}
	out := make([]webmailSource, len(batches))
	for i, b := range batches {
		text, err := fill(b)
		if err != nil {
			return nil, err
		}
		out[i] = webmailSource{Name: fmt.Sprintf("%s-%d.mjs", base.Action, i+1), Text: text}
		for _, e := range b {
			out[i].Files = append(out[i].Files, e.Name)
		}
	}
	return out, nil
}

// webmailResult finds the template's M3X8_RESULT line in the task output.
func webmailResult(body map[string]any) (string, bool) {
	for _, k := range []string{"stdout", "stderr"} {
		text, _ := body[k].(string)
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimSuffix(line, "\r"); strings.HasPrefix(line, "M3X8_RESULT ") {
				var r struct {
					OK bool `json:"ok"`
				}
				ok := json.Unmarshal([]byte(strings.TrimPrefix(line, "M3X8_RESULT ")), &r) == nil && r.OK
				return line, ok
			}
		}
	}
	return "", false
}

func runWebmail(ctx context.Context, args []string, stdout, stderr io.Writer, env egoRunEnv) int {
	const who = "robotgo-mcp webmail"
	if len(args) == 0 || (args[0] != "probe" && args[0] != "compose" && args[0] != "send") {
		fmt.Fprintln(stderr, webmailUsage)
		return egoRunNotSent
	}
	action := args[0]
	flags := flag.NewFlagSet("webmail", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	url := flags.String("url", "http://127.0.0.1:7788/mcp", "script MCP endpoint")
	key := flags.String("request-id", "", "idempotency key; reuse it to read the same tasks again")
	timeout := flags.Int("timeout-seconds", 0, "task timeout, 1-600 (server default when 0)")
	confirmed := flags.Bool("confirmed", false, "the user confirmed this send")
	space := flags.Int("space", 0, "TaskSpace id")
	subjectFile := flags.String("subject-file", "", "subject text file")
	bodyFile := flags.String("body-file", "", "body text file")
	site := flags.String("site", "", "site id, generic or auto")
	tab := flags.String("tab", "", "tab label")
	var attach webmailList
	flags.Var(&attach, "attach", "attachment file; repeat for more")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 || *space <= 0 || *timeout < 0 || *timeout > 600 || len(*key) > 120 ||
		(action == "probe" && (*subjectFile != "" || *bodyFile != "")) {
		fmt.Fprintln(stderr, webmailUsage)
		return egoRunNotSent
	}
	if action == "send" && !*confirmed {
		fmt.Fprintln(stderr, who+": send needs --confirmed; add it only after the user confirmed this send; nothing was sent")
		return egoRunNotSent
	}
	base := webmailParams{Action: action, SpaceID: *space, Tab: *tab, Site: *site}
	if action != "probe" {
		var text [2]string
		for i, p := range []string{*subjectFile, *bodyFile} {
			if p == "" {
				continue
			}
			b, err := env.ReadFile(p)
			if err != nil {
				fmt.Fprintf(stderr, "%s: cannot read %s; nothing was sent\n", who, p)
				return egoRunNotSent
			}
			text[i] = webmailText(b)
		}
		base.Subject, base.Body = &text[0], &text[1]
	}
	sources, err := webmailPack(egowebmail.Template, base, attach, env.ReadFile, egoRunMaxSource)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %s; nothing was sent\n", who, err)
		return egoRunNotSent
	}
	token := egoRunToken(env)
	if token == "" {
		fmt.Fprintln(stderr, who+": ROBOTGO_EGO_SCRIPT_TOKEN is not set; nothing was sent")
		return egoRunNotSent
	}
	if *key == "" {
		if *key, err = egoRunNewKey("webmail-"); err != nil {
			fmt.Fprintln(stderr, who+": cannot make a request_id; nothing was sent")
			return egoRunNotSent
		}
	}
	fmt.Fprintf(stderr, "%s: request_id=%s sources=%d\n", who, *key, len(sources))

	session := egoRunConnect(ctx, env, who, *url, token, stderr)
	if session == nil {
		return egoRunNotSent
	}
	defer session.Close()
	for i, s := range sources {
		k := fmt.Sprintf("%s-%d", *key, i+1)
		body, code := egoRunSubmit(ctx, session, env, who, k, *key, *timeout, []byte(s.Text), token, stderr)
		if body == nil {
			return code
		}
		line, ok := webmailResult(body)
		if code != egoRunSucceeded || line == "" {
			egoRunPrint(stdout, k, body)
			return max(code, egoRunFailed)
		}
		fmt.Fprintf(stdout, "%s\n%s\n", egoRunHead(k, body), line)
		if !ok {
			return egoRunFailed
		}
	}
	return egoRunSucceeded
}
