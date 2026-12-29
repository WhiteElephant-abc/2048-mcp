package game

import (
	"fmt"
	"math/bits"
)

type SavedState struct {
	Config        Config     `json:"config"`
	Board         [][]uint64 `json:"board"`
	Score         uint64     `json:"score"`
	Moves         uint64     `json:"moves"`
	TargetReached bool       `json:"target_reached"`
	Finished      bool       `json:"finished"`
}

func (g *Game) SaveState() SavedState {
	return SavedState{
		Config:        g.cfg,
		Board:         g.Board(),
		Score:         g.score,
		Moves:         g.moves,
		TargetReached: g.targetReached,
		Finished:      g.finished,
	}
}

func Restore(saved SavedState, rng Rand) (*Game, error) {
	if err := saved.Config.Validate(); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	rows, cols := saved.Config.Rows, saved.Config.Cols
	if len(saved.Board) != rows {
		return nil, fmt.Errorf("board has %d rows, want %d", len(saved.Board), rows)
	}
	cells := make([]uint8, rows*cols)
	for r, row := range saved.Board {
		if len(row) != cols {
			return nil, fmt.Errorf("row %d has %d cells, want %d", r, len(row), cols)
		}
		for c, value := range row {
			if value == 0 {
				continue
			}
			if value < 2 || value&(value-1) != 0 {
				return nil, fmt.Errorf("cell (%d,%d) value %d is not a power of two", r, c, value)
			}
			cells[r*cols+c] = uint8(bits.Len64(value) - 1)
		}
	}
	if saved.Finished != finishedCells(cells, rows, cols) {
		return nil, fmt.Errorf("finished flag does not match board")
	}
	if rng == nil {
		rng = systemRand{}
	}
	return &Game{
		cfg:           saved.Config,
		cells:         cells,
		score:         saved.Score,
		moves:         saved.Moves,
		targetReached: saved.TargetReached,
		finished:      saved.Finished,
		rng:           rng,
	}, nil
}
