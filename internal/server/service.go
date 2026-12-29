package server

import (
	"encoding/json"
	"io"
	"log/slog"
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
	Direction        game.Direction  `json:"direction,omitempty"`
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
	store  *Store
	out    *json.Encoder
}

func NewService(store *Store, out io.Writer) *Service {
	s := &Service{
		subs:  make(map[*subscriber]struct{}),
		store: store,
	}
	if out != nil {
		s.out = json.NewEncoder(out)
	}

	if store != nil {
		saved, ok, err := store.Load()
		if err != nil {
			slog.Warn("load saved game failed", "path", store.Path(), "error", err)
		} else if ok {
			g, restoreErr := game.Restore(saved.Game, game.NewRandom())
			if restoreErr != nil {
				slog.Warn("saved game invalid", "path", store.Path(), "error", restoreErr)
			} else {
				s.game = g
				s.gameID = saved.GameID
				s.seq = saved.Seq + 1
				ev := Event{
					Seq:    s.seq,
					GameID: s.gameID,
					Type:   "restore",
					State:  s.stateLocked(),
				}
				s.emit(ev)
				s.persistLocked()
				slog.Info("game restored",
					"game_id", s.gameID,
					"seq", s.seq,
					"rows", g.Config().Rows,
					"cols", g.Config().Cols,
					"spawn", string(g.Config().Spawn),
					"score", g.Score(),
					"moves", g.Moves(),
					"finished", g.Finished(),
				)
				return s
			}
		}
	}

	cfg := game.DefaultConfig()
	g, spawns, err := game.New(cfg, game.NewRandom())
	if err != nil {
		panic(err)
	}
	s.game = g
	s.gameID = 1
	s.seq = 1
	ev := Event{
		Seq:    s.seq,
		GameID: s.gameID,
		Type:   "new_game",
		Spawns: spawns,
		State:  s.stateLocked(),
	}
	s.emit(ev)
	s.persistLocked()
	slog.Info("new game created",
		"game_id", s.gameID,
		"seq", s.seq,
		"rows", cfg.Rows,
		"cols", cfg.Cols,
		"spawn", string(cfg.Spawn),
	)
	return s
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
		slog.Info("move not applied", "direction", string(dir), "reason", "invalid_direction", "game_id", s.gameID, "seq", s.seq)
		return MoveOutcome{Reason: "invalid_direction", Snapshot: s.snapshotLocked()}
	}
	if s.game.Finished() {
		slog.Info("move not applied", "direction", string(dir), "reason", "game_over", "game_id", s.gameID, "seq", s.seq)
		return MoveOutcome{Reason: "game_over", Snapshot: s.snapshotLocked()}
	}

	turn, ok := s.game.Move(dir)
	if !ok {
		slog.Info("move not applied", "direction", string(dir), "reason", "no_movement", "game_id", s.gameID, "seq", s.seq)
		return MoveOutcome{Reason: "no_movement", Snapshot: s.snapshotLocked()}
	}

	s.seq++
	ev := Event{
		Seq:              s.seq,
		GameID:           s.gameID,
		Type:             "move",
		Direction:        dir,
		SlideBoard:       turn.SlideBoard,
		Movements:        turn.Movements,
		Spawns:           []game.Spawn{turn.Spawn},
		TargetReachedNow: turn.ReachedTarget,
		State:            s.stateLocked(),
	}
	s.emit(ev)
	s.persistLocked()
	s.publishLocked(ev)

	snap := s.snapshotLocked()
	slog.Info("move applied",
		"direction", string(dir),
		"game_id", s.gameID,
		"seq", s.seq,
		"score", snap.State.Score,
		"moves", snap.State.Moves,
		"target_reached", snap.State.TargetReached,
		"finished", snap.State.Finished,
		"spawn_row", turn.Spawn.Row,
		"spawn_col", turn.Spawn.Col,
		"spawn_value", turn.Spawn.Value,
	)
	return MoveOutcome{Moved: true, Snapshot: snap}
}

func (s *Service) NewGame(cfg game.Config) (Snapshot, error) {
	if err := cfg.Validate(); err != nil {
		slog.Warn("new game rejected", "rows", cfg.Rows, "cols", cfg.Cols, "spawn", string(cfg.Spawn), "error", err)
		return Snapshot{}, err
	}
	g, spawns, err := game.New(cfg, game.NewRandom())
	if err != nil {
		slog.Warn("new game rejected", "rows", cfg.Rows, "cols", cfg.Cols, "spawn", string(cfg.Spawn), "error", err)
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
	s.emit(ev)
	s.persistLocked()
	s.publishLocked(ev)

	slog.Info("new game created",
		"game_id", s.gameID,
		"seq", s.seq,
		"rows", cfg.Rows,
		"cols", cfg.Cols,
		"spawn", string(cfg.Spawn),
	)
	return s.snapshotLocked(), nil
}

func (s *Service) Subscribe() (Snapshot, <-chan Event, func()) {
	s.mu.Lock()
	defer s.mu.Unlock()

	snap := s.snapshotLocked()
	sub := &subscriber{ch: make(chan Event, 64)}
	s.subs[sub] = struct{}{}
	slog.Info("sse subscriber added", "game_id", s.gameID, "seq", s.seq, "subscribers", len(s.subs))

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
		slog.Info("sse subscriber removed", "subscribers", len(s.subs))
	}
}

func (s *Service) publishLocked(ev Event) {
	for sub := range s.subs {
		select {
		case sub.ch <- ev:
		default:
			delete(s.subs, sub)
			close(sub.ch)
			slog.Warn("sse subscriber dropped", "reason", "queue full", "subscribers", len(s.subs))
		}
	}
}

func (s *Service) emit(ev Event) {
	if s.out == nil {
		return
	}
	if err := s.out.Encode(ev); err != nil {
		slog.Error("write event to stdout failed", "type", ev.Type, "seq", ev.Seq, "error", err)
	}
}

func (s *Service) persistLocked() {
	if s.store == nil {
		return
	}
	st := storedState{
		GameID: s.gameID,
		Seq:    s.seq,
		Game:   s.game.SaveState(),
	}
	if err := s.store.Save(st); err != nil {
		slog.Error("save game state failed", "path", s.store.Path(), "error", err)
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
