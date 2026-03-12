package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Snapshot struct {
	Meta     SnapshotMeta     `json:"meta"`
	Managers []ManagerSummary `json:"managers"`
	Packages []PackageEntry   `json:"packages"`
}

type SnapshotMeta struct {
	GeneratedAt    string `json:"generated_at"`
	Host           string `json:"host"`
	OS             string `json:"os"`
	RefreshSeconds string `json:"refresh_seconds"`
}

type ManagerSummary struct {
	Manager      string `json:"manager"`
	DisplayName  string `json:"display_name"`
	PackageCount int    `json:"package_count"`
	InstallKB    int64  `json:"install_kb"`
	CacheKB      int64  `json:"cache_kb"`
	InstallRoots string `json:"install_roots"`
	CacheRoots   string `json:"cache_roots"`
	BinRoots     string `json:"bin_roots"`
	Notes        string `json:"notes"`
}

type PackageEntry struct {
	Manager     string `json:"manager"`
	DisplayName string `json:"display_name"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	SizeKB      int64  `json:"size_kb"`
	Path        string `json:"path"`
	Notes       string `json:"notes"`
}

func loadSnapshot(baseDir string) (Snapshot, error) {
	snapshotFile := filepath.Join(baseDir, "output", "snapshot.json")
	raw, err := os.ReadFile(snapshotFile)
	if err != nil {
		return Snapshot{}, err
	}

	var snapshot Snapshot
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("parse snapshot: %w", err)
	}

	return snapshot, nil
}

func humanKB(kb int64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	size := float64(kb * 1024)
	unit := 0

	for size >= 1024 && unit < len(units)-1 {
		size /= 1024
		unit++
	}

	if unit == 0 {
		return fmt.Sprintf("%.0f %s", size, units[unit])
	}

	if size >= 10 {
		return fmt.Sprintf("%.1f %s", size, units[unit])
	}

	return fmt.Sprintf("%.2f %s", size, units[unit])
}

func splitRoots(value string) []string {
	if value == "" || value == "none" {
		return nil
	}

	parts := strings.Split(value, " | ")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" || part == "none" {
			continue
		}
		out = append(out, part)
	}

	return out
}

func clamp(value, minimum, maximum int) int {
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

func truncateText(value string, width int) string {
	if width <= 0 {
		return ""
	}

	runes := []rune(value)
	if len(runes) <= width {
		return value
	}

	if width <= 3 {
		return string(runes[:width])
	}

	return string(runes[:width-3]) + "..."
}

func wrapExact(value string, width int) []string {
	if width <= 0 {
		return nil
	}

	lines := strings.Split(value, "\n")
	out := make([]string, 0, len(lines))

	for _, line := range lines {
		runes := []rune(line)
		if len(runes) == 0 {
			out = append(out, "")
			continue
		}

		for len(runes) > width {
			out = append(out, string(runes[:width]))
			runes = runes[width:]
		}

		out = append(out, string(runes))
	}

	return out
}
