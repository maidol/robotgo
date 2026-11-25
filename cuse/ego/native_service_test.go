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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestNativeServiceArtifactChunksAndOwnership(t *testing.T) {
	data := bytes.Repeat([]byte{0, 1, 2, 255}, 100000)
	m, err := openNativeJobs(t.Context(), filepath.Join(t.TempDir(), "jobs.jsonl"), func(context.Context, string, string) nativeExecution {
		return nativeExecution{Status: "succeeded", artifacts: []nativeArtifact{newNativeArtifact("fixture.bin", data)}}
	})
	if err != nil {
		t.Fatal(err)
	}
	s := NativeService{jobs: m}
	start, err := s.Start("operator", "fixture", "export {};", 0)
	if err != nil {
		t.Fatal(err)
	}
	id := start["job_id"].(string)
	job, _ := m.status("operator", id)
	select {
	case <-job.done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not finish")
	}
	status, err := s.Status("operator", id)
	if err != nil {
		t.Fatal(err)
	}
	manifest := status["artifacts"].([]map[string]any)
	if len(manifest) != 1 || manifest[0]["sha256"] != fmt.Sprintf("%x", sha256.Sum256(data)) || manifest[0]["size"] != len(data) {
		t.Fatalf("manifest = %v", manifest)
	}
	if _, err := s.Artifact("other", id, 0, 0); err == nil {
		t.Fatal("artifact disclosed to a different owner")
	}
	if _, err := s.Artifact("operator", id, 0, len(data)+1); err == nil {
		t.Fatal("invalid offset accepted")
	}
	var got []byte
	for offset := 0; ; {
		chunk, err := s.Artifact("operator", id, 0, offset)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := base64.StdEncoding.DecodeString(chunk["data_base64"].(string))
		if err != nil || len(decoded) > 192<<10 {
			t.Fatalf("invalid chunk: %v, bytes=%d", err, len(decoded))
		}
		got = append(got, decoded...)
		next := chunk["next_offset"].(int)
		if next != offset+len(decoded) || next <= offset {
			t.Fatalf("offset advanced from %d to %d with %d bytes", offset, next, len(decoded))
		}
		if chunk["eof"].(bool) {
			break
		}
		offset = next
	}
	if !bytes.Equal(got, data) {
		t.Fatal("assembled data differ from snapshot")
	}
}
