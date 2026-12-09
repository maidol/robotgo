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
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	egowebmail "github.com/go-vgo/robotgo/docs/ego-webmail"
)

// webmailNoise is n incompressible bytes, the same for the same seed.
func webmailNoise(n int, seed byte) []byte {
	var out []byte
	h := sha256.Sum256([]byte{seed})
	for len(out) < n {
		out = append(out, h[:]...)
		h = sha256.Sum256(h[:])
	}
	return out[:n]
}

func webmailExec(t *testing.T, ctx context.Context, url string, files map[string][]byte, args ...string) egoRunResult {
	t.Helper()
	var out, errOut bytes.Buffer
	env := egoRunEnv{
		Getenv: func(name string) string {
			if name == "ROBOTGO_EGO_SCRIPT_TOKEN" {
				return egoRunSentinel
			}
			return ""
		},
		ReadFile: func(name string) ([]byte, error) {
			if b, ok := files[name]; ok {
				return b, nil
			}
			return nil, os.ErrNotExist
		},
		Poll: time.Millisecond,
	}
	code := runWebmail(ctx, append(args[:1:1], append([]string{"--url", url}, args[1:]...)...), &out, &errOut, env)
	r := egoRunResult{code, out.String(), errOut.String()}
	if strings.Contains(r.stdout+r.stderr, egoRunSentinel) {
		t.Fatalf("the bearer reached the output:\n%s\n%s", r.stdout, r.stderr)
	}
	return r
}

func TestWebmailTemplateIsTheFile(t *testing.T) {
	b, err := os.ReadFile("../../docs/ego-webmail/webmail.mjs")
	if err != nil {
		t.Fatal(err)
	}
	if egowebmail.Template != string(b) {
		t.Fatal("the embedded template differs from docs/ego-webmail/webmail.mjs")
	}
}

// webmailSplit cuts a filled template into the text around the PARAMS block
// and the PARAMS object.
func webmailSplit(t *testing.T, text string) (string, map[string]any) {
	t.Helper()
	const begin, end = "// === M3X8 PARAMS BEGIN ===\nconst PARAMS = ", ";\n// === M3X8 PARAMS END ===\n"
	i, j := strings.Index(text, begin), strings.Index(text, end)
	if i < 0 || j < i {
		t.Fatalf("no filled PARAMS block")
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(text[i+len(begin):j]), &p); err != nil {
		t.Fatalf("PARAMS: %v", err)
	}
	return text[:i] + text[j+len(end):], p
}

