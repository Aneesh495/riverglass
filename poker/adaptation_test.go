package poker

import (
	"context"
	"testing"
)

func TestPublicHistoryExpiresOldHands(t *testing.T) {
	var history PublicHistory
	for i := 1; i <= 80; i++ {
		history.Add(Tendencies{Bets: i, Draws: 2})
	}
	got := history.Tendencies()
	if history.Hands() != 16 || got.Bets != (65+80)*16/2 || got.Draws != 32 {
		t.Fatalf("history does not retain exactly 16 completed hands: %+v", got)
	}
}

func TestArenaOpponentSwitchAndObservableWindows(t *testing.T) {
	m, err := Train(context.Background(), TrainConfig{Seed: 713, Hands: 36, Revision: PolicyV2})
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, adapt := range []bool{false, true} {
		err = Arena(context.Background(), m, ArenaPlan{Pairs: 4, Seed: 499, Opponent: CallHeavy, AfterOpponent: Polarized, SwitchPair: 2}, adapt, func(row ArenaRow) error {
			count++
			want := CallHeavy
			if row.Pair >= 2 {
				want = Polarized
			}
			if row.Opponent != want || row.Adapted != adapt || adapt && row.ObservedHands != row.Pair || !adapt && row.ObservedHands != 0 {
				t.Fatalf("invalid matched history or switch: %+v", row)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if count != 27*4*2*2 {
		t.Fatalf("incomplete arena workload: %d", count)
	}
}
