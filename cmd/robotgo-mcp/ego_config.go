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
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-vgo/robotgo/cuse/ego"
	"github.com/go-vgo/robotgo/cuse/guard"
)

type egoActionGuard struct {
	guard    *guard.Guard
	stopPath string
}

func (g egoActionGuard) Stopped() (bool, error) {
	for path := g.stopPath; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err == nil {
			if path == g.stopPath {
				return true, nil
			}
			if !info.IsDir() {
				return false, errors.New("ego: STOP parent is not a directory")
			}
			return false, nil
		}
		if !errors.Is(err, os.ErrNotExist) || filepath.Dir(path) == path {
			return false, err
		}
	}
}

func (g egoActionGuard) Record(phase, operation, control string, elapsed time.Duration) error {
	return g.guard.Record("ego_action", map[string]any{
		"phase": phase, "operation": operation, "control": control, "duration_ms": elapsed.Milliseconds(),
	})
}

func (b egoBinding) controllerBinding() ego.Binding {
	controls := make(map[string]ego.Control, len(b.Controls))
	for _, c := range b.Controls {
		controls[c.Name] = ego.Control{ID: c.ID, Operations: c.Operations}
	}
	return ego.Binding{SpaceID: b.SpaceID, Label: b.Label, TargetID: b.TargetID, URL: b.URL, Controls: controls}
}

const maxEgoConfigBytes = 16 << 10

var (
	errEgoBinding = errors.New("robotgo-mcp: Ego configuration is invalid or not private")
	errEgoCLI     = errors.New("robotgo-mcp: Ego CLI must be a local native ego-browser.exe")
	egoIdentifier = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)
	egoAddress    = regexp.MustCompile(`^[a-zA-Z0-9._~:/?&=+\[\]-]+$`)
)

type egoBinding struct {
	SpaceID                   uint64
	Label, TargetID, URL, CLI string
	Controls                  []egoControl
}

type egoControl struct {
	Name, ID   string
	Operations []string
}

func checkEgoTransport(cfg config) error {
	host, port, err := net.SplitHostPort(cfg.addr)
	if runtime.GOOS != "windows" || cfg.transport != "http" || err != nil ||
		(host != "localhost" && !net.ParseIP(host).IsLoopback()) || !egoPort(port, true) {
		return errors.New("robotgo-mcp: Ego requires Windows loopback HTTP")
	}
	if cfg.dryRun {
		return errors.New("robotgo-mcp: Ego cannot be enabled with --dry-run")
	}
	return nil
}

func checkEgoStartup(path string, cfg config) (egoBinding, error) {
	if err := checkEgoTransport(cfg); err != nil {
		return egoBinding{}, err
	}
	binding, err := readEgoBinding(path)
	if err != nil {
		return egoBinding{}, err
	}
	if !isEgoCLI(binding.CLI) {
		return egoBinding{}, errEgoCLI
	}
	return binding, nil
}

func parseEgoBinding(data []byte) (egoBinding, error) {
	var b egoBinding
	var controls []json.RawMessage
	if len(data) > maxEgoConfigBytes || !utf8.Valid(data) || !decodeEgoObject(data, map[string]any{
		"space_id": &b.SpaceID, "label": &b.Label, "target_id": &b.TargetID,
		"url": &b.URL, "cli": &b.CLI, "controls": &controls,
	}) || b.SpaceID == 0 || b.SpaceID >= 1<<53 || !egoIdentifier.MatchString(b.Label) ||
		!egoIdentifier.MatchString(b.TargetID) || !validEgoAddress(b.URL) || strings.TrimSpace(b.CLI) == "" ||
		len(controls) == 0 || len(controls) > 32 {
		return egoBinding{}, errEgoBinding
	}
	names, ids := map[string]bool{}, map[string]bool{}
	for _, raw := range controls {
		var c egoControl
		if !decodeEgoObject(raw, map[string]any{"name": &c.Name, "id": &c.ID, "operations": &c.Operations}) ||
			!egoIdentifier.MatchString(c.Name) || !egoIdentifier.MatchString(c.ID) || names[c.Name] || ids[c.ID] || len(c.Operations) == 0 {
			return egoBinding{}, errEgoBinding
		}
		seen := map[string]bool{}
		for _, op := range c.Operations {
			if seen[op] || (op != "read" && op != "fill" && op != "click") {
				return egoBinding{}, errEgoBinding
			}
			seen[op] = true
		}
		names[c.Name], ids[c.ID] = true, true
		b.Controls = append(b.Controls, c)
	}
	return b, nil
}

// Each key is exact, required, and consumed once; json.Unmarshal alone accepts
// duplicate and case-insensitive keys when decoding structs.
func decodeEgoObject(data []byte, fields map[string]any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || fields[name] == nil || d.Decode(fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	if token, err := d.Token(); err != nil || token != json.Delim('}') || len(fields) != 0 {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}

func egoPort(s string, allowZero bool) bool {
	n, err := strconv.ParseUint(s, 10, 16)
	return err == nil && (n != 0 || allowZero) && strconv.FormatUint(n, 10) == s
}

func validEgoAddress(s string) bool {
	if len(s) > 2048 || !egoAddress.MatchString(s) {
		return false
	}
	u, err := url.Parse(s)
	if err != nil || u.User != nil || u.Path == "" || u.ForceQuery || u.String() != s ||
		(u.Scheme != "http" && u.Scheme != "https") || strings.ToLower(u.Host) != u.Host {
		return false
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if u.Scheme == "http" && host != "localhost" && !ip.IsLoopback() {
		return false
	}
	if ip != nil {
		if ip.String() != host {
			return false
		}
	} else if !egoDNSName(host) {
		return false
	}
	canonicalHost := host
	if strings.Contains(host, ":") {
		canonicalHost = "[" + host + "]"
	}
	if port := u.Port(); port != "" {
		if !egoPort(port, false) || (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
			return false
		}
		canonicalHost = net.JoinHostPort(host, port)
	}
	if u.Host != canonicalHost {
		return false
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

var egoDNSLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func egoDNSName(host string) bool {
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if !egoDNSLabel.MatchString(label) {
			return false
		}
	}
	last := labels[len(labels)-1]
	return strings.ContainsAny(last, "abcdefghijklmnopqrstuvwxyz") && !strings.HasPrefix(last, "0x")
}