func webmailGunzip(t *testing.T, s string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	r, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestWebmailPackMatchesPackMjs runs pack.mjs and webmailPack on the same
// inputs. The sources must be equivalent: same names and attachment split,
// the template around PARAMS byte for byte, PARAMS equal field by field
// except gzb64, and every gzb64 must unpack to the file itself. gzip bytes
// differ between Node and Go, so gzb64 is not compared as text.
func TestWebmailPackMatchesPackMjs(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not on PATH; pack.mjs equivalence not checked")
	}
	pack, err := filepath.Abs("../../docs/ego-webmail/pack.mjs")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := map[string][]byte{
		"s.txt":  []byte("Notes <a&b> 主题\r\n"),
		"b.txt":  []byte("Line one\n\nLine two\n"),
		"a.md":   []byte("# a\n"),
		"n1.bin": webmailNoise(3000, 1),
		"n2.bin": webmailNoise(3000, 2),
		"n3.bin": webmailNoise(3000, 3),
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(p string) ([]byte, error) { return os.ReadFile(p) }
	in := func(name string) string { return filepath.Join(dir, name) }
	text := func(name string) *string { s := webmailText(files[name]); return &s }
	empty, err := webmailPack(egowebmail.Template, webmailParams{Action: "compose", SpaceID: 18, Subject: text("s.txt"), Body: text("b.txt")}, nil, read, egoRunMaxSource)
	if err != nil {
		t.Fatal(err)
	}
	split := len(empty[0].Text) + 6000 // room for one noise file, not two
	cases := []struct {
		name   string
		args   []string
		params webmailParams
		paths  []string
		budget int
		count  int
	}{
		{"probe", []string{"--action", "probe", "--space", "18", "--site", "netease", "--tab", "收件箱"},
			webmailParams{Action: "probe", SpaceID: 18, Tab: "收件箱", Site: "netease"}, nil, egoRunMaxSource, 1},
		{"probe-attach", []string{"--action", "probe", "--space", "18", in("a.md"), in("gone.md")},
			webmailParams{Action: "probe", SpaceID: 18}, []string{in("a.md"), in("gone.md")}, egoRunMaxSource, 1},
		{"compose", []string{"--action", "compose", "--space", "18", "--subject-file", in("s.txt"), "--body-file", in("b.txt"), "--site", "auto", in("a.md"), in("n1.bin")},
			webmailParams{Action: "compose", SpaceID: 18, Site: "auto", Subject: text("s.txt"), Body: text("b.txt")}, []string{in("a.md"), in("n1.bin")}, egoRunMaxSource, 1},
		{"compose-no-text", []string{"--action", "compose", "--space", "7"},
			webmailParams{Action: "compose", SpaceID: 7, Subject: new(string), Body: new(string)}, nil, egoRunMaxSource, 1},
		{"compose-split", []string{"--action", "compose", "--space", "18", "--subject-file", in("s.txt"), "--body-file", in("b.txt"), "--budget", strconv.Itoa(split), in("n1.bin"), in("n2.bin"), in("n3.bin")},
			webmailParams{Action: "compose", SpaceID: 18, Subject: text("s.txt"), Body: text("b.txt")}, []string{in("n1.bin"), in("n2.bin"), in("n3.bin")}, split, 3},
		{"send", []string{"--action", "send", "--space", "18", "--subject-file", in("s.txt"), "--body-file", in("b.txt"), in("a.md"), in("n1.bin")},
			webmailParams{Action: "send", SpaceID: 18, Subject: text("s.txt"), Body: text("b.txt")}, []string{in("a.md"), in("n1.bin")}, egoRunMaxSource, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := t.TempDir()
			cmd := exec.Command(node, append([]string{pack}, append(c.args, "--out", out)...)...)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("pack.mjs: %v\n%s", err, b)
			}
			got, err := webmailPack(egowebmail.Template, c.params, c.paths, read, c.budget)
			if err != nil {
				t.Fatal(err)
			}
			entries, _ := os.ReadDir(out)
			var want []string
			for _, e := range entries {
				want = append(want, e.Name())
			}
			sort.Strings(want)
			var names []string
			for _, s := range got {
				names = append(names, s.Name)
			}
			if !reflect.DeepEqual(names, want) || len(names) != c.count {
				t.Fatalf("sources %v, pack.mjs wrote %v, want %d", names, want, c.count)
			}
			for _, s := range got {
				b, err := os.ReadFile(filepath.Join(out, s.Name))
				if err != nil {
					t.Fatal(err)
				}
				goRest, goParams := webmailSplit(t, s.Text)
				jsRest, jsParams := webmailSplit(t, string(b))
				if goRest != jsRest {
					t.Fatalf("%s: the template around PARAMS differs", s.Name)
				}
				for _, p := range []map[string]any{goParams, jsParams} {
					list, _ := p["attachments"].([]any)
					for _, a := range list {
						m := a.(map[string]any)
						if z, ok := m["gzb64"].(string); ok {
							name := m["name"].(string)
							if !bytes.Equal(webmailGunzip(t, z), files[name]) {
								t.Fatalf("%s: gzb64 of %s does not unpack to the file", s.Name, name)
							}
							delete(m, "gzb64")
						}
					}
				}
				if !reflect.DeepEqual(goParams, jsParams) {
					t.Fatalf("%s: PARAMS differ\ngo:   %v\nnode: %v", s.Name, goParams, jsParams)
				}
			}
		})
	}
}

const webmailOK = "M3X8_RESULT {\"ok\":true,\"action\":\"compose\"}"

