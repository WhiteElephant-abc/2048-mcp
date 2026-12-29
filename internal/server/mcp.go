package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var sdkLogger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))

type GetStateInput struct{}

type MoveInput struct {
	Direction string `json:"direction"`
}

type NewGameInput struct {
	Rows  *int   `json:"rows,omitempty"`
	Cols  *int   `json:"cols,omitempty"`
	Spawn string `json:"spawn,omitempty"`
}

var moveInputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"direction": map[string]any{
			"type":        "string",
			"enum":        []string{"up", "down", "left", "right"},
			"description": "Direction to slide all tiles.",
		},
	},
	"required":             []string{"direction"},
	"additionalProperties": false,
}

var newGameInputSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"rows": map[string]any{
			"type":        "integer",
			"minimum":     1,
			"maximum":     9,
			"default":     4,
			"description": "Number of rows. rows * cols must be at least 3.",
		},
		"cols": map[string]any{
			"type":        "integer",
			"minimum":     1,
			"maximum":     9,
			"default":     4,
			"description": "Number of columns. rows * cols must be at least 3.",
		},
		"spawn": map[string]any{
			"type":        "string",
			"enum":        []string{"twos-only", "twos-and-fours"},
			"default":     "twos-only",
			"description": "twos-only always spawns 2; twos-and-fours spawns 4 with 10% probability.",
		},
	},
	"additionalProperties": false,
}

func newMCPServer(svc *Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "2048", Version: "1.0.0"}, &mcp.ServerOptions{Logger: sdkLogger})

	mcp.AddTool(server, &mcp.Tool{
		Name:  "get_state",
		Title: "Get 2048 state",
		Description: "Read the single shared 2048 game. Rows are listed top to bottom and columns left to right. " +
			"Board entries are tile values; 0 is empty. legal moves contains directions that would change the board. " +
			"Reaching 2048 does not end the game; finished becomes true only when no move is possible. " +
			"The game is shared by all MCP clients and viewers. Use new_game to reset or reconfigure it.",
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    true,
			IdempotentHint:  true,
			DestructiveHint: boolPtr(false),
			OpenWorldHint:   boolPtr(false),
		},
	}, handleGetState(svc))

	mcp.AddTool(server, &mcp.Tool{
		Name:  "move",
		Title: "Move tiles",
		Description: "Slide all tiles up, down, left, or right. A move that changes the board spawns one new tile and reports applied. " +
			"A direction that moves nothing, or any move after the game is finished, changes nothing and spawns nothing; " +
			"the result says not applied with a reason and lists legal moves. This tool never starts a new game. " +
			"Target is always 2048 and play continues after reaching it.",
		InputSchema: moveInputSchema,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    false,
			IdempotentHint:  false,
			DestructiveHint: boolPtr(false),
			OpenWorldHint:   boolPtr(false),
		},
	}, handleMove(svc))

	mcp.AddTool(server, &mcp.Tool{
		Name:  "new_game",
		Title: "Start a new game",
		Description: "Replace the shared game immediately with a new one, even mid-game or after game over. " +
			"All settings are optional and default to a 4x4 board with twos-only spawning. " +
			"rows and cols are each 1..9 and rows * cols must be at least 3. " +
			"twos-and-fours spawns a 4 with 10% probability. Settings stay fixed for the whole game; " +
			"call new_game again to change them. Target is always 2048 and play continues after reaching it. " +
			"Every connected viewer resets to the new game.",
		InputSchema: newGameInputSchema,
		Annotations: &mcp.ToolAnnotations{
			ReadOnlyHint:    false,
			IdempotentHint:  false,
			DestructiveHint: boolPtr(true),
			OpenWorldHint:   boolPtr(false),
		},
	}, handleNewGame(svc))

	return server
}

func handleGetState(svc *Service) mcp.ToolHandlerFor[GetStateInput, any] {
	return func(_ context.Context, _ *mcp.CallToolRequest, _ GetStateInput) (*mcp.CallToolResult, any, error) {
		snap := svc.Snapshot()
		slog.Info("tool call", "tool", "get_state", "game_id", snap.GameID, "seq", snap.Seq)
		return textResult(formatState(snap.GameID, snap.State, "")), nil, nil
	}
}

func handleMove(svc *Service) mcp.ToolHandlerFor[MoveInput, any] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in MoveInput) (*mcp.CallToolResult, any, error) {
		slog.Info("tool call", "tool", "move", "direction", in.Direction)
		outcome := svc.Move(game.Direction(in.Direction))
		prefix := ""
		if !outcome.Moved {
			prefix = fmt.Sprintf("Not applied (%s).\n", outcome.Reason)
		}
		return textResult(formatState(outcome.Snapshot.GameID, outcome.Snapshot.State, prefix)), nil, nil
	}
}

func handleNewGame(svc *Service) mcp.ToolHandlerFor[NewGameInput, any] {
	return func(_ context.Context, _ *mcp.CallToolRequest, in NewGameInput) (*mcp.CallToolResult, any, error) {
		cfg := game.DefaultConfig()
		if in.Rows != nil {
			cfg.Rows = *in.Rows
		}
		if in.Cols != nil {
			cfg.Cols = *in.Cols
		}
		if in.Spawn != "" {
			cfg.Spawn = game.SpawnStrategy(in.Spawn)
		}
		slog.Info("tool call", "tool", "new_game", "rows", cfg.Rows, "cols", cfg.Cols, "spawn", string(cfg.Spawn))

		snap, err := svc.NewGame(cfg)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid game configuration: %w", err)
		}
		return textResult(formatState(snap.GameID, snap.State, "")), nil, nil
	}
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}

func formatState(gameID uint64, st State, prefix string) string {
	var b strings.Builder
	b.WriteString(prefix)
	status := "playing"
	if st.Finished {
		status = "game_over"
	}
	fmt.Fprintf(&b, "2048 | game %d | move %d | score %d\n", gameID, st.Moves, st.Score)
	fmt.Fprintf(&b, "status: %s | finished: %t | target 2048 reached: %t\n", status, st.Finished, st.TargetReached)
	fmt.Fprintf(&b, "config: rows=%d cols=%d spawn=%s\n", st.Config.Rows, st.Config.Cols, st.Config.Spawn)
	b.WriteString("board (top to bottom, 0 = empty):\n")
	for _, row := range st.Board {
		for col, v := range row {
			if col > 0 {
				b.WriteByte(' ')
			}
			fmt.Fprintf(&b, "%d", v)
		}
		b.WriteByte('\n')
	}
	if len(st.LegalMoves) == 0 {
		b.WriteString("legal moves: none\n")
	} else {
		names := make([]string, len(st.LegalMoves))
		for i, d := range st.LegalMoves {
			names[i] = string(d)
		}
		fmt.Fprintf(&b, "legal moves: %s\n", strings.Join(names, ", "))
	}
	return b.String()
}

func boolPtr(v bool) *bool { return &v }
