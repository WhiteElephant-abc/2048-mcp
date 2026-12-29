package game

import "fmt"

type SpawnStrategy string

const (
	TwosOnly     SpawnStrategy = "twos-only"
	TwosAndFours SpawnStrategy = "twos-and-fours"
)

const (
	TargetValue = 2048
	targetExp   = 11

	DefaultRows = 4
	DefaultCols = 4
	MinDim      = 1
	MaxDim      = 9
	MinCells    = 3
)

type Config struct {
	Rows  int           `json:"rows"`
	Cols  int           `json:"cols"`
	Spawn SpawnStrategy `json:"spawn"`
}

func DefaultConfig() Config {
	return Config{Rows: DefaultRows, Cols: DefaultCols, Spawn: TwosOnly}
}

func (c Config) Validate() error {
	if c.Rows < MinDim || c.Rows > MaxDim {
		return fmt.Errorf("rows must be between %d and %d", MinDim, MaxDim)
	}
	if c.Cols < MinDim || c.Cols > MaxDim {
		return fmt.Errorf("cols must be between %d and %d", MinDim, MaxDim)
	}
	if c.Rows*c.Cols < MinCells {
		return fmt.Errorf("the board must have at least %d cells", MinCells)
	}
	switch c.Spawn {
	case TwosOnly, TwosAndFours:
	default:
		return fmt.Errorf("spawn must be %q or %q", TwosOnly, TwosAndFours)
	}
	return nil
}

type Direction string

const (
	Up    Direction = "up"
	Down  Direction = "down"
	Left  Direction = "left"
	Right Direction = "right"
)

var Directions = [...]Direction{Up, Down, Left, Right}

func ValidDirection(d Direction) bool {
	switch d {
	case Up, Down, Left, Right:
		return true
	default:
		return false
	}
}
