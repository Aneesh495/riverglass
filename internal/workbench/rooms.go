package workbench

import (
	cryptorand "crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"riverglass/internal/artifact"
	"riverglass/poker"
)

const maxRooms = 64
const maxHistory = 128

type Create struct {
	Game        string          `json:"game"`
	Seats       int             `json:"seats"`
	Humans      int             `json:"humans"`
	Stack       poker.Chips     `json:"stack"`
	Mode        string          `json:"mode"`
	Seed        uint64          `json:"seed,string"`
	TurnSeconds int             `json:"turnSeconds,omitempty"`
	DeckPrefix  poker.Cards     `json:"deckPrefix,omitempty"`
	Position    *EditorPosition `json:"position,omitempty"`
}

type Invite struct {
	Seat  int    `json:"seat"`
	Token string `json:"token"`
}

type RoomState struct {
	ID          string        `json:"id"`
	Version     uint64        `json:"version"`
	Game        string        `json:"game"`
	Mode        string        `json:"mode"`
	HumanSeats  int           `json:"humanSeats"`
	Paused      bool          `json:"paused"`
	Clock       *TurnClock    `json:"clock,omitempty"`
	LastTimeout *TurnTimeout  `json:"lastTimeout,omitempty"`
	View        poker.View    `json:"view"`
	HandNumber  int           `json:"handNumber"`
	Leg         int           `json:"leg"`
	LegOffset   int           `json:"legOffset"`
	Rotation    []string      `json:"rotation"`
	HandsPerLeg int           `json:"handsPerLeg"`
	History     []HandSummary `json:"history"`
	BotPolicy   string        `json:"botPolicy"`
	Invites     []Invite      `json:"invites,omitempty"`
	Editor      *poker.Replay `json:"editorRecord,omitempty"`
}

type HandSummary struct {
	Number    int    `json:"number"`
	Profile   string `json:"profile"`
	Decisions int    `json:"decisions"`
}

type snapshot struct {
	ID             string         `json:"id"`
	Conf           Create         `json:"conf"`
	Tokens         []string       `json:"tokens"`
	Number         int            `json:"number"`
	Replay         poker.Replay   `json:"replay"`
	History        []poker.Replay `json:"history"`
	Version        uint64         `json:"version"`
	Paused         bool           `json:"paused"`
	DeadlineMillis int64          `json:"deadlineMillis,omitempty"`
	PausedMillis   int64          `json:"pausedMillis,omitempty"`
	LastTimeout    *TurnTimeout   `json:"lastTimeout,omitempty"`
	BotSeed        uint64         `json:"botSeed,string"`
}

type room struct {
	snapshot
	hand     *poker.Hand
	rotation *poker.Rotation
}

type TableStore struct {
	mu        sync.Mutex
	rooms     map[string]*room
	model     *poker.Model
	directory string
	now       func() time.Time
}

func NewTableStore(model *poker.Model, directory string) (*TableStore, error) {
	if model != nil {
		if err := model.Validate(); err != nil {
			return nil, err
		}
	}
	s := &TableStore{rooms: make(map[string]*room), model: model, directory: directory, now: time.Now}
	if directory == "" {
		return s, nil
	}
	if err := os.MkdirAll(directory, 0700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		var saved snapshot
		if len(s.rooms) == maxRooms {
			return nil, fmt.Errorf("room store exceeds capacity")
		}
		if err := artifact.ReadJSON(filepath.Join(directory, entry.Name()), &saved); err != nil {
			return nil, fmt.Errorf("restore %s: %w", entry.Name(), err)
		}
		if entry.Name() != saved.ID+".json" || len(saved.ID) != 24 ||
			!validTurnClock(saved.Conf) || len(saved.Tokens) != saved.Conf.Humans || len(saved.History) != saved.Number || saved.Number >= maxHistory {
			return nil, fmt.Errorf("invalid saved room %s", entry.Name())
		}
		p, rotation, err := resolved(saved.Conf, saved.Number)
		if err != nil || p.ID != saved.Replay.Setup.Profile {
			return nil, fmt.Errorf("invalid saved room routing %s", entry.Name())
		}
		h, err := poker.Reconstruct(saved.Replay, len(saved.Replay.Decisions))
		if err != nil {
			return nil, fmt.Errorf("invalid saved room replay: %w", err)
		}
		s.rooms[saved.ID] = &room{saved, h, rotation}
	}
	return s, nil
}

