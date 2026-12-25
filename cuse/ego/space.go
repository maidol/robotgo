// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/LICENSE
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

const identityFile = "space.json"
const temporaryIdentityFile = "space-temporary.json"
const temporaryPendingFile = "ego-temporary-write-pending"
const maxSpaceID = 1<<53 - 1

var errSpaceAbsent = errors.New("ego: Space is absent from the Ego registry")

func spaceAbsent(reply SpaceResult) bool {
	return reply.Status == "ok" && len(reply.Values) == 1 && reply.Values["space_absent"] == "true"
}

type spaceLookupFailure string

func (e spaceLookupFailure) Error() string { return string(e) }

// errInvalidSpaceState marks a saved Space identity that exists but cannot be used.
var errInvalidSpaceState = errors.New("ego: invalid dedicated Space state")

// spaceDetail names which internal check refused a call that is reported as
// space_unavailable. The values are a fixed vocabulary: never a path, a nonce,
// a Space ID or an error text.
type spaceDetail string

func (e spaceDetail) Error() string { return string(e) }

// verifyFailure names why verify did not confirm the Space: a launch
// failure's own word, verify_exit when the bridge ran but did not exit
// cleanly or ran out of time, otherwise verify_failed.
func verifyFailure(err error) string {
	var launch launchError
	switch {
	case errors.As(err, &launch):
		return launch.reason
	case errors.Is(err, errBridgeExit), errors.Is(err, context.DeadlineExceeded):
		return "verify_exit"
	}
	return "verify_failed"
}

// detailOf returns the fixed detail carried by err, or "other".
func detailOf(err error) string {
	var d spaceDetail
	if errors.As(err, &d) {
		return string(d)
	}
	return "other"
}

// stateWriteFailed maps a failed identity write to its fixed detail.
func stateWriteFailed(err error) error {
	if err == nil {
		return nil
	}
	return spaceDetail("state_write_failed")
}

// Only fixed Space inspection operations can supply a lookup diagnostic. Never
// forward an arbitrary process or browser error to the MCP client.
func lookupFailure(reply SpaceResult) spaceLookupFailure {
	if _, ok := reply.Values["space_failure"]; !ok {
		return ""
	}
	if reply.Status == "ok" && len(reply.Values) == 1 {
		switch reason := reply.Values["space_failure"]; reason {
		case "guard", "registry_unavailable", "registry_not_array", "registry_id_missing",
			"registry_id_invalid_number", "registry_id_decimal_string", "recovery_unconfirmed",
			"registry_id_other", "identity_mismatch", "space_lookup_failed", "space_lookup_mismatch", "tabs_unavailable":
			return spaceLookupFailure(reason)
		}
	}
	return "bridge_protocol"
}

// denialReason accepts only the fixed codes space.mjs may report.
func denialReason(code string) string {
	switch code {
	case "stopped", "space_absent", "tab_unavailable", "tab_occupied", "tab_not_web", "page_changed",
		"element_unavailable", "identity_mismatch", "registry_unavailable", "registry_not_array",
		"registry_id_missing", "registry_id_invalid_number", "registry_id_decimal_string",
		"registry_id_other", "space_lookup_failed", "space_lookup_mismatch", "page_busy", "page_load_failed":
		return code
	}
	return "browser_or_guard"
}