func TestWebmailSubmitsPackedSource(t *testing.T) {
	f := &egoRunFake{states: []string{"running", "succeeded"}, final: map[string]any{
		"exit_code": 0, "result_available": true, "stdout": "",
		"stderr": "[ego-browser:notice] update available\n" + webmailOK + "\n",
	}}
	url := egoRunServer(t, f)
	files := map[string][]byte{"s.txt": []byte("Weekly notes\n"), "b.txt": []byte("Line one\nLine two\n"), "dir/a.md": []byte("# a\n")}
	r := webmailExec(t, t.Context(), url, files, "compose", "--space", "18", "--site", "generic", "--subject-file", "s.txt", "--body-file", "b.txt", "--attach", "dir/a.md", "--request-id", "m1", "--timeout-seconds", "90")
	if r.code != egoRunSucceeded {
		t.Fatalf("code=%d stderr=%q", r.code, r.stderr)
	}
	if want := "state=succeeded exit_code=0 request_id=m1-1 job_id=job-m1-1\n" + webmailOK + "\n"; r.stdout != want {
		t.Fatalf("stdout:\n%q\nwant:\n%q", r.stdout, want)
	}
	if r.stderr != "robotgo-mcp webmail: request_id=m1 sources=1\n" {
		t.Fatalf("stderr: %q", r.stderr)
	}
	subject, body := "Weekly notes", "Line one\nLine two"
	want, err := webmailPack(egowebmail.Template, webmailParams{Action: "compose", SpaceID: 18, Site: "generic", Subject: &subject, Body: &body}, []string{"dir/a.md"}, func(p string) ([]byte, error) { return files[p], nil }, egoRunMaxSource)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.sources) != 1 || f.sources[0] != want[0].Text || f.keys[0] != "m1-1" || f.timeouts[0] != 90 {
		t.Fatalf("keys=%v timeouts=%v, source equal=%v", f.keys, f.timeouts, len(f.sources) == 1 && f.sources[0] == want[0].Text)
	}
	if _, p := webmailSplit(t, f.sources[0]); p["attachments"].([]any)[0].(map[string]any)["name"] != "a.md" {
		t.Fatalf("attachment name %v, want the base name a.md", p["attachments"])
	}
}

func TestWebmailSendNeedsConfirmed(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true, "stderr": "M3X8_RESULT {\"ok\":true,\"action\":\"send\"}\n"}}
	url := egoRunServer(t, f)
	files := map[string][]byte{"s.txt": []byte("Weekly notes")}
	r := webmailExec(t, t.Context(), url, files, "send", "--space", "18", "--subject-file", "s.txt", "--attach", "a.md")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stdout != "" || r.stderr != "robotgo-mcp webmail: send needs --confirmed; add it only after the user confirmed this send; nothing was sent\n" {
		t.Fatalf("unconfirmed send: code=%d starts=%d stderr=%q", r.code, len(f.keys), r.stderr)
	}
	r = webmailExec(t, t.Context(), url, files, "send", "--confirmed", "--space", "18", "--subject-file", "s.txt", "--attach", "a.md", "--request-id", "s1")
	if r.code != egoRunSucceeded || len(f.keys) != 1 || f.keys[0] != "s1-1" {
		t.Fatalf("confirmed send: code=%d keys=%v stderr=%q", r.code, f.keys, r.stderr)
	}
	if _, p := webmailSplit(t, f.sources[0]); p["action"] != "send" || !reflect.DeepEqual(p["attachments"], []any{map[string]any{"name": "a.md"}}) {
		t.Fatalf("send PARAMS %v", p)
	}
}

// Two 15000-byte noise files fit in one 64 KiB source each, not together.
func webmailTwoSources() map[string][]byte {
	return map[string][]byte{"n1.bin": webmailNoise(15000, 1), "n2.bin": webmailNoise(15000, 2)}
}

