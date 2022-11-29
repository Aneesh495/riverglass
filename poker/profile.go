package poker

import "fmt"

type Family string
type Limit string
type Forced string
type DiscardWindow string

const (
	Community Family = "community"
	Stud      Family = "stud"
	Draw      Family = "draw"

	NoLimit    Limit = "no-limit"
	PotLimit   Limit = "pot-limit"
	FixedLimit Limit = "fixed-limit"

	Blinds      Forced = "blinds"
	ButtonBlind Forced = "button-blind"
	BringIn     Forced = "ante-bring-in"

	BeforePreflop DiscardWindow = "before-preflop"
	AfterFlop     DiscardWindow = "after-flop"
)

const (
	catalog      = "https://www.pokerstars.com/poker/games/"
	pagat        = "https://www.pagat.com/poker/variants/"
	barge        = "https://www.barge.org/rulebook/"
	shortRule    = catalog + "six-plus/"
	LegacyRules  = "riverglass-house-v1"
	LimitRulesV2 = "riverglass-house-v2"
	CurrentRules = "riverglass-house-v3"
)

type Profile struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	Family        Family        `json:"family"`
	Limit         Limit         `json:"limit"`
	Forced        Forced        `json:"forced"`
	MinRank       int           `json:"minRank"`
	MaxSeats      int           `json:"maxSeats"`
	InitialCards  int           `json:"initialCards"`
	LastStreet    int           `json:"lastStreet"`
	StudUpThrough int           `json:"studUpThrough,omitempty"`
	PreflopBoard  int           `json:"preflopBoard,omitempty"`
	Discard       DiscardWindow `json:"discard,omitempty"`
	MaxDiscard    int           `json:"maxDiscard,omitempty"`
	Construction  Construction  `json:"construction"`
	Primary       Ranker        `json:"primary"`
	Secondary     Ranker        `json:"secondary,omitempty"`
	Source        string        `json:"source"`
	Revision      string        `json:"revision"`
}

func community(id, name string, size, cap int, limit Limit, source string) Profile {
	shape := AnyFive
	if size >= 4 {
		shape = TwoThree
	}
	return Profile{ID: id, Name: name, Family: Community, Limit: limit, Forced: Blinds,
		MinRank: 2, MaxSeats: cap, InitialCards: size, LastStreet: 3,
		Construction: shape, Primary: High, Source: source, Revision: LegacyRules}
}

func stud(id, name string, cards, cap int, main, split Ranker, source string) Profile {
	initial, upThrough := 3, 3
	if cards == 5 {
		initial, upThrough = 2, 3
	}
	return Profile{ID: id, Name: name, Family: Stud, Limit: FixedLimit, Forced: BringIn,
		MinRank: 2, MaxSeats: cap, InitialCards: initial, LastStreet: cards - initial,
		StudUpThrough: upThrough, Construction: AnyFive, Primary: main, Secondary: split,
		Source: source, Revision: LegacyRules}
}

func draw(id, name string, cards, draws, cap, discard int, limit Limit, main, split Ranker, source string) Profile {
	return Profile{ID: id, Name: name, Family: Draw, Limit: limit, Forced: Blinds,
		MinRank: 2, MaxSeats: cap, InitialCards: cards, LastStreet: draws, MaxDiscard: discard,
		Construction: AnyFive, Primary: main, Secondary: split, Source: source, Revision: LegacyRules}
}

var profiles = makeProfiles()