// Hint tells the caller what to do next. It is fixed text, empty when there is
// nothing more to say than the reason itself.
func Hint(status, reason string) string {
	if status == "outcome_unknown" {
		return "The write may or may not have happened. Do not repeat it. Further writes stay locked; reads still work. To write again, the user can close this Space in Ego, then call ego_tabs for a new temporary Space."
	}
	switch reason {
	case "arguments":
		return "The arguments are invalid. Nothing was sent, and this is not a permission refusal: correct them and call again. ego_batch takes 1 to 12 actions, only these three: fill (element, text), click (element) and read (no other fields). element is a control name copied exactly from the first column of ego_read, never a CSS selector; a button without an ID is named button=<label>."
	case "write_locked":
		return "An earlier write is unconfirmed. Reads still work. Check the page and do not repeat that write. To write again, the user can close this Space in Ego, then call ego_tabs for a new temporary Space."
	case "boot_changed":
		return "Windows restarted since the Space was saved. The user must reset the saved Ego state; see the README."
	case "busy", "busy_or_unavailable":
		return "Another Ego call holds the Space, or its state directory cannot be opened."
	case "stopped":
		return "The STOP file is active."
	case "space_absent", "space_select_required":
		return "Call ego_tabs first."
	case "tab_unavailable":
		return "Call ego_tabs and use a listed managed tab."
	case "tab_occupied":
		return "The tab already holds a page; use ego_navigate."
	case "tab_not_web":
		return "The tab has no web page; use ego_open or ego_navigate first."
	case "page_changed":
		return "The page changed during the call; call ego_read again, except on a signed-in page, where read must not be used."
	case "page_load_failed":
		return "The page did not load: the tab shows the browser's error page, so reading it again will not help. Writes are not locked by this. Use ego_navigate to try another address, or this one again later."
	case "page_busy":
		return "The page is running a script and is not responding. Nothing was sent. Wait a few seconds and call again; ego_tabs still works."
	case "element_unavailable":
		return "Call ego_read for current control IDs, except on a signed-in page, where read must not be used; only visible, enabled controls work: fill needs a textarea or a text/search input (no line breaks in an input), click needs a button of type button, by ID or, if it has no ID, as button=<label> with a label only one button has."
	case "browser_or_guard":
		return "Unclassified browser failure; this does not by itself mean a guard blocked the call."
	case "timeout":
		return "The call ran out of time. You may call it again."
	case "space_replaced_retry":
		return "A replacement temporary Space was created. Call ego_tabs again; if that also fails, stop and check Ego."
	}
	return ""
}

// SpaceRequest contains only parameters for fixed browser operations.
type SpaceRequest struct {
	Op          string `json:"op"`
	Tab         string `json:"tab,omitempty"`
	URL         string `json:"url,omitempty"`
	ID          string `json:"element,omitempty"`
	Text        string `json:"text"`
	Direction   string `json:"direction,omitempty"`
	Find        string `json:"find,omitempty"`
	ActionsJSON string `json:"actions_json,omitempty"`
}

type SpaceResult struct {
	Status, Reason string
	// Detail is set only with reason space_unavailable.
	Detail    string
	SpaceMode string
	Values    map[string]string
	Image     []byte
}

type spaceIdentity struct {
	Boot  string `json:"boot"`
	Nonce string `json:"nonce"`
	ID    uint64 `json:"spaceId"`
}

type spacePacket struct {
	SpaceRequest
	spaceIdentity
	StopPath        string        `json:"stopPath,omitempty"`
	ExcludedSpaceID uint64        `json:"excludedSpaceId,omitempty"`
	RetiredSpaceID  uint64        `json:"retiredSpaceId,omitempty"`
	ExcludedNonce   string        `json:"excludedNonce,omitempty"`
	RetiredNonce    string        `json:"retiredNonce,omitempty"`
	Actions         []spaceAction `json:"actions,omitempty"`
}

type spaceRunner func(context.Context, spacePacket) (SpaceResult, error)

// DedicatedSpace serializes access to one browser-owned Space and the durable
// pending marker shared by instances using the same local state directory.
type DedicatedSpace struct {
	mu             sync.Mutex
	dir            string
	boot           string
	identity       spaceIdentity
	temporary      bool
	temporaryReady bool
	guard          Guard
	run            spaceRunner
	limits         spaceLimits
}

// spaceLimits are the deadlines of one Call: setup covers creating or
// recovering the Space, call and navigation cover the operation itself.
type spaceLimits struct{ call, setup, navigation time.Duration }

// of returns the operation limit; only calls that wait for a page to load get
// the navigation limit.
func (l spaceLimits) of(op string) time.Duration {
	if op == "open" || op == "navigate" {
		return l.navigation
	}
	return l.call
}