func randomID(n int) string {
	buf := make([]byte, n)
	cryptorand.Read(buf)
	return hex.EncodeToString(buf)
}

func randomSeed() uint64 {
	var seed [8]byte
	cryptorand.Read(seed[:])
	return poker.SeedFromBytes(seed)
}

func resolved(c Create, number int) (poker.Profile, *poker.Rotation, error) {
	for _, r := range poker.Rotations() {
		if c.Game == r.ID {
			if c.Seats > r.MaxSeats {
				return poker.Profile{}, nil, fmt.Errorf("%s allows at most %d seats", r.Name, r.MaxSeats)
			}
			p, _, _, err := r.Resolve(uint64(number))
			return p, &r, err
		}
	}
	p, err := poker.FindProfile(c.Game)
	return p, nil, err
}

func (s *TableStore) create(c Create) (RoomState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.rooms) >= maxRooms {
		return RoomState{}, fmt.Errorf("room capacity reached")
	}
	if c.Seats < 2 || c.Seats > 10 || c.Humans < 1 || c.Humans > c.Seats ||
		c.Stack < 2 || c.Stack > 100000 || !validTurnClock(c) || c.Mode != "play" && c.Mode != "editor" {
		return RoomState{}, fmt.Errorf("invalid room configuration")
	}
	if c.Mode == "editor" && c.Humans != 1 || c.Mode == "play" && (c.Seed != 0 || len(c.DeckPrefix) > 0 || c.Position != nil) {
		return RoomState{}, fmt.Errorf("only the editor supports a supplied deal seed, deck prefix or position")
	}
	p, r, err := resolved(c, 0)
	if err != nil {
		return RoomState{}, err
	}
	var seed = c.Seed
	if c.Mode == "play" {
		seed = randomSeed()
	}
	c.Seed = 0
	stack := make([]poker.Chips, c.Seats)
	for i := range stack {
		stack[i] = c.Stack
	}
	setup := poker.MatchSetup(p, stack, 0)
	setup.DeckPrefix = c.DeckPrefix
	h, err := openPosition(setup, seed, c.Position)
	c.DeckPrefix, c.Position = nil, nil
	if err != nil {
		return RoomState{}, err
	}
	session := &room{snapshot: snapshot{ID: randomID(12), Conf: c, Version: 1, BotSeed: randomSeed()},
		hand: h, rotation: r}
	var invites []Invite
	for i := range c.Humans {
		token := randomID(24)
		session.Tokens = append(session.Tokens, token)
		invites = append(invites, Invite{i, token})
	}
	if err = s.pump(session); err != nil {
		return RoomState{}, err
	}
	session.refreshClock(s.now().UnixMilli())
	if err = s.save(session); err != nil {
		return RoomState{}, err
	}
	s.rooms[session.ID] = session
	view := s.state(session, 0)
	view.Invites = invites
	return view, nil
}

func (s *TableStore) save(r *room) error {
	if s.directory == "" {
		return nil
	}
	r.Replay = r.hand.EditRecord()
	return artifact.WriteJSON(filepath.Join(s.directory, r.ID+".json"), r.snapshot)
}

func (s *TableStore) authorized(id, token string) (*room, int, error) {
	r, ok := s.rooms[id]
	if ok && len(token) == 48 {
		for i, candidate := range r.Tokens {
			if subtle.ConstantTimeCompare([]byte(token), []byte(candidate)) == 1 {
				return r, i, nil
			}
		}
	}
	return nil, -1, fmt.Errorf("room is unavailable with this credential")
}

func (s *TableStore) state(r *room, seat int) RoomState {
	out := RoomState{ID: r.ID, Version: r.Version, Game: r.Conf.Game, Mode: r.Conf.Mode, HumanSeats: r.Conf.Humans,
		Paused: r.Paused, Clock: r.clock(s.now().UnixMilli()), LastTimeout: r.LastTimeout, View: r.hand.Observe(seat), HandNumber: r.Number,
		Rotation: []string{}, History: []HandSummary{}, BotPolicy: "balanced baseline"}
	if s.model != nil {
		out.BotPolicy = fmt.Sprintf("%s/%s · seed %d", s.model.Revision, out.View.Profile.ID, s.model.Seed)
	}
	if r.Conf.Mode == "editor" {
		v := r.hand.Observe(-1)
		viewer := v.Actor
		if viewer < 0 {
			viewer = seat
		}
		out.View = r.hand.Observe(viewer)
		replay := r.hand.EditRecord()
		out.Editor = &replay
	}
	if r.rotation != nil {
		_, out.Leg, out.LegOffset, _ = r.rotation.Resolve(uint64(r.Number))
		out.Rotation = r.rotation.Legs
		out.HandsPerLeg = r.rotation.Hands
	}
	for i, past := range r.History {
		out.History = append(out.History, HandSummary{i, past.Setup.Profile, len(past.Decisions)})
	}
	return out
}

