// Package store provides small, atomic JSON files for preferences and cache.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// State is the persistent user preference file.
type State struct {
	Version   int              `json:"version"`
	Watchlist []string         `json:"watchlist"`
	Active    string           `json:"active,omitempty"`
	Compare   string           `json:"compare,omitempty"`
	ReadNews  map[string]int64 `json:"read_news,omitempty"`
}

// DefaultWatchlist is used only on the very first run. An explicit empty
// watchlist is preserved on later runs.
func DefaultWatchlist() []string {
	return []string{"NVDA", "AAPL", "MSFT", "TSLA", "AMD", "SPY"}
}

// LoadState loads state. The boolean reports whether the file existed.
func LoadState(path string) (State, bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return State{
			Version:   1,
			Watchlist: append([]string(nil), DefaultWatchlist()...),
			ReadNews:  make(map[string]int64),
		}, false, nil
	}
	if err != nil {
		return State{}, false, fmt.Errorf("read state: %w", err)
	}
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return State{}, true, fmt.Errorf("decode state: %w", err)
	}
	if state.ReadNews == nil {
		state.ReadNews = make(map[string]int64)
	}
	return state, true, nil
}

// SaveState writes state atomically with owner-only permissions.
func SaveState(path string, state State) error {
	state.Version = 1
	return SaveJSON(path, state, 0o600)
}

// LoadJSON reads a JSON file into dst. Missing files are not an error.
func LoadJSON(path string, dst any) (bool, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}
	if len(data) == 0 {
		return true, nil
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return true, fmt.Errorf("decode %s: %w", filepath.Base(path), err)
	}
	return true, nil
}

// SaveJSON writes JSON to a temporary file then renames it into place.
func SaveJSON(path string, value any, mode os.FileMode) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode %s: %w", filepath.Base(path), err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".gotrade-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return nil
}

// PruneReadIDs keeps the read-news ledger bounded.
func PruneReadIDs(read map[string]int64, keep int) map[string]int64 {
	if keep <= 0 || len(read) <= keep {
		return read
	}
	type entry struct {
		id string
		at int64
	}
	entries := make([]entry, 0, len(read))
	for id, at := range read {
		entries = append(entries, entry{id, at})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].at < entries[j].at })
	for _, e := range entries[:len(entries)-keep] {
		delete(read, e.id)
	}
	return read
}

// NowUnix is a small helper for read-ledger timestamps.
func NowUnix() int64 { return time.Now().Unix() }