func newDedicatedSpace(dir, boot string, guard Guard, run spaceRunner) *DedicatedSpace {
	return &DedicatedSpace{dir: dir, boot: boot, guard: guard, run: run,
		limits: spaceLimits{call: callTimeout, setup: spaceSetupTimeout, navigation: navigationTimeout}}
}

func openDedicatedSpace(ctx context.Context, dir, boot string, guard Guard, run spaceRunner) (*DedicatedSpace, error) {
	s := newDedicatedSpace(dir, boot, guard, run)
	root, done, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, s.limits.setup)
	defer cancel()
	if err := s.initialize(ctx, root, false, true, false); err != nil {
		return nil, err
	}
	return s, nil
}

// runTraced runs the bridge with a stage sink in ctx and returns the sink. It
// writes nothing: the caller audits the sink once its own result is decided.
func (s *DedicatedSpace) runTraced(ctx context.Context, p spacePacket) (SpaceResult, error, *stageSink) {
	sink := &stageSink{}
	out, err := s.run(withStageSink(ctx, sink), p)
	return out, err, sink
}

// initialize creates or verifies the Space while the caller holds the state lease.
func (s *DedicatedSpace) initialize(ctx context.Context, root *os.Root, temporary, create, retire bool) error {
	identity, next, pending, audit := identityFile, "space-next.json", pendingFile, "create_space"
	if temporary {
		identity, next, pending, audit = temporaryIdentityFile, "space-temporary-next.json", temporaryPendingFile, "create_temporary_space"
	}
	existing, err := readSpaceIdentity(root, identity)
	if retire && (!temporary || err != nil || existing.ID == 0 || existing.Boot != s.boot) {
		return spaceDetail("retire_refused")
	}
	switch {
	case retire, errors.Is(err, os.ErrNotExist) && create:
		var excluded uint64
		var excludedNonce string
		if temporary {
			primary, err := readSpaceIdentity(root, identityFile)
			if err != nil || primary.ID == 0 || primary.Boot != s.boot {
				return spaceDetail("primary_unconfirmed")
			}
			excluded, excludedNonce = primary.ID, primary.Nonce
		}
		pendingInfo, pendingErr := root.Lstat(pending)
		hasPending := pendingErr == nil
		if !errors.Is(pendingErr, os.ErrNotExist) && (!retire || !hasPending || !pendingInfo.Mode().IsRegular()) {
			return spaceDetail("unresolved_state")
		}
		if !s.allowed(ctx) || s.guard.Record("before_write", audit, "", 0) != nil || !s.allowed(ctx) {
			return spaceDetail("guard_blocked")
		}
		var nonce [16]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return err
		}
		old := existing
		existing = spaceIdentity{Boot: s.boot, Nonce: hex.EncodeToString(nonce[:])}
		// A crash or timeout leaves an intent, never permission to create again.
		if retire {
			if err := saveSpaceIdentity(root, "space-temporary-retired-"+old.Nonce+".json", "", old); err != nil {
				return stateWriteFailed(err)
			}
			if err := saveSpaceIdentity(root, next, identity, existing); err != nil {
				return stateWriteFailed(err)
			}
			// Leave the old marker active until the new intent blocks all calls.
			if hasPending {
				if err := root.Rename(pending, pending+"-"+old.Nonce); err != nil {
					return stateWriteFailed(err)
				}
			}
		} else if err := saveSpaceIdentity(root, identity, "", existing); err != nil {
			return stateWriteFailed(err)
		}
		if !s.allowed(ctx) {
			return spaceDetail("guard_blocked")
		}
		started := time.Now()
		reply, err, sink := s.runTraced(ctx, spacePacket{SpaceRequest: SpaceRequest{Op: "create"}, spaceIdentity: existing, ExcludedSpaceID: excluded, RetiredSpaceID: old.ID, ExcludedNonce: excludedNonce, RetiredNonce: old.Nonce})
		recordStages(s.guard, "create", 1, sink)
		id, parseErr := strconv.ParseUint(reply.Values["space_id"], 10, 64)
		if err != nil || ctx.Err() != nil || reply.Status != "ok" || parseErr != nil || id == 0 || id > maxSpaceID {
			_ = s.guard.Record("outcome_unknown", audit, "", time.Since(started))
			return spaceDetail("creation_unconfirmed")
		}
		existing.ID = id
		if err := s.guard.Record("after_write", audit, "", time.Since(started)); err != nil {
			return spaceDetail("audit_failed")
		}
		if err := saveSpaceIdentity(root, next, identity, existing); err != nil {
			return stateWriteFailed(err)
		}
	case err != nil:
		if errors.Is(err, errInvalidSpaceState) {
			return spaceDetail("state_invalid")
		}
		return spaceDetail("state_unreadable")
	default:
		if existing.Boot != s.boot {
			return spaceLookupFailure("boot_changed")
		}
		if existing.ID == 0 {
			return spaceDetail("identity_incomplete")
		}
		if !s.allowed(ctx) {
			return spaceDetail("guard_blocked")
		}
		reply, err, sink := s.runTraced(ctx, spacePacket{SpaceRequest: SpaceRequest{Op: "verify"}, spaceIdentity: existing})
		recordStages(s.guard, "verify", 1, sink)
		if err != nil || ctx.Err() != nil || reply.Status != "ok" {
			return spaceDetail(verifyFailure(err))
		}
		if spaceAbsent(reply) {
			return errSpaceAbsent
		}
		if why := lookupFailure(reply); why != "" {
			return why
		}
	}
	s.identity, s.temporary = existing, temporary
	return nil
}

