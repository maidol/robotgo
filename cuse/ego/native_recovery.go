// Copyright (c) 2016-2026 AtomAI, All rights reserved.
//
// See the COPYRIGHT file in the top-level directory of this distribution and at
// https://github.com/go-vgo/robotgo/blob/master/COPYRIGHT
//
// Licensed under the Apache License, Version 2.0 <LICENSE-APACHE or
// https://www.apache.org/licenses/LICENSE-2.0>
// This file may not be copied, modified, or distributed
// except according to those terms.

package ego

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"
)

const (
	nativeRecoveryType        = "manual_recovery"
	nativeStartupRecoveryType = "startup_recovery"
	nativeLaunchType          = "launch_intent"
)

var errNativeRecovery = errors.New("native script manual recovery refused")

type nativeRecoveryProof struct {
	Operator, EffectReview, Reason, Verifier, EvidenceSHA256 string
}

type nativeRecoveryRecord struct {
	Type            string
	Version         int
	TargetJobID     string
	AdmissionSHA256 [sha256.Size]byte
	RecoveredAt     time.Time
	Proof           nativeRecoveryProof
}

func (p nativeRecoveryProof) valid() bool {
	if p.EffectReview != "read-only" && p.EffectReview != "verified" {
		return false
	}
	for _, v := range []string{p.Operator, p.Reason, p.Verifier} {
		if len(v) > 256 || strings.TrimSpace(v) == "" {
			return false
		}
	}
	if len(p.EvidenceSHA256) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(p.EvidenceSHA256)
	return err == nil
}

func replayNativeRecovery(jobs map[string]nativeJobRecord, line []byte) bool {
	var r nativeRecoveryRecord
	if json.Unmarshal(line, &r) != nil || r.Version != 1 || r.RecoveredAt.IsZero() {
		return false
	}
	job, ok := jobs[r.TargetJobID]
	if !ok || !job.fencesSlot() || r.AdmissionSHA256 != job.admissionSHA256 {
		return false
	}
	switch r.Type {
	case nativeRecoveryType:
		if !r.Proof.valid() {
			return false
		}
	case nativeStartupRecoveryType:
		if !job.LaunchTracked || job.launchIntent || r.Proof != (nativeRecoveryProof{}) {
			return false
		}
	default:
		return false
	}
	job.fenceReleased = true
	jobs[job.ID] = job
	return true
}

type nativeRecoveryJournal interface {
	io.ReadWriteSeeker
	Sync() error
}

// ApplyAdministratorNativeRecovery records an explicit administrator attestation.
// The caller must verify elevation and hold the journal's exclusive write handle.
// check runs under that lock; its observation supplements, but does not replace,
// the operator's confirmation that Ego has been fully exited.
func ApplyAdministratorNativeRecovery(journal nativeRecoveryJournal, jobID, operator, effect, reason string, check func() (string, error)) error {
	if check == nil {
		return errNativeRecovery
	}
	return applyNativeRecovery(journal, jobID, func() (nativeRecoveryProof, error) {
		observation, err := check()
		if err != nil {
			return nativeRecoveryProof{}, err
		}
		if observation == "" {
			return nativeRecoveryProof{}, errNativeRecovery
		}
		sum := sha256.Sum256([]byte(observation))
		return nativeRecoveryProof{
			Operator: operator, EffectReview: effect, Reason: reason,
			Verifier: "windows-administrator-attestation-v1", EvidenceSHA256: hex.EncodeToString(sum[:]),
		}, nil
	})
}

// restoreNativeJournal runs before admission, under the exclusive journal handle.
func restoreNativeJournal(journal nativeRecoveryJournal, logRecovery func(jobID, decision, reason string)) (map[string]nativeJobRecord, error) {
	jobs, _, err := restoreNativeJournalState(journal, logRecovery)
	return jobs, err
}

// restoreNativeJournalState also returns the keys a rotation retired.
func restoreNativeJournalState(journal nativeRecoveryJournal, logRecovery func(jobID, decision, reason string)) (map[string]nativeJobRecord, map[nativeKey]struct{}, error) {
	if _, err := journal.Seek(0, io.SeekStart); err != nil {
		return nil, nil, errNativeJournal
	}
	jobs, retired, err := readNativeJournal(journal)
	if err != nil {
		return nil, nil, err
	}
	if _, err := journal.Seek(0, io.SeekEnd); err != nil {
		return nil, nil, errNativeJournal
	}
	// Flush any recovery already present before using it to admit new work.
	for _, job := range jobs {
		if job.fenceReleased {
			if journal.Sync() != nil {
				return nil, nil, errNativeJournal
			}
			break
		}
	}
	for id, job := range jobs {
		if !job.fencesSlot() {
			continue
		}
		decision, reason := "kept_fenced", "legacy_admission"
		if job.LaunchTracked && job.launchIntent {
			reason = "dispatch_may_have_started"
		} else if job.LaunchTracked {
			if writeNativeRecovery(journal, nativeStartupRecoveryType, job, nativeRecoveryProof{}) != nil || journal.Sync() != nil {
				return nil, nil, errNativeJournal
			}
			job.fenceReleased = true
			jobs[id] = job
			decision, reason = "released", "not_dispatched"
		}
		if logRecovery != nil {
			logRecovery(id, decision, reason)
		}
	}
	return jobs, retired, nil
}

func writeNativeRecovery(w io.Writer, kind string, job nativeJobRecord, proof nativeRecoveryProof) error {
	record := nativeRecoveryRecord{Type: kind, Version: 1, TargetJobID: job.ID,
		AdmissionSHA256: job.admissionSHA256, RecoveredAt: time.Now().UTC(), Proof: proof}
	line, err := json.Marshal(record)
	if err != nil || len(line) >= 4096 {
		return errNativeRecovery
	}
	if n, err := w.Write(append(line, '\n')); err != nil || n != len(line)+1 {
		return errNativeJournal
	}
	return nil
}

// applyNativeRecovery requires a journal handle excluding all other writers.
func applyNativeRecovery(journal nativeRecoveryJournal, jobID string, verify func() (nativeRecoveryProof, error)) error {
	if _, err := journal.Seek(0, io.SeekStart); err != nil {
		return errNativeJournal
	}
	jobs, err := readNativeJobRecords(journal)
	if err != nil {
		return err
	}
	job, ok := jobs[jobID]
	if !ok {
		return errNativeRecovery
	}
	if !job.fenceReleased {
		if !job.fencesSlot() || verify == nil {
			return errNativeRecovery
		}
		proof, err := verify()
		if err != nil {
			return err
		}
		if !proof.valid() {
			return errNativeRecovery
		}
		if _, err := journal.Seek(0, io.SeekEnd); err != nil {
			return errNativeJournal
		}
		if err := writeNativeRecovery(journal, nativeRecoveryType, job, proof); err != nil {
			return err
		}
	}
	if err := journal.Sync(); err != nil {
		return errNativeJournal
	}
	return nil
}