func makeProfiles() []Profile {
	items := []Profile{
		community("holdem-nl", "No-limit Hold’em", 2, 10, NoLimit, catalog+"texas-holdem/"),
		community("holdem-pl", "Pot-limit Hold’em", 2, 10, PotLimit, catalog+"texas-holdem/"),
		community("holdem-fl", "Fixed-limit Hold’em", 2, 10, FixedLimit, catalog+"texas-holdem/"),
	}
	short := community("short-nl", "6+ Hold’em", 2, 10, NoLimit, shortRule)
	short.MinRank, short.Forced, short.Primary = 6, ButtonBlind, ShortHigh
	items = append(items, short)
	for _, size := range []int{4, 5, 6} {
		source := catalog + "omaha/"
		if size > 4 {
			source = fmt.Sprintf("%somaha/%d-card/", catalog, size)
		}
		capacity := min(10, (52-8)/size)
		high := community(fmt.Sprintf("omaha%d-pl", size), fmt.Sprintf("%d-card Omaha", size), size, capacity, PotLimit, source)
		split := community(fmt.Sprintf("omaha%d-hilo-pl", size), fmt.Sprintf("%d-card Omaha Hi/Lo", size), size, capacity, PotLimit, splitSource(size))
		split.Secondary = Low8
		items = append(items, high, split)
		if size == 4 {
			split.ID, split.Name, split.Limit = "omaha4-hilo-fl", "Fixed-limit Omaha Hi/Lo", FixedLimit
			items = append(items, split)
		}
	}
	early := community("courchevel-pl", "Courchevel", 5, 8, PotLimit, catalog+"omaha/courchevel/")
	early.PreflopBoard = 1
	items = append(items, early)
	early.ID, early.Name, early.Secondary = "courchevel-hilo-pl", "Courchevel Hi/Lo", Low8
	early.Source += "high-low/"
	items = append(items, early)
	items = append(items,
		stud("stud7-fl", "Seven-card Stud", 7, 8, High, "", catalog+"stud/"),
		stud("stud7-hilo-fl", "Stud Hi/Lo", 7, 8, High, Low8, catalog+"stud/high-low/"),
		stud("razz-fl", "Razz", 7, 8, LowA5, "", catalog+"razz/"),
		stud("stud5-fl", "Five-card Stud", 5, 9, High, "", pagat+"5stud.html"),
		draw("draw5-fl", "Fixed-limit Five-card Draw", 5, 1, 6, 5, FixedLimit, High, "", catalog+"draw/"),
		draw("draw5-nl", "No-limit Five-card Draw", 5, 1, 6, 5, NoLimit, High, "", catalog+"draw/"),
		draw("27-single-nl", "No-limit 2–7 Single Draw", 5, 1, 6, 5, NoLimit, Low27, "", catalog+"draw/2-7/single/"),
		draw("27-triple-fl", "2–7 Triple Draw", 5, 3, 6, 5, FixedLimit, Low27, "", catalog+"draw/2-7/"),
		draw("a5-triple-fl", "A–5 Triple Draw", 5, 3, 6, 5, FixedLimit, LowA5, "", barge+"ace-to-five-triple-draw.html"),
		draw("badugi-fl", "Badugi", 4, 3, 6, 4, FixedLimit, Badugi, "", barge+"badugi.html"),
		draw("badeucy-fl", "Badeucy", 5, 3, 6, 5, FixedLimit, Low27, Badugi27, barge+"badeucy.html"),
		draw("badacey-fl", "Badacey", 5, 3, 6, 5, FixedLimit, LowA5, Badugi, barge+"badacey.html"),
	)
	for _, window := range []DiscardWindow{BeforePreflop, AfterFlop} {
		p := community("pineapple-nl", "Pineapple", 3, 10, NoLimit, pagat+"texasholdem.html")
		p.Discard, p.MaxDiscard = window, 1
		if window == AfterFlop {
			p.ID, p.Name = "crazy-pineapple-nl", "Crazy Pineapple"
		}
		items = append(items, p)
	}
	for i := range items {
		if items[i].Limit == FixedLimit {
			items[i].Revision = CurrentRules
		}
	}
	return items
}

func splitSource(size int) string {
	switch size {
	case 4:
		return catalog + "omaha/high-low/"
	case 5:
		return catalog + "omaha/5-card-high-low/"
	default:
		return "https://phenompoker.com/blog/omaha-poker-rules/"
	}
}

func Profiles() []Profile { return append([]Profile{}, profiles...) }

func FindProfile(id string) (Profile, error) {
	for _, profile := range profiles {
		if profile.ID == id {
			return profile, nil
		}
	}
	return Profile{}, fmt.Errorf("unknown profile %q", id)
}

type Rotation struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Hands    int      `json:"handsPerLeg"`
	MaxSeats int      `json:"maxSeats"`
	Legs     []string `json:"legs"`
	Source   string   `json:"source"`
}

func Rotations() []Rotation {
	return []Rotation{
		{"horse", "H.O.R.S.E.", 6, 7, []string{"holdem-fl", "omaha4-hilo-fl", "razz-fl", "stud7-fl", "stud7-hilo-fl"}, pagat + "horse.html"},
		{"8-game", "8-Game", 6, 6, []string{"27-triple-fl", "holdem-fl", "omaha4-hilo-fl", "razz-fl", "stud7-fl", "stud7-hilo-fl", "holdem-nl", "omaha4-pl"}, catalog + "8-game/"},
		{"dealers-choice", "Dealer’s Choice preset", 6, 6, []string{"pineapple-nl", "badeucy-fl", "courchevel-hilo-pl", "stud5-fl", "badacey-fl"}, barge},
	}
}

func (r Rotation) Resolve(hand uint64) (Profile, int, int, error) {
	leg := hand / uint64(r.Hands) % uint64(len(r.Legs))
	p, err := FindProfile(r.Legs[leg])
	return p, int(leg), int(hand % uint64(r.Hands)), err
}
