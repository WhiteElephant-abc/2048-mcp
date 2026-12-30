package replay

import (
	"fmt"
	"reflect"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
)

const PhaseMs = 130

type Step struct {
	Type             string          `json:"type"`
	StartMs          int             `json:"start_ms"`
	DurationMs       int             `json:"duration_ms"`
	EndMs            int             `json:"end_ms"`
	Direction        string          `json:"direction,omitempty"`
	SlideBoard       [][]uint64      `json:"slide_board,omitempty"`
	Movements        []game.Movement `json:"movements,omitempty"`
	Spawns           []game.Spawn    `json:"spawns,omitempty"`
	TargetReachedNow bool            `json:"target_reached_now,omitempty"`
	State            State           `json:"state"`
}

type Builder struct {
	holdMs  int
	gameID  uint64
	now     int
	hasLast bool
	last    State
}

func NewBuilder(holdMs int, gameID uint64) *Builder {
	return &Builder{holdMs: holdMs, gameID: gameID}
}

func (b *Builder) ElapsedMs() int {
	return b.now
}

func (b *Builder) Add(ev Event) (*Step, error) {
	if b.gameID != 0 && ev.GameID != b.gameID {
		return nil, nil
	}
	if err := validateState(ev.State); err != nil {
		return nil, fmt.Errorf("%s event: %w", ev.Type, err)
	}
	rows, cols := ev.State.Config.Rows, ev.State.Config.Cols

	step := Step{
		Type:             ev.Type,
		Direction:        string(ev.Direction),
		SlideBoard:       ev.SlideBoard,
		Movements:        ev.Movements,
		Spawns:           ev.Spawns,
		TargetReachedNow: ev.TargetReachedNow,
		State:            ev.State,
	}

	switch ev.Type {
	case "restore":
		if b.hasLast && reflect.DeepEqual(b.last, ev.State) {
			return nil, nil
		}
		step.DurationMs = b.holdMs
	case "new_game":
		step.DurationMs = PhaseMs + b.holdMs
		if err := validateSpawns(step.Spawns, rows, cols); err != nil {
			return nil, fmt.Errorf("new_game event: %w", err)
		}
	case "move":
		step.DurationMs = 2*PhaseMs + b.holdMs
		if err := validateBoard(ev.SlideBoard, rows, cols, "slide_board"); err != nil {
			return nil, fmt.Errorf("move event: %w", err)
		}
		if err := validateMovements(step.Movements, rows, cols); err != nil {
			return nil, fmt.Errorf("move event: %w", err)
		}
		if err := validateSpawns(step.Spawns, rows, cols); err != nil {
			return nil, fmt.Errorf("move event: %w", err)
		}
	default:
		return nil, fmt.Errorf("unknown event type %q", ev.Type)
	}

	b.hasLast = true
	b.last = ev.State

	if step.DurationMs <= 0 {
		return nil, nil
	}
	step.StartMs = b.now
	step.EndMs = b.now + step.DurationMs
	b.now = step.EndMs
	return &step, nil
}

func validateState(st State) error {
	if err := st.Config.Validate(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	return validateBoard(st.Board, st.Config.Rows, st.Config.Cols, "board")
}

func validateBoard(board [][]uint64, rows, cols int, label string) error {
	if len(board) != rows {
		return fmt.Errorf("%s has %d rows, want %d", label, len(board), rows)
	}
	for r, row := range board {
		if len(row) != cols {
			return fmt.Errorf("%s row %d has %d cells, want %d", label, r, len(row), cols)
		}
		for c, value := range row {
			if value == 0 {
				continue
			}
			if value < 2 || value&(value-1) != 0 {
				return fmt.Errorf("%s cell (%d,%d) value %d is not a power of two", label, r, c, value)
			}
		}
	}
	return nil
}

func validateMovements(movements []game.Movement, rows, cols int) error {
	for i, m := range movements {
		if err := validatePos(m.From.Row, m.From.Col, rows, cols, fmt.Sprintf("movement %d from", i)); err != nil {
			return err
		}
		if err := validatePos(m.To.Row, m.To.Col, rows, cols, fmt.Sprintf("movement %d to", i)); err != nil {
			return err
		}
		if m.Value < 2 || m.Value&(m.Value-1) != 0 {
			return fmt.Errorf("movement %d value %d is not a power of two", i, m.Value)
		}
	}
	return nil
}

func validateSpawns(spawns []game.Spawn, rows, cols int) error {
	for i, s := range spawns {
		if err := validatePos(s.Row, s.Col, rows, cols, fmt.Sprintf("spawn %d", i)); err != nil {
			return err
		}
		if s.Value < 2 || s.Value&(s.Value-1) != 0 {
			return fmt.Errorf("spawn %d value %d is not a power of two", i, s.Value)
		}
	}
	return nil
}

func validatePos(row, col, rows, cols int, label string) error {
	if row < 0 || row >= rows || col < 0 || col >= cols {
		return fmt.Errorf("%s (%d,%d) is outside %dx%d", label, row, col, rows, cols)
	}
	return nil
}
