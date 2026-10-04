package system

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func jobStatus(s *Store, id string) TrainingJobStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if j, ok := s.trainingJobs[id]; ok {
		return j.Status
	}
	return ""
}

// readyMaterial creates a material that has finished processing.
func readyMaterial(t *testing.T, s *Store) string {
	t.Helper()
	s.SetMaterialProcessor(&fakeProcessor{chunks: []ProcessedChunk{{Text: "x"}}})
	id := NewID("mat")
	s.CreateMaterial(id, "f", "txt", "u", "U", "/rag/", "")
	waitForStatus(t, s, id, MaterialReady)
	return id
}

func approvedCorrection(s *Store, usage CorrectionUsage) string {
	c := s.CreateCorrection("q", "", "a", "", "", usage, "u")
	status := CorrectionApproved
	s.UpdateCorrection(c.ID, CorrectionPatch{Status: &status})
	return c.ID
}

func TestCreateTrainingJobSucceeds(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetTrainingRunner(&fakeRunner{})
	matID := readyMaterial(t, s)
	corID := approvedCorrection(s, CorrectionUsageTraining)
	rec := &logRecorder{}
	s.SetLogHook(rec.hook)

	job, err := s.CreateTrainingJob([]string{matID}, []string{corID}, "usr_admin")
	if err != nil {
		t.Fatalf("CreateTrainingJob: %v", err)
	}
	if !strings.HasPrefix(job.ID, "job_") || job.CreatedByID != "usr_admin" {
		t.Errorf("unexpected job: %+v", job)
	}
	m, _ := s.GetMaterial(matID)
	if !m.TrainingAvailable {
		t.Error("selected material should become training-available")
	}

	waitFor(t, "job success", func() bool { return jobStatus(s, job.ID) == TrainingJobSucceeded })
	got, _ := s.GetTrainingJob(job.ID)
	if got.StartedAt.IsZero() || got.CompletedAt.IsZero() || got.Error != "" {
		t.Errorf("finished job = %+v", got)
	}
	waitFor(t, "start+success logs", func() bool { return rec.count() == 2 })
}

func TestCreateTrainingJobCopiesInputSlices(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetTrainingRunner(&fakeRunner{})
	corID := approvedCorrection(s, CorrectionUsageAll)
	input := []string{corID}
	job, err := s.CreateTrainingJob(nil, input, "u")
	if err != nil {
		t.Fatalf("CreateTrainingJob: %v", err)
	}
	input[0] = "mutated"
	if job.CorrectionIDs[0] != corID {
		t.Error("job must not alias the caller's slice")
	}
}

func TestCreateTrainingJobRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetTrainingRunner(&fakeRunner{})

	s.SetMaterialProcessor(&blockingProcessor{release: make(chan struct{})})
	processingID := NewID("mat")
	s.CreateMaterial(processingID, "f", "txt", "u", "U", "/rag/", "")

	pending := s.CreateCorrection("q", "", "a", "", "", CorrectionUsageTraining, "u").ID
	ragOnly := approvedCorrection(s, CorrectionUsageRAG)

	cases := map[string]struct {
		materials, corrections []string
		notFound               bool
	}{
		"nothing selected":            {nil, nil, false},
		"empty slices":                {[]string{}, []string{}, false},
		"unknown material":            {[]string{"mat_missing"}, nil, true},
		"material not ready":          {[]string{processingID}, nil, false},
		"unknown correction":          {nil, []string{"cor_missing"}, true},
		"correction not approved":     {nil, []string{pending}, false},
		"correction not for training": {nil, []string{ragOnly}, false},
	}
	for name, tc := range cases {
		_, err := s.CreateTrainingJob(tc.materials, tc.corrections, "u")
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if tc.notFound != errors.Is(err, ErrNotFound) {
			t.Errorf("%s: err = %v, notFound want %v", name, err, tc.notFound)
		}
	}
	if len(s.ListTrainingJobs()) != 0 {
		t.Error("rejected requests must not create jobs")
	}
	m, _ := s.GetMaterial(processingID)
	if m.TrainingAvailable {
		t.Error("rejected request must not mark materials training-available")
	}
}

func TestTrainingJobFailures(t *testing.T) {
	t.Parallel()
	cases := map[string]TrainingRunner{
		"runner error":  &fakeRunner{err: errFake},
		"no runner":     nil,
		"runner panics": &fakeRunner{panics: true},
	}
	for name, runner := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newTestStore(t)
			s.SetTrainingRunner(runner)
			job, err := s.CreateTrainingJob(nil, []string{approvedCorrection(s, CorrectionUsageAll)}, "u")
			if err != nil {
				t.Fatalf("CreateTrainingJob: %v", err)
			}
			waitFor(t, "job failure", func() bool { return jobStatus(s, job.ID) == TrainingJobFailed })
			s.mu.RLock()
			msg := s.trainingJobs[job.ID].Error
			s.mu.RUnlock()
			if msg == "" {
				t.Error("failed job should record an error message")
			}
		})
	}
}

func TestListAndGetTrainingJobs(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetTrainingRunner(&fakeRunner{})
	if got := s.ListTrainingJobs(); got == nil || len(got) != 0 {
		t.Errorf("empty list = %v", got)
	}
	corID := approvedCorrection(s, CorrectionUsageAll)
	first, _ := s.CreateTrainingJob(nil, []string{corID}, "u")
	second, _ := s.CreateTrainingJob(nil, []string{corID}, "u")
	waitFor(t, "jobs done", func() bool {
		return jobStatus(s, first.ID) == TrainingJobSucceeded && jobStatus(s, second.ID) == TrainingJobSucceeded
	})

	s.mu.Lock()
	s.trainingJobs[first.ID].CreatedAt = time.Now()
	s.trainingJobs[second.ID].CreatedAt = s.trainingJobs[first.ID].CreatedAt.Add(time.Second)
	s.mu.Unlock()

	got := s.ListTrainingJobs()
	if len(got) != 2 || got[0].ID != second.ID {
		t.Errorf("ListTrainingJobs order wrong")
	}
	if j, err := s.GetTrainingJob(first.ID); err != nil || j.ID != first.ID {
		t.Errorf("GetTrainingJob = %v, %v", j, err)
	}
	if _, err := s.GetTrainingJob("job_missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}

func TestRunTrainingJobUnknownIDIsNoop(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	assertNoPanic(t, "runTrainingJob(missing)", func() { s.runTrainingJob("job_missing") })
}
