package poker

import (
	"context"
	"math"
	"os"
	"testing"
)

func TestSampledShareCoverageAcrossFamilies(t *testing.T) {
	seat := func(hand string) RangeSeat { return RangeSeat{Range: []WeightedHand{weighted(hand, 1)}} }
	stud := func(closed, exposed string) RangeSeat {
		s := seat(closed)
		s.Exposed = cards(exposed)
		return s
	}
	restricted := func(allowed string) Cards {
		mask, err := maskOf(2, cards(allowed))
		if err != nil {
			t.Fatal(err)
		}
		return unmasked(2, mask)
	}
	holdem := Scenario{Profile: "holdem-nl", Board: cards("2c 4h 6s 8c Td"), Seats: []RangeSeat{
		{Range: []WeightedHand{weighted("As Ah", 3), weighted("Ks Kh", 1)}},
		{Range: []WeightedHand{weighted("As Ac", 2), weighted("Qs Qh", 5)}},
	}}
	short := Scenario{Profile: "short-nl", Board: cards("6c 7d 8s"),
		Seats: []RangeSeat{seat("As Ah"), seat("Js Ts")}}
	omaha := Scenario{Profile: "omaha4-hilo-pl", Board: cards("3s 4d 8h Kd"),
		Seats: []RangeSeat{seat("Ac 2c Js Jd"), seat("Ks Kh 2d 9d")}}
	courchevel := Scenario{Profile: "courchevel-pl", Board: cards("6s"),
		Seats: []RangeSeat{seat("As Ah 9s Qs 2c"), seat("Ks Kh 9c Td 8d")},
		Dead:  restricted("6s As Ah 9s Qs 2c Ks Kh 9c Td 8d Tc Jc 8s 7c Js Kd Ad 3d 4d")}
	razz := Scenario{Profile: "razz-fl", Seats: []RangeSeat{stud("As 2d", "3c"), stud("Ah 2h", "4h")},
		Dead: restricted("As 2d 3c Ah 2h 4h 5s 5h 6s 6h 7s 8s 9s Jd")}
	draw := Scenario{Profile: "27-single-nl", DrawsRemaining: 1,
		Seats: []RangeSeat{{Range: []WeightedHand{weighted("2c 3d 4h 5s Kc", 1), weighted("2c 3d 4h 5s 7h", 1)}},
			seat("2d 3h 4s 6c 8d")},
		Dead: restricted("2c 3d 4h 5s Kc 7h 2d 3h 4s 6c 8d 9s")}
	splitDraw := Scenario{Profile: "badacey-fl", DrawsRemaining: 1,
		Seats: []RangeSeat{seat("As 2d 3h 4c Qc"), seat("Ah 3s 5h 6d 8c")},
		Dead:  restricted("As 2d 3h 4c Qc Ah 3s 5h 6d 8c 3c 5s 6s 9d Js Jh")}
	pineapple := Scenario{Profile: "crazy-pineapple-nl", Board: cards("2d 7h 9c"),
		Seats: []RangeSeat{seat("As Ah 3s"), seat("Ts Js Qs")}}

	const trials = 48
	const samples = 256
	ctx := context.Background()
	for i, scenario := range []Scenario{holdem, short, omaha, courchevel, razz, draw, splitDraw, pineapple} {
		t.Run(scenario.Profile, func(t *testing.T) {
			exact, err := Equity(ctx, scenario, EquityOptions{Budget: 350000})
			if err != nil || !exact.Exact {
				t.Fatalf("exact stage oracle failed: %v", err)
			}
			want := exact.Seats[0].Share.Mean
			if want <= 0 || want >= 1 {
				t.Fatalf("expected a nondegenerate coverage case, got %.6f", want)
			}
			covered := 0
			var mean float64
			for j := range trials {
				seed := uint64(510071 + 97*i + 2029*j)
				result, err := Equity(ctx, scenario, EquityOptions{Samples: samples, Budget: 3000, Seed: seed})
				if err != nil || result.Exact || result.Deals != samples || result.Effective != samples {
					t.Fatalf("sample %d did not complete: %v", seed, err)
				}
				got := result.Seats[0].Share
				if os.Getenv("RIVERGLASS_TRACE_EQUITY") == "1" {
					t.Logf("sampled-equity %s %d %d %d %.17g %.17g %.17g %.17g", scenario.Profile,
						seed, result.Deals, exact.Deals, want, got.Mean, got.Low, got.High)
				}
				if got.Low <= want && want <= got.High {
					covered++
				}
				mean += got.Mean / trials
			}
			pooledRadius := math.Sqrt(math.Log(40) / (2 * trials * samples))
			t.Logf("exact=%.6f exact deals=%d grouped mean=%.6f intervals containing exact=%d/%d", want, exact.Deals, mean, covered, trials)
			if covered < 42 || math.Abs(want-mean) > pooledRadius {
				t.Fatalf("sampled draws disagree with exact enumeration")
			}
		})
	}
}

func TestBlockedHandsDoNotSetRangePrecision(t *testing.T) {
	s := Scenario{
		Profile: "holdem-nl",
		Board:   cards("2c 4h 6s 8c Td"),
		Seats: []RangeSeat{
			{Range: []WeightedHand{
				{Cards: cards("2c Ac"), Weight: 1e200},
				{Cards: cards("As Ah"), Weight: 1},
			}},
			{Range: []WeightedHand{
				{Cards: cards("Ks Kh"), Weight: 1},
			}},
		},
	}
	result, err := Equity(context.Background(), s, EquityOptions{Budget: 100})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Exact || result.Deals != 1 || result.Seats[0].Share.Mean != 1 {
		t.Fatalf("unexpected single legal combination: %+v", result)
	}
}
