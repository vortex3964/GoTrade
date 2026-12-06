package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	state := State{
		Watchlist: []string{"NVDA", "AAPL"},
		Active:    "NVDA",
		Compare:   "MSFT",
		ReadNews:  map[string]int64{"123": 456},
	}
	if err := SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, exists, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !exists {
		t.Fatal("expected state to exist")
	}
	if loaded.Active != "NVDA" || loaded.Compare != "MSFT" {
		t.Fatalf("unexpected state: %+v", loaded)
	}
	if len(loaded.Watchlist) != 2 || loaded.Watchlist[1] != "AAPL" {
		t.Fatalf("unexpected watchlist: %+v", loaded.Watchlist)
	}
	if loaded.ReadNews["123"] != 456 {
		t.Fatalf("unexpected read ledger: %+v", loaded.ReadNews)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("state file is too permissive: %v", info.Mode().Perm())
	}
}

func TestMissingStateUsesDefaults(t *testing.T) {
	state, exists, err := LoadState(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		t.Fatal("did not expect state to exist")
	}
	if len(state.Watchlist) == 0 {
		t.Fatal("expected default watchlist")
	}
	if state.ReadNews == nil {
		t.Fatal("expected read map")
	}
}

func TestPruneReadIDs(t *testing.T) {
	read := map[string]int64{}
	for i := int64(0); i < 10; i++ {
		read[string(rune('a'+i))] = i
	}
	PruneReadIDs(read, 4)
	if len(read) != 4 {
		t.Fatalf("len = %d", len(read))
	}
	for i := int64(0); i < 6; i++ {
		key := string(rune('a' + i))
		if _, ok := read[key]; ok {
			t.Fatalf("old key %q was not pruned", key)
		}
	}
}
