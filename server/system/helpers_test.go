package system

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// newTestStore returns a fresh Store with the default roles seeded. Every test
// gets its own Store, so no test can see another test's data.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	s := NewStore("/training/test/")
	s.SeedDefaultRoles()
	return s
}

// uniqueEmail returns an email address no other test (or earlier run) uses.
func uniqueEmail(t *testing.T) string {
	t.Helper()
	return NewID("user") + "@unit.test"
}

// mustRole returns a seeded role by name.
func mustRole(t *testing.T, s *Store, name string) *Role {
	t.Helper()
	r, ok := s.RoleByName(name)
	if !ok {
		t.Fatalf("role %q not seeded", name)
	}
	return r
}

// mustCreateUser creates a user with a unique email and the given role.
func mustCreateUser(t *testing.T, s *Store, roleName string) *User {
	t.Helper()
	u, err := s.CreateUser("Unit Test", uniqueEmail(t), "hash", mustRole(t, s, roleName).ID)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	return u
}

// waitFor polls cond until it returns true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// assertNoPanic fails the test if fn panics.
func assertNoPanic(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("%s panicked: %v", name, r)
		}
	}()
	fn()
}

// fakeProcessor is a MaterialProcessor whose result is set per test.
type fakeProcessor struct {
	chunks []ProcessedChunk
	err    error
	panics bool
}

func (p *fakeProcessor) Process(ctx context.Context, m *Material) ([]ProcessedChunk, error) {
	if p.panics {
		panic("processor exploded")
	}
	return p.chunks, p.err
}

// fakeRunner is a TrainingRunner whose result is set per test.
type fakeRunner struct {
	err    error
	panics bool
}

func (r *fakeRunner) Run(ctx context.Context, job TrainingJob, materials []*Material, corrections []*Correction) error {
	if r.panics {
		panic("runner exploded")
	}
	return r.err
}

// logRecorder collects lines written through Store.SetLogHook.
type logRecorder struct {
	mu    sync.Mutex
	lines []string
}

func (l *logRecorder) hook(status, content string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, status+": "+content)
}

func (l *logRecorder) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.lines)
}

var errFake = errors.New("fake failure")
