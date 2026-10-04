package system

import (
	"testing"
	"time"
)

func TestNewStoreIsEmpty(t *testing.T) {
	t.Parallel()
	s := NewStore("/training/x/")
	if len(s.ListUsers()) != 0 || len(s.ListRoles()) != 0 || len(s.ListMaterials()) != 0 ||
		len(s.ListCorrections()) != 0 || len(s.ListTrainingJobs()) != 0 || len(s.ListConversations("u")) != 0 {
		t.Error("NewStore should start with no data")
	}
}

func TestSettersInstallDependencies(t *testing.T) {
	t.Parallel()
	s := newTestStore(t)
	p := &fakeProcessor{}
	r := &fakeRunner{}
	rec := &logRecorder{}

	s.SetMaterialProcessor(p)
	s.SetTrainingRunner(r)
	s.SetLogHook(rec.hook)

	if s.processor != p || s.trainer != r {
		t.Error("setters did not install processor/runner")
	}
	s.log("info", "hello")
	if rec.count() != 1 || rec.lines[0] != "info: hello" {
		t.Errorf("log hook lines = %v", rec.lines)
	}

	// nil dependencies are allowed and must not panic.
	s.SetMaterialProcessor(nil)
	s.SetTrainingRunner(nil)
	s.SetLogHook(nil)
	assertNoPanic(t, "log with nil hook", func() { s.log("info", "dropped") })
}

func TestSortedByField(t *testing.T) {
	t.Parallel()
	got := sortedByField(map[string]int{"a": 3, "b": 1, "c": 2}, func(a, b int) bool { return a < b })
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Errorf("sortedByField = %v, want [1 2 3]", got)
	}
	if got := sortedByField(map[string]int{}, func(a, b int) bool { return a < b }); got == nil || len(got) != 0 {
		t.Errorf("empty map should give empty, non-nil slice, got %v", got)
	}
}

func TestTimeNow(t *testing.T) {
	t.Parallel()
	before := time.Now()
	got := timeNow()
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("timeNow() = %v, outside [%v, now]", got, before)
	}
}
