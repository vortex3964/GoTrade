package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

type installInfo struct {
	SourceDir string `json:"source_dir"`
	BinPath   string `json:"bin_path"`
}

// runUpgrade updates the checkout from its upstream and rebuilds the binary.
// It is intentionally a command-line-only path so it can safely replace the
// installed executable on platforms that allow atomic rename while running.
func runUpgrade(args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Println("Usage: GoTrade upgrade")
		fmt.Println()
		fmt.Println("Fetches origin, fast-forwards when possible, rebuilds, and replaces")
		fmt.Println("the installed GoTrade binary. Requires a clean Git checkout.")
		return 0
	}
	if len(args) > 0 {
		fmt.Fprintln(os.Stderr, "Usage: GoTrade upgrade")
		return 2
	}

	source, bin, script, err := resolveUpgradePaths()
	if err != nil {
		fmt.Fprintf(os.Stderr, "GoTrade upgrade: %v\n", err)
		fmt.Fprintln(os.Stderr, "Run this from a Git checkout of GoTrade, or set GOTRADE_SOURCE_DIR.")
		return 1
	}

	fmt.Println("GoTrade upgrade")
	fmt.Printf("  source: %s\n", source)
	fmt.Printf("  binary: %s\n\n", bin)

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		shell, err := exec.LookPath("powershell.exe")
		if err != nil {
			shell, err = exec.LookPath("pwsh.exe")
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "PowerShell is required to run the Windows updater.")
			return 1
		}
		cmd = exec.Command(shell,
			"-NoProfile",
			"-ExecutionPolicy", "Bypass",
			"-File", script,
			"-SourceRoot", source,
			"-BinPath", bin,
			"-CurrentPID", strconv.Itoa(os.Getpid()),
		)
	} else {
		cmd = exec.Command("bash", script, "--source", source, "--bin", bin)
	}
	cmd.Dir = source
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "GoTrade upgrade: %v\n", err)
		return 1
	}
	return 0
}

func resolveUpgradePaths() (source, bin, script string, err error) {
	info, _ := readInstallInfo()
	candidates := []string{
		os.Getenv("GOTRADE_SOURCE_DIR"),
		info.SourceDir,
	}
	if wd, e := os.Getwd(); e == nil {
		candidates = append(candidates, wd)
	}
	if exe, e := os.Executable(); e == nil {
		if resolved, e2 := filepath.EvalSymlinks(exe); e2 == nil {
			exe = resolved
		}
		if e2, e3 := findSourceRoot(filepath.Dir(exe)); e3 == nil {
			candidates = append(candidates, e2)
		}
	}
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		if found, e := findSourceRoot(candidate); e == nil {
			source = found
			break
		}
	}
	if source == "" {
		return "", "", "", errors.New("could not locate a GoTrade source checkout")
	}

	if exe, e := os.Executable(); e == nil {
		if resolved, e2 := filepath.EvalSymlinks(exe); e2 == nil {
			exe = resolved
		}
		bin = exe
	}
	if bin == "" {
		bin = strings.TrimSpace(info.BinPath)
	}
	if bin == "" {
		return "", "", "", errors.New("could not determine the installed GoTrade binary")
	}

	script = strings.TrimSpace(os.Getenv("GOTRADE_UPDATE_SCRIPT"))
	if script == "" {
		name := "update.sh"
		if runtime.GOOS == "windows" {
			name = "update.ps1"
		}
		script = filepath.Join(source, name)
	}
	if info, e := os.Stat(script); e != nil || info.IsDir() {
		return "", "", "", fmt.Errorf("updater script not found: %s", script)
	}
	return source, bin, script, nil
}

func readInstallInfo() (installInfo, error) {
	var info installInfo
	root, err := os.UserConfigDir()
	if err != nil {
		return info, err
	}
	if override := strings.TrimSpace(os.Getenv("GOTRADE_CONFIG_DIR")); override != "" {
		root = override
	}
	data, err := os.ReadFile(filepath.Join(root, "gotrade", "install.json"))
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, err
	}
	return info, nil
}

func findSourceRoot(start string) (string, error) {
	path, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for i := 0; i < 6; i++ {
		if fileExists(filepath.Join(path, "go.mod")) &&
			fileExists(filepath.Join(path, "cmd", "gotrade", "main.go")) &&
			(fileExists(filepath.Join(path, "update.sh")) || fileExists(filepath.Join(path, "update.ps1"))) {
			return path, nil
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return "", errors.New("no GoTrade source checkout found")
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
