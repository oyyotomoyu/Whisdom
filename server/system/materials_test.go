package system

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func materialStatus(s *Store, id string) MaterialStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if m, ok := s.materials[id]; ok {
		return m.Status
	}
	return ""
}

func waitForStatus(t *testing.T, s *Store, id string, want MaterialStatus) {
	t.Helper()
	waitFor(t, "material "+id+" to be "+string(want), func() bool { return materialStatus(s, id) == want })
}

func TestCreateMaterialProcessesIntoChunks(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	rec := &logRecorder{}
	s.SetLogHook(rec.hook)
	s.SetMaterialProcessor(&fakeProcessor{chunks: []ProcessedChunk{{Text: "a", Embedding: []float64{1}}, {Text: "b", Embedding: []float64{0}}}})

	id := NewID("mat")
	m := s.CreateMaterial(id, "doc.txt", "txt", "usr_1", "Uploader", "/rag/", "/data/doc.txt")
	if m.ID != id || m.SourceType != MaterialSourceUpload || m.SourceLocation != "doc.txt" || m.UploadedByName != "Uploader" {
		t.Errorf("unexpected material: %+v", m)
	}

	waitForStatus(t, s, id, MaterialReady)
	chunks := s.MaterialChunks(id)
	if len(chunks) != 2 || chunks[0].MaterialID != id || !strings.HasPrefix(chunks[0].ID, "chk_") || chunks[1].Text != "b" {
		t.Errorf("chunks = %+v", chunks)
	}
	got, _ := s.GetMaterial(id)
	if !got.RAGAvailable {
		t.Error("material with chunks should be RAG-available")
	}
	waitFor(t, "success log", func() bool { return rec.count() == 1 })
}

func TestCreateMaterialFromSourceKeepsSourceFields(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetMaterialProcessor(&fakeProcessor{})
	id := NewID("mat")
	m := s.CreateMaterialFromSource(id, "policy", "wiki_url", "usr_1", "U", "/rag/", "wiki_url", "https://wiki.local/policy", "")
	if m.SourceType != MaterialSourceWikiURL || m.SourceLocation != "https://wiki.local/policy" || m.StoragePath != "" {
		t.Errorf("unexpected material: %+v", m)
	}
	waitForStatus(t, s, id, MaterialReady)
	got, _ := s.GetMaterial(id)
	if got.RAGAvailable {
		t.Error("material with zero chunks must not be RAG-available")
	}
}

func TestMaterialProcessingFailures(t *testing.T) {
	t.Parallel()
	cases := map[string]MaterialProcessor{
		"processor error":  &fakeProcessor{err: errFake},
		"no processor":     nil,
		"processor panics": &fakeProcessor{panics: true},
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newTestStore(t)
			rec := &logRecorder{}
			s.SetLogHook(rec.hook)
			s.SetMaterialProcessor(p)

			id := NewID("mat")
			s.CreateMaterial(id, "f.txt", "txt", "u", "U", "/rag/", "")
			waitForStatus(t, s, id, MaterialFailed)
			got, _ := s.GetMaterial(id)
			if got.RAGAvailable || len(s.MaterialChunks(id)) != 0 {
				t.Error("failed material must have no chunks and not be RAG-available")
			}
			waitFor(t, "failure log", func() bool { return rec.count() == 1 })
			if !strings.HasPrefix(rec.lines[0], "error: ") {
				t.Errorf("log line = %q, want an error", rec.lines[0])
			}
		})
	}
}

// blockingProcessor waits until release is closed, so a test can change the
// store while processing is still in flight.
type blockingProcessor struct {
	release chan struct{}
}

func (p *blockingProcessor) Process(ctx context.Context, m *Material) ([]ProcessedChunk, error) {
	<-p.release
	return []ProcessedChunk{{Text: "x"}}, nil
}

