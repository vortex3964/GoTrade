package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindSourceRoot(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "update.sh"), []byte("#!/bin/sh\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmdDir := filepath.Join(root, "cmd", "gotrade")
	if err := os.MkdirAll(cmdDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cmdDir, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(root, "internal", "deep")
	if err := os.MkdirAll(nested, 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := findSourceRoot(nested)
	if err != nil {
		t.Fatal(err)
	}
	if got != root {
		t.Fatalf("got %q want %q", got, root)
	}
}

func TestReadInstallInfo(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOTRADE_CONFIG_DIR", root)
	dir := filepath.Join(root, "gotrade")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	data := []byte(`{"source_dir":"/src/GoTrade","bin_path":"/bin/GoTrade"}`)
	if err := os.WriteFile(filepath.Join(dir, "install.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := readInstallInfo()
	if err != nil {
		t.Fatal(err)
	}
	if info.SourceDir != "/src/GoTrade" || info.BinPath != "/bin/GoTrade" {
		t.Fatalf("unexpected info: %+v", info)
	}
}