// recoverTemporary only reconciles a journaled intent; it never creates a Space.
func (s *DedicatedSpace) recoverTemporary(ctx context.Context, root *os.Root, intent spaceIdentity) error {
	primary, err := readSpaceIdentity(root, identityFile)
	if err != nil || primary.ID == 0 || primary.Boot != s.boot || intent.Boot != s.boot {
		return spaceLookupFailure("recovery_unconfirmed")
	}
	// A crash before archiving the previous pending marker is not recoverable here.
	if _, err := root.Lstat(temporaryPendingFile); !errors.Is(err, os.ErrNotExist) {
		return spaceLookupFailure("recovery_unconfirmed")
	}
	if !s.allowed(ctx) {
		return spaceLookupFailure("guard")
	}
	started := time.Now()
	reply, err, sink := s.runTraced(ctx, spacePacket{SpaceRequest: SpaceRequest{Op: "recover"}, spaceIdentity: intent, ExcludedSpaceID: primary.ID})
	recordStages(s.guard, "recover", 1, sink)
	if err != nil || ctx.Err() != nil || reply.Status != "ok" {
		return spaceLookupFailure("recovery_unconfirmed")
	}
	if why := lookupFailure(reply); why != "" {
		return why
	}
	id, err := strconv.ParseUint(reply.Values["space_id"], 10, 64)
	if len(reply.Values) != 1 || err != nil || id == 0 || id > maxSpaceID {
		return spaceLookupFailure("bridge_protocol")
	}
	if !s.allowed(ctx) || s.guard.Record("after_read", "recover_temporary_space", "", time.Since(started)) != nil || !s.allowed(ctx) {
		return spaceLookupFailure("guard")
	}
	intent.ID = id
	if err := saveSpaceIdentity(root, "space-temporary-next.json", temporaryIdentityFile, intent); err != nil {
		return stateWriteFailed(err)
	}
	s.identity, s.temporary = intent, true
	return nil
}

func readSpaceIdentity(root *os.Root, name string) (spaceIdentity, error) {
	var id spaceIdentity
	f, err := root.Open(name)
	if err != nil {
		return id, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1025))
	if err != nil || len(b) > 1024 || json.Unmarshal(b, &id) != nil || id.Boot == "" || len(id.Nonce) != 32 || id.ID > maxSpaceID {
		return id, errInvalidSpaceState
	}
	if _, err := hex.DecodeString(id.Nonce); err != nil {
		return id, errInvalidSpaceState
	}
	return id, nil
}

