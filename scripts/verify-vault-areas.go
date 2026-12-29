package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const samplePath = "results/muestra.json"

func main() {
	repo := flag.String("repo", ".", "repository root")
	mapPath := flag.String("map", "", "area map path relative to the invocation directory (defaults to vault/meta/areas.toml under -repo)")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *mapPath == "" {
		*mapPath = filepath.Join(*repo, "vault", "meta", "areas.toml")
	}
	valid, err := verifyVaultAreas(*repo, *mapPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	if err != nil || !valid {
		os.Exit(1)
	}
}

func verifyVaultAreas(repo, mapPath string) (bool, error) {
	data, err := os.ReadFile(mapPath)
	if err != nil {
		return false, fmt.Errorf("read area map: %w", err)
	}
	var areaMap struct {
		Areas map[string][]string `toml:"areas"`
	}
	if err := toml.Unmarshal(data, &areaMap); err != nil {
		return false, fmt.Errorf("decode area map %q: %w", mapPath, err)
	}
	if areaMap.Areas == nil {
		return false, fmt.Errorf("area map %q is missing [areas]", mapPath)
	}

	git := exec.Command("git", "-C", repo, "ls-files", "-z")
	git.Stderr = os.Stderr
	output, err := git.Output()
	if err != nil {
		return false, fmt.Errorf("list tracked paths in %q: %w", repo, err)
	}
	paths := strings.Split(string(output), "\x00")
	slices.Sort(paths)

	type overlap struct {
		path  string
		areas []string
	}
	var unmapped []string
	var overlaps []overlap
	for _, path := range slices.Compact(paths) {
		if path == "" {
			continue
		}
		matches := matchingAreas(path, areaMap.Areas)
		switch {
		case len(matches) == 0:
			unmapped = append(unmapped, path)
		case len(matches) > 1:
			overlaps = append(overlaps, overlap{path: path, areas: matches})
		}
	}

	fmt.Printf("Unmapped tracked paths: %d\n", len(unmapped))
	for _, path := range unmapped {
		fmt.Printf("  %q\n", path)
	}
	fmt.Printf("Overlapping tracked paths: %d\n", len(overlaps))
	for _, match := range overlaps {
		fmt.Printf("  %q: %q\n", match.path, match.areas)
	}
	sampleAreas := matchingAreas(samplePath, areaMap.Areas)
	fmt.Printf("Generated sample %q: %d matching areas", samplePath, len(sampleAreas))
	if len(sampleAreas) > 0 {
		fmt.Printf(" %q", sampleAreas)
	}
	fmt.Println()

	return len(unmapped) == 0 && len(overlaps) == 0 && len(sampleAreas) == 0, nil
}

func matchingAreas(path string, areas map[string][]string) []string {
	var matches []string
	for area, rules := range areas {
		for _, rule := range rules {
			if path == rule || (strings.HasSuffix(rule, "/") && strings.HasPrefix(path, rule)) {
				matches = append(matches, area)
				break
			}
		}
	}
	slices.Sort(matches)
	return matches
}
