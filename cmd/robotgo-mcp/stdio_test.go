// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file at the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// http://www.apache.org/licenses/LICENSE-2.0>
//
// This file may not be copied, modified, or distributed
// except according to those terms.

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-vgo/robotgo/cuse"
)

func TestRunStdioInitializeListAndCall(t *testing.T) {
	oldStdin, oldStdout := os.Stdin, os.Stdout
	serverInput, clientInput, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	clientOutput, serverOutput, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
		_ = serverInput.Close()
		_ = clientInput.Close()
	}
	os.Stdin, os.Stdout = serverInput, serverOutput
	defer func() {
		os.Stdin, os.Stdout = oldStdin, oldStdout
		_ = serverInput.Close()
		_ = clientInput.Close()
		_ = clientOutput.Close()
		_ = serverOutput.Close()
	}()

	temp := t.TempDir()
	deps := startupTestDeps(nil)
	deps.NewDriver = func() (cuse.Driver, error) { return &lifecycleDriver{}, nil }
	var stderr bytes.Buffer
	runDone := make(chan int, 1)
	go func() {
		runDone <- run([]string{"--stop-file", filepath.Join(temp, "STOP"), "--audit-log", filepath.Join(temp, "audit.jsonl")}, bytes.NewReader(nil), io.Discard, &stderr, deps)
	}()

	reader := bufio.NewReader(clientOutput)
	write := func(line string) {
		t.Helper()
		if _, err := io.WriteString(clientInput, line+"\n"); err != nil {
			t.Fatalf("M3-STDIO: write request: %v", err)
		}
	}
	read := func() map[string]any {
		t.Helper()
		_ = clientOutput.SetReadDeadline(time.Now().Add(3 * time.Second))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatalf("M3-STDIO: read response: %v", err)
		}
		var response map[string]any
		if err := json.Unmarshal(line, &response); err != nil {
			t.Fatalf("M3-STDIO: invalid JSON-RPC frame %q: %v", line, err)
		}
		if response["jsonrpc"] != "2.0" {
			t.Fatalf("M3-STDIO: invalid JSON-RPC response: %#v", response)
		}
		return response
	}
	write(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}`)
	if response := read(); response["id"] != float64(1) || response["error"] != nil {
		t.Fatalf("M3-STDIO: initialize response=%#v", response)
	}
	write(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	write(`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`)
	listResponse := read()
	if listResponse["id"] != float64(2) || listResponse["error"] != nil {
		t.Fatalf("M3-STDIO: tools/list response=%#v", listResponse)
	}
	write(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"wait","arguments":{"duration":0}}}`)
	callResponse := read()
	if callResponse["id"] != float64(3) || callResponse["error"] != nil {
		t.Fatalf("M3-STDIO: tools/call response=%#v", callResponse)
	}
	_ = clientInput.Close()
	select {
	case code := <-runDone:
		if code != 0 {
			t.Fatalf("M3-STDIO: run exit=%d stderr=%q", code, stderr.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("M3-STDIO: command did not exit after stdin closed")
	}
	if strings.TrimSpace(stderr.String()) != "" {
		t.Fatalf("M3-STDIO: unexpected stderr output %q", stderr.String())
	}
}
