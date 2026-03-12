package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func main() {
	var watch bool
	var noRefresh bool
	var intervalSeconds int
	var dumpUI bool
	var dumpWidth int
	var dumpHeight int

	flag.BoolVar(&watch, "watch", false, "refresh the inventory automatically")
	flag.BoolVar(&noRefresh, "no-refresh", false, "skip the initial refresh and use the saved snapshot only")
	flag.IntVar(&intervalSeconds, "interval", 60, "watch refresh interval in seconds")
	flag.BoolVar(&dumpUI, "dump-ui", false, "render a static snapshot of the TUI to stdout")
	flag.IntVar(&dumpWidth, "dump-width", 160, "width for --dump-ui")
	flag.IntVar(&dumpHeight, "dump-height", 36, "height for --dump-ui")
	flag.Parse()

	if intervalSeconds <= 0 {
		fmt.Fprintln(os.Stderr, "interval must be greater than zero")
		os.Exit(1)
	}

	baseDir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve working directory: %v\n", err)
		os.Exit(1)
	}

	baseDir, err = filepath.Abs(baseDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to resolve project path: %v\n", err)
		os.Exit(1)
	}

	snapshot, err := loadSnapshotIfPresent(baseDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load snapshot: %v\n", err)
		os.Exit(1)
	}

	if dumpUI {
		if snapshot == nil && !noRefresh {
			if err := runCollector(baseDir); err != nil {
				fmt.Fprintf(os.Stderr, "failed to refresh inventory for dump: %v\n", err)
				os.Exit(1)
			}

			snapshot, err = loadSnapshotIfPresent(baseDir)
			if err != nil {
				fmt.Fprintf(os.Stderr, "failed to load snapshot after refresh: %v\n", err)
				os.Exit(1)
			}
		}

		model := newModel(baseDir, snapshot, modelOptions{
			watch:     false,
			noRefresh: true,
			interval:  time.Duration(intervalSeconds) * time.Second,
		})
		model.width = dumpWidth
		model.height = dumpHeight
		if snapshot != nil {
			model.status = fmt.Sprintf("Loaded snapshot from %s", snapshot.Meta.GeneratedAt)
		}
		fmt.Print(stripANSI(model.View()))
		return
	}

	model := newModel(baseDir, snapshot, modelOptions{
		watch:     watch,
		noRefresh: noRefresh,
		interval:  time.Duration(intervalSeconds) * time.Second,
	})

	program := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "package-footprint failed: %v\n", err)
		os.Exit(1)
	}
}

func runCollector(baseDir string) error {
	cmd := exec.Command(filepath.Join(baseDir, "collect.sh"), "--quiet")
	cmd.Dir = baseDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := string(output)
		if message == "" {
			return err
		}
		return fmt.Errorf("%s", message)
	}

	return nil
}

func loadSnapshotIfPresent(baseDir string) (*Snapshot, error) {
	loaded, err := loadSnapshot(baseDir)
	if err == nil {
		return &loaded, nil
	}

	if os.IsNotExist(err) {
		return nil, nil
	}

	return nil, err
}

func stripANSI(value string) string {
	return ansiPattern.ReplaceAllString(value, "")
}
