package replay

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
)

type State struct {
	Board         [][]uint64  `json:"board"`
	Score         uint64      `json:"score"`
	Config        game.Config `json:"config"`
	Moves         uint64      `json:"moves"`
	TargetReached bool        `json:"target_reached"`
	Finished      bool        `json:"finished"`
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

func Scan(r io.Reader, fn func(Event) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 16*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var ev Event
		if err := json.Unmarshal(line, &ev); err != nil {
			return fmt.Errorf("line %d: %w", lineNo, err)
		}
		if err := fn(ev); err != nil {
			return fmt.Errorf("line %d: %w", lineNo, err)
		}
	}
	return scanner.Err()
}
