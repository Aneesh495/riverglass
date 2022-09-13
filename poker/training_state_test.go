package poker

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestTrainingCanResumeAtProfileBoundary(t *testing.T) {
	for _, revision := range []string{PolicyV1, PolicyV2} {
		cfg := TrainConfig{Seed: 713, Hands: 36, Revision: revision}
		baseline, err := Train(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		signal := errors.New("interrupted")
		var partial Model
		cfg.Progress = func(model Model) error {
			partial = model
			if len(model.Heads) == 5 {
				return signal
			}
			return nil
		}
		if _, err := Train(context.Background(), cfg); !errors.Is(err, signal) {
			t.Fatalf("%s did not preserve the interruption: %v", revision, err)
		}
		cfg.Resume = &partial
		cfg.Progress = nil
		result, err := Train(context.Background(), cfg)
		if err != nil || !reflect.DeepEqual(result, baseline) {
			t.Fatalf("%s resumed checkpoint differs from a clean run: %v", revision, err)
		}
		delete(partial.Heads, profiles[0].ID)
		if _, err := Train(context.Background(), cfg); err == nil {
			t.Fatalf("%s resumed a noncontiguous checkpoint", revision)
		}
	}
}
