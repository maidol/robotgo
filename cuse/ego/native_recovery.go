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

const nativeRecoveryType = "manual_recovery"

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
	if json.Unmarshal(line, &r) != nil || r.Type != nativeRecoveryType || r.Version != 1 || r.RecoveredAt.IsZero() || !r.Proof.valid() {
		return false
	}
	job, ok := jobs[r.TargetJobID]
	if !ok || !job.fencesSlot() || r.AdmissionSHA256 != job.admissionSHA256 {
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
		record := nativeRecoveryRecord{Type: nativeRecoveryType, Version: 1, TargetJobID: job.ID,
			AdmissionSHA256: job.admissionSHA256, RecoveredAt: time.Now().UTC(), Proof: proof}
		line, err := json.Marshal(record)
		if err != nil || len(line) >= 4096 {
			return errNativeRecovery
		}
		if n, err := journal.Write(append(line, '\n')); err != nil || n != len(line)+1 {
			return errNativeJournal
		}
	}
	if err := journal.Sync(); err != nil {
		return errNativeJournal
	}
	return nil
}
