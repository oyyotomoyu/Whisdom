package ai

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/whisdom/server/system"
)

func TestSimulatedTrainingRunnerCompletes(t *testing.T) {
	t.Parallel()
	start := time.Now()
	if err := NewSimulatedTrainingRunner().Run(context.Background(), system.TrainingJob{}, nil, nil); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if time.Since(start) < simulatedTrainingDuration {
		t.Error("Run returned before the simulated duration")
	}
}

func TestSimulatedTrainingRunnerHonorsCancel(t *testing.T) {
	t.Parallel()
	start := time.Now()
	err := NewSimulatedTrainingRunner().Run(canceledContext(), system.TrainingJob{}, nil, nil)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if time.Since(start) > time.Second {
		t.Error("canceled Run should return immediately")
	}
}