func saveSpaceIdentity(root *os.Root, name, replace string, id spaceIdentity) error {
	b, err := json.Marshal(id)
	if err != nil {
		return err
	}
	if err := writeSpaceFile(root, name, b); err != nil {
		return err
	}
	if replace != "" {
		return root.Rename(name, replace)
	}
	return nil
}

func writeSpaceFile(root *os.Root, name string, b []byte) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}

func (s *DedicatedSpace) lock() (*os.Root, func(), error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, nil, err
	}
	f, err := root.OpenFile(leaseFile, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	done, err := tryLease(f)
	if err != nil || done == nil {
		f.Close()
		root.Close()
		return nil, nil, errors.New("ego: dedicated Space is busy or unavailable")
	}
	return root, func() { done(); f.Close(); root.Close() }, nil
}

func (s *DedicatedSpace) allowed(ctx context.Context) bool {
	stopped, err := s.guard.Stopped()
	return err == nil && !stopped && ctx.Err() == nil
}

// Call runs one request. Its time is split into segments, each with its own
// deadline derived from the caller's parent context:
//   - sctx (setup limit): everything up to and including the Space
//     creation/recovery/verification and the guard check after it;
//   - octx (operation limit): the bridge run and every judgment after it.
//
// Judgments after the run must use octx: a navigation that finishes after the
// setup limit is still on time. A tabs call that finds its Space gone after the
// run gets a fresh setup segment and a fresh operation segment.
func (s *DedicatedSpace) Call(parent context.Context, r SpaceRequest) SpaceResult {
	deny := func(reason string) SpaceResult { return SpaceResult{Status: "denied", Reason: reason} }
	var actions []spaceAction
	var write bool
	if r.Op == "batch" {
		if !spaceTabLabel.MatchString(r.Tab) || r.URL != "" || r.ID != "" || r.Text != "" || r.Direction != "" {
			return deny("arguments")
		}
		actions, write = parseSpaceActions(r.ActionsJSON)
		if len(actions) == 0 {
			return deny("arguments")
		}
		r.ActionsJSON = ""
	} else {
		var valid bool
		write, valid = validSpaceRequest(r)
		if !valid || r.ActionsJSON != "" {
			return deny("arguments")
		}
	}
	if !s.mu.TryLock() {
		return deny("busy")
	}
	defer s.mu.Unlock()
	// The timing rows of this call's bridge runs are written last: after every
	// other row of the call and before the next call can write any.
	var sinks [2]*stageSink
	var stageOp string
	defer func() {
		for i, sink := range sinks {
			recordStages(s.guard, stageOp, i+1, sink)
		}
	}()
	root, done, err := s.lock()
	if err != nil {
		return deny("busy_or_unavailable")
	}
	defer done()
	sctx, scancel := context.WithTimeout(parent, s.limits.setup)
	defer scancel()
	start := time.Now()
	// refuse reports space_unavailable with the fixed detail of the check that
	// refused, and audits it. A failed audit write never changes the result.
	refuse := func(detail, operation string) SpaceResult {
		_ = s.guard.Record("refused", operation, detail, time.Since(start))
		return SpaceResult{Status: "denied", Reason: "space_unavailable", Detail: detail}
	}
	_, tempErr := root.Lstat(temporaryIdentityFile)
	tempExists := tempErr == nil
	if tempErr != nil && !errors.Is(tempErr, os.ErrNotExist) {
		return refuse("state_unreadable", r.Op)
	}
	if s.temporary && !tempExists {
		return refuse("state_missing", r.Op)
	}
	refresh := s.identity.ID == 0 || tempExists != s.temporary
	var saved spaceIdentity
	if tempExists {
		saved, err = readSpaceIdentity(root, temporaryIdentityFile)
		if err != nil {
			if errors.Is(err, errInvalidSpaceState) {
				return refuse("state_invalid", "temporary_"+r.Op)
			}
			return refuse("state_unreadable", "temporary_"+r.Op)
		}
		if saved != s.identity {
			refresh, s.temporaryReady = true, false
		}
	}
	// Each process must observe tabs before using a new fallback identity.
	if tempExists && !s.temporaryReady && r.Op != "tabs" {
		return deny("space_select_required")
	}
	pending, audit := pendingFile, r.Op
	if tempExists {
		pending, audit = temporaryPendingFile, "temporary_"+r.Op
	}
	stageOp = audit
	before, after := "before_read", "after_read"
	if write {
		before, after = "before_write", "after_write"
		if _, err := root.Lstat(pending); !errors.Is(err, os.ErrNotExist) {
			return deny("write_locked")
		}
	}
	if !s.allowed(sctx) || s.guard.Record(before, audit, "", time.Since(start)) != nil || !s.allowed(sctx) {
		return deny("guard")
	}
	// replaced is set only when this call created a replacement Space; a
	// recovered Space was not created here.
	recovered, replaced := false, false
	if refresh {
		var err error
		if tempExists && saved.ID == 0 {
			if r.Op != "tabs" {
				return deny("space_select_required")
			}
			err = s.recoverTemporary(sctx, root, saved)
			recovered = err == nil
		} else {
			err = s.initialize(sctx, root, tempExists, !tempExists, false)
			if errors.Is(err, errSpaceAbsent) && r.Op == "tabs" {
				err = s.initialize(sctx, root, true, !tempExists, tempExists)
				recovered = err == nil
				replaced = recovered
			}
		}
		if err != nil {
			var why spaceLookupFailure
			if errors.As(err, &why) {
				return deny(string(why))
			}
			if tempExists && errors.Is(err, errSpaceAbsent) {
				return deny("temporary_space_absent")
			}
			if errors.Is(err, errSpaceAbsent) {
				return refuse("space_absent", audit)
			}
			return refuse(detailOf(err), audit)
		}
		if !s.allowed(sctx) {
			return deny("guard")
		}
	}
	scancel() // the setup segment is over; nothing below may use sctx
	octx, ocancel := context.WithTimeout(parent, s.limits.of(r.Op))
	defer ocancel()
	marker := "dedicated-space\n"
	if write {
		if r.Op == "batch" {
			marker = rand.Text()
		}
		if err := writeSpaceFile(root, pending, []byte(marker)); err != nil {
			return deny("write_locked")
		}
		// Operation segment: the pending marker is part of the operation.
		if !s.allowed(octx) {
			_ = root.Remove(pending)
			return deny("guard")
		}
	}
	out, err, sink := s.runTraced(octx, spacePacket{SpaceRequest: r, spaceIdentity: s.identity, Actions: actions})
	sinks[0] = sink
	if r.Op == "new_tab" && err == nil && out.Status == "ok" && (len(out.Values) != 1 || !spaceTabLabel.MatchString(out.Values["tab"])) {
		err = errBridgeRecord // Creation may already have happened; keep pending.
	}
	if r.Op == "batch" && err == nil && out.Status == "ok" {
		out.Status, out.Reason, err = spaceBatchStatus(out.Values, actions)
	}
	if r.Op == "tabs" && err == nil && octx.Err() == nil && spaceAbsent(out) {
		s.temporaryReady = false
		if recovered {
			return deny("temporary_space_absent")
		}
		// A fresh setup segment for the rebuild and a fresh operation segment
		// for the second run; every judgment below uses the second one.
		sctx2, scancel2 := context.WithTimeout(parent, s.limits.setup)
		ierr := s.initialize(sctx2, root, true, !s.temporary, s.temporary)
		permitted := ierr == nil && s.allowed(sctx2)
		scancel2()
		if ierr != nil {
			return refuse(detailOf(ierr), audit)
		}
		replaced = true
		if !permitted {
			return deny("guard")
		}
		var ocancel2 context.CancelFunc
		octx, ocancel2 = context.WithTimeout(parent, s.limits.of(r.Op))
		defer ocancel2()
		out, err, sinks[1] = s.runTraced(octx, spacePacket{SpaceRequest: r, spaceIdentity: s.identity})
		if err == nil && spaceAbsent(out) {
			return deny("temporary_space_absent")
		}
	}
	if r.Op == "tabs" && err == nil {
		if why := lookupFailure(out); why != "" {
			out = deny(string(why))
		}
	}
	mode := ""
	if s.temporary {
		mode = "temporary"
	}
	if write && r.Op == "batch" && err == errBatchRevoked && octx.Err() == context.DeadlineExceeded {
		// The state lease still excludes other instances. Only retire our own marker.
		if b, readErr := root.ReadFile(pending); readErr == nil && string(b) == marker &&
			s.guard.Record("timeout_before_write", audit, "", time.Since(start)) == nil && root.Remove(pending) == nil {
			return SpaceResult{Status: "denied", Reason: "timeout_before_write", SpaceMode: mode}
		}
	}
	if err == nil && octx.Err() == nil && (out.Status == "ok" || out.Status == "denied") &&
		s.guard.Record(after, audit, "", time.Since(start)) == nil && octx.Err() == nil {
		if !write || root.Remove(pending) == nil {
			if s.temporary && r.Op == "tabs" {
				s.temporaryReady = out.Status == "ok"
			}
			out.SpaceMode = mode
			return out
		}
	}
	if !write {
		// The deadline is this operation's: its limit or the caller's earlier one.
		if octx.Err() != context.DeadlineExceeded {
			return deny("browser_or_guard")
		}
		reason := "timeout"
		if replaced {
			reason = "space_replaced_retry"
		}
		_ = s.guard.Record("timeout", audit, "", time.Since(start))
		return SpaceResult{Status: "denied", Reason: reason, SpaceMode: mode}
	}
	auditErr := s.guard.Record("outcome_unknown", audit, "", time.Since(start))
	if r.Op == "batch" && err == nil && octx.Err() == nil && auditErr == nil && out.Status == "outcome_unknown" {
		out.SpaceMode = mode
		return out
	}
	return SpaceResult{Status: "outcome_unknown", SpaceMode: mode}
}

