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
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"
)

const nativeJobLimit = 256

// nativeResultFloor is the default result lifetime. A result younger than this
// is never evicted to make room, whatever lifetime is configured.
const nativeResultFloor = 30 * time.Minute

var (
	errNativeBusy     = errors.New("native script slot unavailable")
	errNativeConflict = errors.New("request ID already used with different parameters")
	errNativeJournal  = errors.New("native script journal unavailable")
)

type nativeJobRecord struct {
	ID, Owner, RequestID, Status string
	Digest                       [sha256.Size]byte
	LaunchTracked                bool `json:",omitempty"`
	admissionSHA256              [sha256.Size]byte
	fenceReleased                bool
	launchIntent                 bool
}

type nativeLaunchRecord struct {
	Type, TargetJobID string
}

func (j nativeJobRecord) fencesSlot() bool {
	return j.Status == "outcome_unknown" && !j.fenceReleased
}

type nativeJob struct {
	nativeJobRecord
	done     <-chan struct{}
	stop     context.CancelFunc
	result   nativeExecution
	finished time.Time
	expires  time.Time

	artifactsEvicted bool
}

// The journal belongs to a single manager in the service state directory,
// outside the task workspace. No source or captured output is written here.
type nativeJobs struct {
	mu      sync.Mutex
	ctx     context.Context
	path    string
	journal *os.File // held exclusively on Windows; tests can use a journal path
	run     func(context.Context, string, string) nativeExecution
	jobs    map[string]nativeJob
	busy    bool
	broken  bool
	ready   func() bool
	check   func() error // why a start is refused; nil admits. Same verdict as ready
	retired map[nativeKey]struct{}

	resultTTL time.Duration
}

func openNativeJobs(ctx context.Context, path string, run func(context.Context, string, string) nativeExecution) (*nativeJobs, error) {
	if !filepath.IsAbs(path) || run == nil {
		return nil, errNativeJournal
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err == nil {
		err = errors.Join(f.Sync(), f.Close())
		// Windows does not support syncing a directory this way. Recovery
		// there covers service restarts, not loss of the volume or power.
		if err == nil && runtime.GOOS != "windows" {
			var dir *os.File
			dir, err = os.Open(filepath.Dir(path))
			if err == nil {
				err = errors.Join(dir.Sync(), dir.Close())
			}
		}
	} else if errors.Is(err, os.ErrExist) {
		err = nil
	}
	if err != nil {
		return nil, errNativeJournal
	}
	return loadNativeJobs(ctx, path, run)
}

func loadNativeJobs(ctx context.Context, path string, run func(context.Context, string, string) nativeExecution) (*nativeJobs, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errNativeJournal
	}
	defer f.Close()
	records, retired, err := readNativeJournal(f)
	if err != nil {
		return nil, err
	}
	m := restoreNativeJobs(ctx, records, run)
	m.path, m.retired = path, retired
	return m, nil
}

func restoreNativeJobs(ctx context.Context, records map[string]nativeJobRecord, run func(context.Context, string, string) nativeExecution) *nativeJobs {
	m := &nativeJobs{ctx: ctx, run: run, jobs: make(map[string]nativeJob, len(records)), resultTTL: nativeResultFloor}
	for id, r := range records {
		m.jobs[id] = nativeJob{nativeJobRecord: r}
		m.busy = m.busy || r.fencesSlot()
	}
	return m
}

func readNativeJobs(path string) (map[string]nativeJobRecord, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errNativeJournal
	}
	defer f.Close()
	return readNativeJobRecords(f)
}

func readNativeJobRecords(r io.Reader) (map[string]nativeJobRecord, error) {
	jobs, _, err := readNativeJournal(r)
	return jobs, err
}