func TestDeleteMaterialWhileProcessing(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	p := &blockingProcessor{release: make(chan struct{})}
	s.SetMaterialProcessor(p)

	id := NewID("mat")
	s.CreateMaterial(id, "f.txt", "txt", "u", "U", "/rag/", "")
	if _, err := s.DeleteMaterial(id); err != nil {
		t.Fatalf("DeleteMaterial: %v", err)
	}
	close(p.release)

	// The finished processing must not resurrect the deleted material.
	time.Sleep(50 * time.Millisecond)
	if _, err := s.GetMaterial(id); !errors.Is(err, ErrNotFound) {
		t.Error("deleted material came back after processing finished")
	}
	if len(s.MaterialChunks(id)) != 0 {
		t.Error("chunks stored for a deleted material")
	}
}

func TestListMaterialsNewestFirst(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetMaterialProcessor(&fakeProcessor{})
	if got := s.ListMaterials(); got == nil || len(got) != 0 {
		t.Errorf("empty list = %v", got)
	}
	a, b := NewID("mat"), NewID("mat")
	s.CreateMaterial(a, "a", "txt", "u", "U", "/rag/", "")
	s.CreateMaterial(b, "b", "txt", "u", "U", "/rag/", "")
	waitForStatus(t, s, a, MaterialReady)
	waitForStatus(t, s, b, MaterialReady)

	s.mu.Lock()
	s.materials[a].UploadedAt = time.Now()
	s.materials[b].UploadedAt = s.materials[a].UploadedAt.Add(time.Second)
	s.mu.Unlock()

	got := s.ListMaterials()
	if len(got) != 2 || got[0].ID != b || got[1].ID != a {
		t.Errorf("order = %s, %s; want %s first", got[0].ID, got[1].ID, b)
	}
}

func TestGetMaterialAndChunksMissing(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	for _, id := range []string{"", "mat_missing"} {
		if _, err := s.GetMaterial(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetMaterial(%q): err = %v, want ErrNotFound", id, err)
		}
		if got := s.MaterialChunks(id); len(got) != 0 {
			t.Errorf("MaterialChunks(%q) = %v, want none", id, got)
		}
	}
}

func TestUpdateMaterialDestination(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetMaterialProcessor(&fakeProcessor{})
	id := NewID("mat")
	s.CreateMaterial(id, "f", "txt", "u", "U", "/rag/old/", "")
	waitForStatus(t, s, id, MaterialReady)

	got, err := s.UpdateMaterialDestination(id, "/rag/new/")
	if err != nil || got.DestinationPath != "/rag/new/" {
		t.Errorf("UpdateMaterialDestination = %v, %v", got, err)
	}
	if _, err := s.UpdateMaterialDestination("mat_missing", "/x/"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}

func TestDeleteMaterialRemovesChunks(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetMaterialProcessor(&fakeProcessor{chunks: []ProcessedChunk{{Text: "x"}}})
	id := NewID("mat")
	s.CreateMaterial(id, "f", "txt", "u", "U", "/rag/", "")
	waitForStatus(t, s, id, MaterialReady)

	m, err := s.DeleteMaterial(id)
	if err != nil || m.ID != id {
		t.Fatalf("DeleteMaterial = %v, %v", m, err)
	}
	if len(s.MaterialChunks(id)) != 0 {
		t.Error("chunks remain after delete")
	}
	if _, err := s.DeleteMaterial(id); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}

func TestReprocessMaterial(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	s.SetMaterialProcessor(&fakeProcessor{err: errFake})
	id := NewID("mat")
	s.CreateMaterial(id, "f", "txt", "u", "U", "/rag/", "")
	waitForStatus(t, s, id, MaterialFailed)

	s.SetMaterialProcessor(&fakeProcessor{chunks: []ProcessedChunk{{Text: "x"}}})
	m, err := s.ReprocessMaterial(id)
	if err != nil {
		t.Fatalf("ReprocessMaterial: %v", err)
	}
	if m.ID != id {
		t.Errorf("returned material %s", m.ID)
	}
	waitForStatus(t, s, id, MaterialReady)
	if len(s.MaterialChunks(id)) != 1 {
		t.Error("reprocess did not store new chunks")
	}

	if _, err := s.ReprocessMaterial("mat_missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing: err = %v, want ErrNotFound", err)
	}
}