var spaceTabLabel = regexp.MustCompile(`^p[1-9][0-9]{0,14}$`)

// validButtonLabel accepts button=<label>, how ego_read names a button that has
// no DOM ID. The page compares the label as text; it never becomes a selector.
func validButtonLabel(id string) bool {
	label, ok := strings.CutPrefix(id, "button=")
	return ok && label != "" && utf8.ValidString(label) && utf8.RuneCountInString(label) <= 72 &&
		strings.TrimSpace(label) == label && !strings.ContainsFunc(label, unicode.IsControl)
}

// validFind reports whether text can be searched for in link texts.
func validFind(text string) bool {
	return utf8.ValidString(text) && utf8.RuneCountInString(text) <= 72 &&
		strings.TrimSpace(text) != "" && !strings.ContainsFunc(text, unicode.IsControl)
}

func validSpaceRequest(r SpaceRequest) (write, ok bool) {
	if r.Find != "" && (r.Op != "read" || !validFind(r.Find)) {
		return false, false
	}
	if r.Op == "tabs" || r.Op == "new_tab" {
		return r.Op == "new_tab", r.Tab == "" && r.URL == "" && r.ID == "" && r.Text == "" && r.Direction == ""
	}
	if !spaceTabLabel.MatchString(r.Tab) || (r.Op == "open" && r.Tab != "p1") {
		return false, false
	}
	switch r.Op {
	case "read", "screenshot":
		return false, r.URL == "" && r.ID == "" && r.Text == "" && r.Direction == ""
	case "open", "navigate":
		u, err := url.Parse(r.URL)
		return true, err == nil && len(r.URL) <= 2048 && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil && r.ID == "" && r.Text == "" && r.Direction == ""
	case "click", "fill":
		return true, (bridgeIdentifier.MatchString(r.ID) || r.Op == "click" && validButtonLabel(r.ID)) && len(r.Text) <= 2048 && utf8.ValidString(r.Text) && (r.Op == "fill" || r.Text == "") && r.URL == "" && r.Direction == ""
	case "scroll":
		return true, (r.Direction == "up" || r.Direction == "down") && r.URL == "" && r.ID == "" && r.Text == ""
	default:
		return false, false
	}
}
