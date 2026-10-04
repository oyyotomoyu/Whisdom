package system

import "testing"

func TestTrainingMaterialPathDefault(t *testing.T) {
	t.Parallel()
	s := NewStore("/training/initial/")
	if got := s.TrainingMaterialPath(); got != "/training/initial/" {
		t.Errorf("TrainingMaterialPath() = %q, want /training/initial/", got)
	}
}

func TestSetTrainingMaterialPathNormalizes(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	got, err := s.SetTrainingMaterialPath("/training//support/./faq/")
	if err != nil {
		t.Fatalf("SetTrainingMaterialPath: %v", err)
	}
	if got != "/training/support/faq/" {
		t.Errorf("normalized = %q, want /training/support/faq/", got)
	}
	if s.TrainingMaterialPath() != got {
		t.Errorf("stored = %q, want %q", s.TrainingMaterialPath(), got)
	}
}

func TestSetTrainingMaterialPathRejectsInvalidAndKeepsPrevious(t *testing.T) {
	t.Parallel()
	s := NewStore("/training/keep/")
	for _, bad := range []string{"", "   ", "relative/path", "/training/../etc", "/a\x00b"} {
		if _, err := s.SetTrainingMaterialPath(bad); err == nil {
			t.Errorf("SetTrainingMaterialPath(%q) should fail", bad)
		}
	}
	if got := s.TrainingMaterialPath(); got != "/training/keep/" {
		t.Errorf("invalid input changed the path to %q", got)
	}
}