// readNativeJournal also returns the request keys an earlier rotation retired.
func readNativeJournal(r io.Reader) (map[string]nativeJobRecord, map[nativeKey]struct{}, error) {
	jobs := make(map[string]nativeJobRecord)
	retired := make(map[nativeKey]struct{})
	reader := bufio.NewReaderSize(r, 4096)
	for {
		line, err := reader.ReadSlice('\n')
		if err == io.EOF && len(line) == 0 {
			return jobs, retired, nil
		}
		var kind struct{ Type string }
		if err != nil || json.Unmarshal(line, &kind) != nil {
			return nil, nil, errNativeJournal
		}
		if kind.Type == nativeRetiredType {
			key, ok := parseNativeRetired(line)
			if !ok || len(jobs) > 0 {
				return nil, nil, errNativeJournal
			}
			retired[key] = struct{}{}
			continue
		}
		if kind.Type == nativeLaunchType {
			var launch nativeLaunchRecord
			if json.Unmarshal(line, &launch) != nil {
				return nil, nil, errNativeJournal
			}
			job, ok := jobs[launch.TargetJobID]
			if !ok || !job.fencesSlot() || !job.LaunchTracked || job.launchIntent {
				return nil, nil, errNativeJournal
			}
			job.launchIntent = true
			jobs[job.ID] = job
			continue
		}
		if kind.Type != "" {
			if !replayNativeRecovery(jobs, line) {
				return nil, nil, errNativeJournal
			}
			continue
		}
		var r nativeJobRecord
		if json.Unmarshal(line, &r) != nil || r.ID == "" || r.Owner == "" || r.RequestID == "" {
			return nil, nil, errNativeJournal
		}
		if old, exists := jobs[r.ID]; exists {
			if !old.fencesSlot() || !nativeTerminal(r.Status) || old.Owner != r.Owner || old.RequestID != r.RequestID || old.Digest != r.Digest ||
				old.LaunchTracked != r.LaunchTracked || (old.LaunchTracked && !old.launchIntent && r.Status != "not_started") {
				return nil, nil, errNativeJournal
			}
		} else {
			if _, gone := retired[nativeKeyHash(r.Owner, r.RequestID)]; gone || r.Status != "starting" || len(jobs) >= nativeJobLimit {
				return nil, nil, errNativeJournal
			}
			for _, old := range jobs {
				if old.fencesSlot() || (old.Owner == r.Owner && old.RequestID == r.RequestID) {
					return nil, nil, errNativeJournal
				}
			}
			r.Status = "outcome_unknown"
			r.admissionSHA256 = sha256.Sum256(line)
		}
		jobs[r.ID] = r
	}
}

// InspectNativeScriptJournal reports the recorded outcome and whether this job
// fences admission. The caller must exclude journal writers during inspection.
func InspectNativeScriptJournal(r io.Reader, jobID string) (state string, fenced bool, err error) {
	jobs, err := readNativeJobRecords(r)
	if err != nil {
		return "", false, err
	}
	job, ok := jobs[jobID]
	if !ok {
		return "", false, errors.New("native script job not found")
	}
	return job.Status, job.fencesSlot(), nil
}

func nativeTerminal(status string) bool {
	switch status {
	case "not_started", "failed", "succeeded":
		return true
	}
	return false
}

func (m *nativeJobs) append(r any) error {
	if m.journal != nil {
		if err := json.NewEncoder(m.journal).Encode(r); err != nil || m.journal.Sync() != nil {
			return errNativeJournal
		}
		return nil
	}
	f, err := os.OpenFile(m.path, os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return errNativeJournal
	}
	err = json.NewEncoder(f).Encode(r)
	if err == nil {
		err = f.Sync()
	}
	if errors.Join(err, f.Close()) != nil {
		return errNativeJournal
	}
	return nil
}

