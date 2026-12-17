package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

// ragStore builds a store whose materials are processed by the hash embedder
// and waits until each listed material is ready.
func ragStore(t *testing.T, docs map[string]string) (*system.Store, map[string]string) {
	t.Helper()
	s := system.NewStore("/training/test/")
	s.SetMaterialProcessor(NewMaterialProcessor(NewHashEmbedder()))
	ids := make(map[string]string, len(docs))
	for name, text := range docs {
		id := system.NewID("mat")
		ids[name] = id
		s.CreateMaterial(id, name, "txt", "u", "U", "/rag/", writeFile(t, name, []byte(text)))
	}
	deadline := time.Now().Add(5 * time.Second)
	for _, id := range ids {
		for {
			m, err := s.GetMaterial(id)
			if err == nil && m.Status == system.MaterialReady {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("material %s never became ready", id)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	return s, ids
}

func TestVectorRAGRetrievesRelevantChunks(t *testing.T) {
	t.Parallel()
	s, ids := ragStore(t, map[string]string{
		"refunds.md":  "Refunds are issued within five business days of the return.",
		"vacation.md": "Employees accrue vacation days monthly.",
	})
	rag := NewVectorRAG(s, NewHashEmbedder())
	rag.MinScore = 0.05 // HashEmbedder's word-overlap scores sit on a different scale than real embeddings.

	got, err := rag.Retrieve(context.Background(), "  how long do refunds take  ")
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if len(got) == 0 || got[0].MaterialID != ids["refunds.md"] || got[0].Name != "refunds.md" || got[0].ChunkID == "" || got[0].Score <= 0 {
		t.Fatalf("top result = %+v", got)
	}
	for _, c := range got {
		if c.MaterialID == ids["vacation.md"] {
			t.Error("unrelated material should be filtered by the minimum score")
		}
	}
}

func TestVectorRAGCapsResultsAndOrdersByScore(t *testing.T) {
	t.Parallel()
	docs := map[string]string{}
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		docs[n+".md"] = "refund policy refund"
	}
	s, _ := ragStore(t, docs)
	got, err := NewVectorRAG(s, NewHashEmbedder()).Retrieve(context.Background(), "refund policy")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != ragMaxResults {
		t.Errorf("got %d results, want at most %d", len(got), ragMaxResults)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Score > got[i-1].Score {
			t.Error("results not ordered by score")
		}
	}
}

func TestVectorRAGSkipsUnreadyMaterials(t *testing.T) {
	t.Parallel()
	s := system.NewStore("/t/")
	s.SetMaterialProcessor(&neverFinish{})
	s.CreateMaterial(system.NewID("mat"), "pending.md", "txt", "u", "U", "/rag/", "")
	got, err := NewVectorRAG(s, NewHashEmbedder()).Retrieve(context.Background(), "pending")
	if err != nil || len(got) != 0 {
		t.Errorf("Retrieve = %v, %v; want nothing from an unready material", got, err)
	}
}

type neverFinish struct{}

func (neverFinish) Process(ctx context.Context, m *system.Material) ([]system.ProcessedChunk, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestVectorRAGInvalidInput(t *testing.T) {
	t.Parallel()
	s := system.NewStore("/t/")

	for _, q := range []string{"", "   \n"} {
		got, err := NewVectorRAG(s, &fakeEmbedder{err: errors.New("must not be called")}).Retrieve(context.Background(), q)
		if got != nil || err != nil {
			t.Errorf("blank query %q = %v, %v; want nil, nil", q, got, err)
		}
	}

	if _, err := NewVectorRAG(s, &fakeEmbedder{err: errors.New("down")}).Retrieve(context.Background(), "q"); err == nil {
		t.Error("embedder error should be returned")
	}

	assertNoPanic(t, "embedder returning no vectors", func() {
		if _, err := NewVectorRAG(s, &fakeEmbedder{vectors: [][]float64{}}).Retrieve(context.Background(), "q"); err == nil {
			t.Error("an embedder returning no vectors should be an error")
		}
	})
	assertNoPanic(t, "nil store", func() {
		if _, err := NewVectorRAG(nil, NewHashEmbedder()).Retrieve(context.Background(), "q"); err == nil {
			t.Error("nil store should be an error")
		}
	})
	assertNoPanic(t, "nil embedder", func() {
		if _, err := NewVectorRAG(s, nil).Retrieve(context.Background(), "q"); err == nil {
			t.Error("nil embedder should be an error")
		}
	})
}
