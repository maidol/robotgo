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
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

const nativeArtifactLimit = 32 << 20

type nativeArtifact struct {
	name string
	data []byte
	sum  string
}

func newNativeArtifact(name string, data []byte) nativeArtifact {
	sum := sha256.Sum256(data)
	return nativeArtifact{name, data, hex.EncodeToString(sum[:])}
}

// NativeService is the task API for the separately authenticated script MCP server.
type NativeService struct{ jobs *nativeJobs }

// Start accepts a script or returns the existing task for the same request.
func (s *NativeService) Start(owner, key, source string, seconds int) (map[string]any, error) {
	job, err := s.jobs.start(owner, key, source, seconds)
	if err != nil {
		return nil, err
	}
	return jobView(job), nil
}

// Status returns a task and any still-available results to its owner.
func (s *NativeService) Status(owner, id string) (map[string]any, error) {
	job, ok := s.jobs.status(owner, id)
	if !ok {
		return nil, errors.New("native script task not found")
	}
	return jobView(job), nil
}

// Cancel requests stopping the CLI; it does not attest that the script stopped.
func (s *NativeService) Cancel(owner, id string) (map[string]any, error) {
	job, ok := s.jobs.cancel(owner, id)
	if !ok {
		return nil, errors.New("native script task not found")
	}
	return jobView(job), nil
}

// Artifact returns a chunk of an immutable in-memory snapshot, never a live file.
func (s *NativeService) Artifact(owner, id string, artifact, offset int) (map[string]any, error) {
	job, ok := s.jobs.status(owner, id)
	if !ok || !job.hasResult() || artifact < 0 || artifact >= len(job.result.artifacts) {
		return nil, errors.New("native script artifact not found")
	}
	a := job.result.artifacts[artifact]
	if offset < 0 || offset > len(a.data) {
		return nil, errors.New("native script artifact offset out of range")
	}
	end := min(offset+(192<<10), len(a.data))
	return map[string]any{"data_base64": base64.StdEncoding.EncodeToString(a.data[offset:end]), "next_offset": end, "eof": end == len(a.data)}, nil
}

func (j nativeJob) hasResult() bool {
	return !j.finished.IsZero() && time.Now().Before(j.expires)
}

func (r nativeExecution) artifactBytes() (n int) {
	for _, a := range r.artifacts {
		n += len(a.data)
	}
	return n
}

func jobView(j nativeJob) map[string]any {
	body := map[string]any{"job_id": j.ID, "state": j.Status, "result_available": j.hasResult()}
	body["slot_held"] = j.Status == "starting" || j.Status == "running" || j.Status == "stopping" || j.fencesSlot()
	if j.hasResult() {
		r := j.result
		body["finished_at"], body["exit_code"] = j.finished, r.ExitCode
		body["result_expires_at"] = j.expires
		if j.artifactsEvicted {
			body["artifacts_evicted"] = true
		}
		body["stdout"], body["stderr"] = r.Stdout, r.Stderr
		body["stdout_truncated"], body["stderr_truncated"] = r.StdoutTruncated, r.StderrTruncated
		body["artifacts_incomplete"] = r.artifactsIncomplete
		if j.Status == "not_started" && r.NotStartedReason != "" {
			body["not_started_reason"] = r.NotStartedReason
		}
		artifacts := make([]map[string]any, 0, len(r.artifacts))
		for i, a := range r.artifacts {
			artifacts = append(artifacts, map[string]any{"artifact_id": i, "name": a.name, "size": len(a.data), "sha256": a.sum})
		}
		body["artifacts"] = artifacts
	}
	return body
}