func (m *nativeJobs) start(owner, requestID, source string, seconds int) (nativeJob, error) {
	if seconds == 0 {
		seconds = 120
	}
	if owner == "" || len(owner) > 128 || !utf8.ValidString(owner) || requestID == "" || len(requestID) > 128 || !utf8.ValidString(requestID) || source == "" || len(source) > 64<<10 || seconds < 1 || seconds > 600 {
		return nativeJob{}, errors.New("invalid native script request")
	}
	digest := sha256.Sum256([]byte(strconv.Itoa(seconds) + "\n" + source))
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, job := range m.jobs {
		if job.Owner == owner && job.RequestID == requestID {
			if job.Digest != digest {
				return nativeJob{}, errNativeConflict
			}
			return job, nil
		}
	}
	if _, gone := m.retired[nativeKeyHash(owner, requestID)]; gone {
		return nativeJob{}, ErrNativeRetired
	}
	if m.broken {
		return nativeJob{}, errNativeJournal
	}
	if m.busy || m.ctx.Err() != nil {
		return nativeJob{}, errNativeBusy
	}
	if len(m.jobs) >= nativeJobLimit {
		return nativeJob{}, errRefuseJobLogFull
	}
	if m.check != nil {
		if err := m.check(); err != nil {
			return nativeJob{}, err
		}
	} else if m.ready != nil && !m.ready() {
		return nativeJob{}, errNativeBusy
	}
	retained, evictable := 0, 0
	var old []string // finished at least nativeResultFloor ago, with artifacts
	for id, job := range m.jobs {
		if !job.hasResult() {
			if !job.finished.IsZero() {
				job.result = nativeExecution{}
				m.jobs[id] = job
			}
			continue
		}
		size := job.result.artifactBytes()
		retained += size
		if size > 0 && time.Since(job.finished) >= nativeResultFloor {
			evictable += size
			old = append(old, id)
		}
	}
	// Refuse before touching anything when eviction could not make room.
	if retained-evictable > 3*nativeArtifactLimit {
		return nativeJob{}, errNativeBusy
	}
	slices.SortFunc(old, func(a, b string) int { return m.jobs[a].finished.Compare(m.jobs[b].finished) })
	evict := 0
	for ; retained > 3*nativeArtifactLimit; evict++ {
		retained -= m.jobs[old[evict]].result.artifactBytes()
	}
	done := make(chan struct{})
	job := nativeJob{nativeJobRecord: nativeJobRecord{
		ID: rand.Text(), Owner: owner, RequestID: requestID, Digest: digest, Status: "starting", LaunchTracked: true,
	}, done: done}
	if err := m.append(job.nativeJobRecord); err != nil {
		m.broken = true
		return nativeJob{}, err
	}
	// Evict only once the new job is admitted.
	for _, id := range old[:evict] {
		evicted := m.jobs[id]
		evicted.result.artifacts, evicted.artifactsEvicted = nil, true
		m.jobs[id] = evicted
	}
	ctx, cancel := context.WithTimeout(m.ctx, time.Duration(seconds)*time.Second)
	job.stop = cancel
	m.jobs[job.ID], m.busy = job, true
	go m.execute(ctx, job, source, done)
	return job, nil
}

func (m *nativeJobs) execute(ctx context.Context, job nativeJob, source string, done chan<- struct{}) {
	defer close(done)
	defer job.stop()
	out := nativeExecution{Status: "not_started", NotStartedReason: "canceled"}
	m.mu.Lock()
	if ctx.Err() == nil {
		// Never call the runner until the launch intent is durable. After a
		// restart the marker means the runner may have been called.
		if err := m.append(nativeLaunchRecord{Type: nativeLaunchType, TargetJobID: job.ID}); err != nil {
			m.broken = true
			out.Status = "outcome_unknown"
		} else {
			job.Status = "running"
			m.jobs[job.ID] = job
			m.mu.Unlock()
			out = m.run(ctx, job.ID, source)
			m.mu.Lock()
		}
	}
	defer m.mu.Unlock()
	status := out.Status
	if !nativeTerminal(status) || (status != "not_started" && ctx.Err() != nil) {
		status = "outcome_unknown"
	}
	job.Status = status
	// The admission record alone recovers as unknown. Only trustworthy
	// terminal evidence can clear the fence, and only after it is synced.
	if status != "outcome_unknown" {
		if err := m.append(job.nativeJobRecord); err != nil {
			job.Status, m.broken = "outcome_unknown", true
		}
	}
	job.stop = nil
	job.result, job.finished = out, time.Now().UTC()
	job.expires = job.finished.Add(m.resultTTL)
	if job.Status != "succeeded" && job.Status != "failed" {
		job.result.artifacts = nil
	}
	m.jobs[job.ID] = job
	m.busy = job.Status == "outcome_unknown"
}

func (m *nativeJobs) cancel(owner, id string) (nativeJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.Owner != owner {
		return nativeJob{}, false
	}
	if job.stop != nil {
		job.stop()
		job.Status = "stopping"
		m.jobs[id] = job
	}
	return job, true
}

func (m *nativeJobs) status(owner, id string) (nativeJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	job, ok := m.jobs[id]
	if !ok || job.Owner != owner {
		return nativeJob{}, false
	}
	return job, true
}
