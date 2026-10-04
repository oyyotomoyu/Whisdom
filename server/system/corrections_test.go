package system

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCreateCorrectionStartsPending(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateCorrection("Q?", "old", "new", "note", "mat_1", CorrectionUsageRAG, "usr_1")
	if !strings.HasPrefix(c.ID, "cor_") || c.Status != CorrectionPending || c.Usage != CorrectionUsageRAG {
		t.Errorf("unexpected correction: %+v", c)
	}
	if c.Question != "Q?" || c.OriginalAnswer != "old" || c.CorrectedAnswer != "new" || c.Note != "note" ||
		c.RelatedMaterialID != "mat_1" || c.CreatedByID != "usr_1" || c.CreatedAt.IsZero() {
		t.Errorf("fields not stored: %+v", c)
	}
}

func TestListCorrectionsNewestFirst(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	if got := s.ListCorrections(); got == nil || len(got) != 0 {
		t.Errorf("empty store should list an empty, non-nil slice, got %v", got)
	}
	older := s.CreateCorrection("q1", "", "a1", "", "", CorrectionUsageAll, "u")
	newer := s.CreateCorrection("q2", "", "a2", "", "", CorrectionUsageAll, "u")
	older.CreatedAt = time.Now()
	newer.CreatedAt = older.CreatedAt.Add(time.Second)

	got := s.ListCorrections()
	if len(got) != 2 || got[0].ID != newer.ID || got[1].ID != older.ID {
		t.Errorf("order = %s, %s; want newer first", got[0].ID, got[1].ID)
	}
}

func TestGetCorrection(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateCorrection("q", "", "a", "", "", CorrectionUsageAll, "u")
	if got, err := s.GetCorrection(c.ID); err != nil || got != c {
		t.Errorf("GetCorrection = %v, %v", got, err)
	}
	for _, id := range []string{"", "cor_missing"} {
		if _, err := s.GetCorrection(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetCorrection(%q): err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestUpdateCorrectionPartial(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateCorrection("q", "old", "a", "n", "", CorrectionUsageRAG, "u")

	// Empty patch changes nothing.
	got, err := s.UpdateCorrection(c.ID, CorrectionPatch{})
	if err != nil || got.CorrectedAnswer != "a" || got.Note != "n" || got.Usage != CorrectionUsageRAG || got.Status != CorrectionPending {
		t.Fatalf("empty patch: %+v, %v", got, err)
	}

	answer, note := "better", ""
	usage, status := CorrectionUsageTraining, CorrectionApproved
	got, err = s.UpdateCorrection(c.ID, CorrectionPatch{CorrectedAnswer: &answer, Note: &note, Usage: &usage, Status: &status})
	if err != nil {
		t.Fatalf("UpdateCorrection: %v", err)
	}
	if got.CorrectedAnswer != "better" || got.Note != "" || got.Usage != CorrectionUsageTraining || got.Status != CorrectionApproved {
		t.Errorf("full patch not applied: %+v", got)
	}
	if got.Question != "q" || got.OriginalAnswer != "old" {
		t.Error("patch must not touch fields it doesn't name")
	}
}

func TestUpdateCorrectionMissing(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	answer := "x"
	if _, err := s.UpdateCorrection("cor_missing", CorrectionPatch{CorrectedAnswer: &answer}); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDeleteCorrection(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	c := s.CreateCorrection("q", "", "a", "", "", CorrectionUsageAll, "u")
	if err := s.DeleteCorrection(c.ID); err != nil {
		t.Fatalf("DeleteCorrection: %v", err)
	}
	if _, err := s.GetCorrection(c.ID); !errors.Is(err, ErrNotFound) {
		t.Error("correction still present after delete")
	}
	if err := s.DeleteCorrection(c.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: err = %v, want ErrNotFound", err)
	}
}
