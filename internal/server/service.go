package server

import (
	"sync"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
)

type State struct {
	Board         [][]uint64       `json:"board"`
	Score         uint64           `json:"score"`
	Config        game.Config      `json:"config"`
	LegalMoves    []game.Direction `json:"legal_moves"`
	Moves         uint64           `json:"moves"`
	TargetReached bool             `json:"target_reached"`
	Finished      bool             `json:"finished"`
}

type Snapshot struct {
	Seq    uint64 `json:"seq"`
	GameID uint64 `json:"game_id"`
	State  State  `json:"state"`
}

type Event struct {
	Seq              uint64          `json:"seq"`
	GameID           uint64          `json:"game_id"`
	Type             string          `json:"type"`
	SlideBoard       [][]uint64      `json:"slide_board,omitempty"`
	Movements        []game.Movement `json:"movements,omitempty"`
	Spawns           []game.Spawn    `json:"spawns,omitempty"`
	TargetReachedNow bool            `json:"target_reached_now,omitempty"`
	State            State           `json:"state"`
}

type MoveOutcome struct {
	Moved    bool
	Reason   string
	Snapshot Snapshot
}

type subscriber struct {
	ch chan Event
}

type Service struct {
	mu     sync.Mutex
	game   *game.Game
	seq    uint64
	gameID uint64
	subs   map[*subscriber]struct{}
}

func NewService() *Service {
	cfg := game.DefaultConfig()
	g, _, err := game.New(cfg, game.NewRandom())
	if err != nil {
		panic(err)
	}
	return &Service{
		game:   g,
		gameID: 1,
		subs:   make(map[*subscriber]struct{}),
	}
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *Service) Move(dir game.Direction) MoveOutcome {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !game.ValidDirection(dir) {
		return MoveOutcome{Reason: "invalid_direction", Snapshot: s.snapshotLocked()}
	}
	if s.game.Finished() {
		return MoveOutcome{Reason: "game_over", Snapshot: s.snapshotLocked()}
	}

	turn, ok := s.game.Move(dir)
	if !ok {
		return MoveOutcome{Reason: "no_movement", Snapshot: s.snapshotLocked()}
	}

	s.seq++
	ev := Event{
		Seq:              s.seq,
		GameID:           s.gameID,
		Type:             "move",
		SlideBoard:       turn.SlideBoard,
		Movements:        turn.Movements,
		Spawns:           []game.Spawn{turn.Spawn},
		TargetReachedNow: turn.ReachedTarget,
		State:            s.stateLocked(),
	}
	s.publishLocked(ev)

	return MoveOutcome{Moved: true, Snapshot: s.snapshotLocked()}
}

func (s *Service) NewGame(cfg game.Config) (Snapshot, error) {
	if err := cfg.Validate(); err != nil {
		return Snapshot{}, err
	}
	g, spawns, err := game.New(cfg, game.NewRandom())
	if err != nil {
		return Snapshot{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.game = g
	s.gameID++
	s.seq++
	ev := Event{
		Seq:    s.seq,
		GameID: s.gameID,
		Type:   "new_game",
		Spawns: spawns,
		State:  s.stateLocked(),
	}
	s.publishLocked(ev)

	return s.snapshotLocked(), nil
}

func (s *Service) Subscribe() (Snapshot, <-chan Event, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := s.snapshotLocked()
	sub := &subscriber{ch: make(chan Event, 64)}
	s.subs[sub] = struct{}{}

	var once sync.Once
	cancel := func() {
		once.Do(func() { s.unsubscribe(sub) })
	}
	return snap, sub.ch, cancel
}

func (s *Service) unsubscribe(sub *subscriber) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.subs[sub]; ok {
		delete(s.subs, sub)
		close(sub.ch)
	}
}

func (s *Service) publishLocked(ev Event) {
	for sub := range s.subs {
		select {
		case sub.ch <- ev:
		default:
			delete(s.subs, sub)
			close(sub.ch)
		}
	}
}

func (s *Service) snapshotLocked() Snapshot {
	return Snapshot{
		Seq:    s.seq,
		GameID: s.gameID,
		State:  s.stateLocked(),
	}
}

func (s *Service) stateLocked() State {
	return State{
		Board:         s.game.Board(),
		Score:         s.game.Score(),
		Config:        s.game.Config(),
		LegalMoves:    s.game.LegalMoves(),
		Moves:         s.game.Moves(),
		TargetReached: s.game.TargetReached(),
		Finished:      s.game.Finished(),
	}
}
