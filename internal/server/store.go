package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/WhiteElephant-abc/2048-mcp/internal/game"
)

type storedState struct {
	GameID uint64          `json:"game_id"`
	Seq    uint64          `json:"seq"`
	Game   game.SavedState `json:"game"`
}

type Store struct {
	path string
}

func NewStore(path string) *Store {
	return &Store{path: path}
}

func (s *Store) Path() string {
	return s.path
}

func (s *Store) Load() (storedState, bool, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return storedState{}, false, nil
	}
	if err != nil {
		return storedState{}, false, err
	}
	var st storedState
	if err := json.Unmarshal(data, &st); err != nil {
		return storedState{}, false, err
	}
	if st.GameID == 0 {
		return storedState{}, false, errors.New("saved game_id is zero")
	}
	return st, true, nil
}

func (s *Store) Save(st storedState) error {
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".state-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	remove := true
	defer func() {
		if remove {
			_ = os.Remove(name)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, s.path); err != nil {
		return fmt.Errorf("replace state: %w", err)
	}
	remove = false
	return nil
}