func TestWebmailStopsAtFirstFailedSource(t *testing.T) {
	bad := "M3X8_RESULT {\"ok\":false,\"action\":\"compose\",\"error\":\"attachment_failed\"}"
	f := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true, "stderr": bad + "\n"}}
	url := egoRunServer(t, f)
	r := webmailExec(t, t.Context(), url, webmailTwoSources(), "compose", "--space", "18", "--attach", "n1.bin", "--attach", "n2.bin", "--request-id", "c")
	if r.code != egoRunFailed || len(f.keys) != 1 || r.stdout != "state=succeeded exit_code=0 request_id=c-1 job_id=job-c-1\n"+bad+"\n" {
		t.Fatalf("failed first source: code=%d keys=%v stdout=%q", r.code, f.keys, r.stdout)
	}
	g := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true, "stderr": webmailOK + "\n"}}
	url = egoRunServer(t, g)
	r = webmailExec(t, t.Context(), url, webmailTwoSources(), "compose", "--space", "18", "--attach", "n1.bin", "--attach", "n2.bin", "--request-id", "c")
	if r.code != egoRunSucceeded || !reflect.DeepEqual(g.keys, []string{"c-1", "c-2"}) || r.stderr != "robotgo-mcp webmail: request_id=c sources=2\n" {
		t.Fatalf("two good sources: code=%d keys=%v stderr=%q", r.code, g.keys, r.stderr)
	}
}

func TestWebmailFailedTaskPrintsEverything(t *testing.T) {
	f := &egoRunFake{states: []string{"failed"}, final: map[string]any{"exit_code": 1, "result_available": true, "stdout": "", "stderr": "SyntaxError: x\n"}}
	url := egoRunServer(t, f)
	r := webmailExec(t, t.Context(), url, nil, "probe", "--space", "18", "--request-id", "p")
	want := "state=failed exit_code=1 request_id=p-1 job_id=job-p-1\n--- stdout ---\n--- stderr ---\nSyntaxError: x\n"
	if r.code != egoRunFailed || r.stdout != want {
		t.Fatalf("code=%d stdout=%q", r.code, r.stdout)
	}
}

func TestWebmailProbeChecksAttachmentNames(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}, final: map[string]any{"exit_code": 0, "result_available": true, "stderr": webmailOK + "\n"}}
	url := egoRunServer(t, f)
	// The file is never read: probe sends only its name.
	r := webmailExec(t, t.Context(), url, nil, "probe", "--space", "18", "--attach", "docs/guide.md", "--request-id", "pa")
	if r.code != egoRunSucceeded || len(f.sources) != 1 || r.stderr != "robotgo-mcp webmail: request_id=pa sources=1\n" {
		t.Fatalf("code=%d sources=%d stderr=%q", r.code, len(f.sources), r.stderr)
	}
	if !strings.Contains(f.sources[0], `const PARAMS = {"action":"probe","spaceId":18,"attachments":[{"name":"guide.md"}]};`) {
		t.Fatal("probe source does not carry exactly the attachment name")
	}
}

func TestWebmailTooLargeIsNotSent(t *testing.T) {
	f := &egoRunFake{states: []string{"succeeded"}}
	url := egoRunServer(t, f)
	r := webmailExec(t, t.Context(), url, map[string][]byte{"big.bin": webmailNoise(40000, 9)}, "compose", "--space", "18", "--attach", "big.bin")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stderr != "robotgo-mcp webmail: big.bin does not fit in one 65536-byte source even alone; nothing was sent\n" {
		t.Fatalf("code=%d starts=%d stderr=%q", r.code, len(f.keys), r.stderr)
	}
	r = webmailExec(t, t.Context(), url, nil, "compose", "--space", "18", "--attach", "gone.md")
	if r.code != egoRunNotSent || len(f.keys) != 0 || r.stderr != "robotgo-mcp webmail: cannot read gone.md; nothing was sent\n" {
		t.Fatalf("missing file: code=%d stderr=%q", r.code, r.stderr)
	}
}

func TestWebmailUsage(t *testing.T) {
	for _, args := range [][]string{
		{"reply", "--space", "18"},
		{"probe"},
		{"probe", "--space", "18", "--subject-file", "s.txt"},
		{"compose", "--space", "18", "extra"},
	} {
		r := webmailExec(t, t.Context(), "http://127.0.0.1:9/mcp", nil, args...)
		if r.code != egoRunNotSent || r.stderr != webmailUsage+"\n" {
			t.Fatalf("%v: code=%d stderr=%q", args, r.code, r.stderr)
		}
	}
}