func (s *TableStore) pump(r *room) error {
	if r.Conf.Mode == "editor" || r.Paused {
		return nil
	}
	for i := 0; i < 500; i++ {
		v := r.hand.Observe(-1)
		if v.Phase == poker.Complete || v.Actor < r.Conf.Humans {
			return nil
		}
		view := r.hand.Observe(v.Actor)
		bot := randv2(r.BotSeed, uint64(len(view.Events)), uint64(r.Number), uint64(v.Actor))
		a := poker.Baseline(view, poker.Standard, bot)
		if s.model != nil {
			var err error
			history := poker.PublicTendencies(view, (v.Actor+1)%len(v.Seats))
			a, err = s.model.Act(view, history, bot)
			if err != nil {
				return err
			}
		}
		if err := r.hand.Apply(v.Actor, a); err != nil {
			return err
		}
	}
	return fmt.Errorf("bot action bound reached")
}

func randv2(key, event, hand, seat uint64) float64 {
	seed := key ^ (event+1)*0x9e3779b97f4a7c15 ^ hand*0x517cc1b727220a95
	return randv2Source(seed, seat)
}

func randv2Source(seed, seat uint64) float64 {
	random := rand.New(rand.NewPCG(seed, seat))
	return random.Float64()
}

type Mutation struct {
	Version uint64       `json:"version"`
	Command string       `json:"command"`
	Action  poker.Action `json:"action"`
}

func (s *TableStore) mutate(r *room, seat int, m Mutation) (RoomState, error) {
	now := s.now().UnixMilli()
	if err := s.expire(r, now); err != nil {
		return RoomState{}, err
	}
	if m.Version != r.Version {
		return RoomState{}, fmt.Errorf("table changed; refresh and retry")
	}
	fork := *r
	fork.hand = r.hand.SnapshotAnalysis()
	switch m.Command {
	case "act":
		if r.Paused {
			return RoomState{}, fmt.Errorf("table is paused")
		}
		if r.Conf.Mode == "editor" {
			seat = fork.hand.Observe(-1).Actor
		}
		if err := fork.hand.Apply(seat, m.Action); err != nil {
			return RoomState{}, err
		}
	case "pause", "resume":
		if seat != 0 {
			return RoomState{}, fmt.Errorf("only seat 1 controls the table")
		}
		if (m.Command == "pause") == r.Paused {
			return s.state(r, seat), nil
		}
		fork.togglePause(now)
	case "next":
		v := r.hand.Observe(-1)
		past, complete := r.hand.Replay()
		if !complete || seat != 0 || r.Number+1 >= maxHistory || r.Paused {
			return RoomState{}, fmt.Errorf("next hand requires a completed, available table and the host")
		}
		stack := make([]poker.Chips, len(v.Seats))
		for i, seat := range v.Seats {
			stack[i] = seat.Stack
			if seat.Stack == 0 {
				return RoomState{}, fmt.Errorf("seat %d is out of chips; open a new table", i+1)
			}
		}
		p, _, err := resolved(r.Conf, r.Number+1)
		if err != nil {
			return RoomState{}, err
		}
		fork.Number++
		fork.LastTimeout = nil
		fork.History = append(slices.Clone(r.History), past)
		fork.hand, err = poker.NewHand(poker.MatchSetup(p, stack, (v.Button+1)%len(stack)), randomSeed())
		if err != nil {
			return RoomState{}, err
		}
	default:
		return RoomState{}, fmt.Errorf("unknown table operation")
	}
	if err := s.pump(&fork); err != nil {
		return RoomState{}, err
	}
	if m.Command == "act" || m.Command == "next" {
		fork.refreshClock(s.now().UnixMilli())
	}
	if err := s.commit(r, &fork); err != nil {
		return RoomState{}, err
	}
	return s.state(r, seat), nil
}
