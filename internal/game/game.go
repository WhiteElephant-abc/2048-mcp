package game

import (
	"errors"
	"math/rand/v2"
)

type Rand interface {
	IntN(n int) int
	Float64() float64
}

type systemRand struct{}

func (systemRand) IntN(n int) int   { return rand.IntN(n) }
func (systemRand) Float64() float64 { return rand.Float64() }

func NewRandom() Rand { return systemRand{} }

type Game struct {
	cfg           Config
	cells         []uint8
	score         uint64
	moves         uint64
	targetReached bool
	finished      bool
	rng           Rand
}

type Turn struct {
	SlideBoard    [][]uint64
	Movements     []Movement
	Spawn         Spawn
	ReachedTarget bool
}

func New(cfg Config, rng Rand) (*Game, []Spawn, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	if rng == nil {
		rng = systemRand{}
	}
	g := &Game{
		cfg:   cfg,
		cells: make([]uint8, cfg.Rows*cfg.Cols),
		rng:   rng,
	}
	spawns := make([]Spawn, 0, 2)
	for range 2 {
		sp, ok := g.spawnTile()
		if !ok {
			return nil, nil, errors.New("cannot place starting tiles")
		}
		spawns = append(spawns, sp)
	}
	return g, spawns, nil
}

func (g *Game) Config() Config      { return g.cfg }
func (g *Game) Rows() int           { return g.cfg.Rows }
func (g *Game) Cols() int           { return g.cfg.Cols }
func (g *Game) Score() uint64       { return g.score }
func (g *Game) Moves() uint64       { return g.moves }
func (g *Game) TargetReached() bool { return g.targetReached }
func (g *Game) Finished() bool      { return g.finished }

func (g *Game) Board() [][]uint64 {
	return boardFromCells(g.cells, g.cfg.Rows, g.cfg.Cols)
}

func (g *Game) LegalMoves() []Direction {
	legal := make([]Direction, 0, len(Directions))
	for _, d := range Directions {
		_, moves, _ := shiftCells(g.cells, g.cfg.Rows, g.cfg.Cols, d)
		if len(moves) > 0 {
			legal = append(legal, d)
		}
	}
	return legal
}

func (g *Game) Move(dir Direction) (Turn, bool) {
	if !ValidDirection(dir) {
		return Turn{}, false
	}
	next, moves, maxMerge := shiftCells(g.cells, g.cfg.Rows, g.cfg.Cols, dir)
	if len(moves) == 0 {
		return Turn{}, false
	}

	slideBoard := boardFromCells(next, g.cfg.Rows, g.cfg.Cols)
	score := scoreCells(next)
	reachedNow := !g.targetReached && maxMerge >= targetExp

	spawn, ok := g.spawnOn(&next)
	if !ok {
		return Turn{}, false
	}

	g.cells = next
	g.score = score
	g.moves++
	if reachedNow {
		g.targetReached = true
	}
	g.finished = finishedCells(g.cells, g.cfg.Rows, g.cfg.Cols)

	return Turn{
		SlideBoard:    slideBoard,
		Movements:     moves,
		Spawn:         spawn,
		ReachedTarget: reachedNow,
	}, true
}

func (g *Game) spawnTile() (Spawn, bool) {
	return g.spawnOn(&g.cells)
}

func (g *Game) spawnOn(cells *[]uint8) (Spawn, bool) {
	empties := make([]int, 0, len(*cells))
	for i, v := range *cells {
		if v == 0 {
			empties = append(empties, i)
		}
	}
	if len(empties) == 0 {
		return Spawn{}, false
	}

	idx := empties[g.rng.IntN(len(empties))]
	exp := uint8(1)
	if g.cfg.Spawn == TwosAndFours && g.rng.Float64() < 0.1 {
		exp = 2
	}
	(*cells)[idx] = exp

	return Spawn{Row: idx / g.cfg.Cols, Col: idx % g.cfg.Cols, Value: tileValue(exp)}, true
}

func boardFromCells(cells []uint8, rows, cols int) [][]uint64 {
	board := make([][]uint64, rows)
	for r := 0; r < rows; r++ {
		row := make([]uint64, cols)
		for c := 0; c < cols; c++ {
			row[c] = tileValue(cells[r*cols+c])
		}
		board[r] = row
	}
	return board
}

func scoreCells(cells []uint8) uint64 {
	var total uint64
	for _, exp := range cells {
		if exp >= 2 {
			total += tileValue(exp) * uint64(exp-1)
		}
	}
	return total
}

func tileValue(exp uint8) uint64 {
	if exp == 0 {
		return 0
	}
	return uint64(1) << exp
}

func finishedCells(cells []uint8, rows, cols int) bool {
	for _, v := range cells {
		if v == 0 {
			return false
		}
	}
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v := cells[r*cols+c]
			if r+1 < rows && cells[(r+1)*cols+c] == v {
				return false
			}
			if c+1 < cols && cells[r*cols+c+1] == v {
				return false
			}
		}
	}
	return true
}
