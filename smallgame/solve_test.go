package smallgame

import (
	"context"
	"math"
	"testing"
)

func TestCFRKuhnAndExactResponses(t *testing.T) {
	result, err := Solve(context.Background(), 10000)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(result[0].AverageValue+1./18) > .003 || result[0].NashConv > .02 {
		t.Fatalf("Kuhn check against -1/18: %+v", result[0])
	}
	for _, r := range result {
		if r.NashConv > .07 {
			t.Errorf("gap too large: %+v", r)
		}
	}
}

func TestKuhnBestResponseAgainstExhaustiveStrategies(t *testing.T) {
	root, _ := build(kuhn)
	sets, _ := inspect(root)
	for _, p := range sets {
		p.strategy[0], p.strategy[1] = .36, .64
	}
	for player := range 2 {
		keys := []string{}
		for key, info := range sets {
			if info.player == player {
				keys = append(keys, key)
			}
		}
		value := math.Inf(-1)
		for mask := 0; mask < 1<<len(keys); mask++ {
			actions := map[string]int{}
			for i, key := range keys {
				actions[key] = (mask >> i) & 1
			}
			value = max(value, float64(1-2*player)*expected(root, sets, player, actions))
		}
		if math.Abs(value-bestRespond(root, sets, player)) > 1e-12 {
			t.Fatal("best response disagrees with exhaustive pure strategies", player, value)
		}
	}
}
