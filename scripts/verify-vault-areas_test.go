package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVerifyVaultAreas(t *testing.T) {
	repo := t.TempDir()
	for _, path := range []string{"cmd/evaluator/main.go", "results/.gitkeep"} {
		path = filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-f", "--", "cmd/evaluator/main.go", "results/.gitkeep"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	invocationDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		areaMap string
		want    string
		valid   bool
	}{
		{
			name: "valid",
			areaMap: `[areas]
interfaces = ["cmd/", "cmd/evaluator/main.go"]
conocimiento = ["results/.gitkeep"]
`,
			want: `Unmapped tracked paths: 0
Overlapping tracked paths: 0
Generated sample "results/muestra.json": 0 matching areas
`,
			valid: true,
		},
		{
			name: "invalid",
			areaMap: `[areas]
interfaces = ["cmd/"]
conocimiento = ["cmd/", "results/muestra.json"]
`,
			want: `Unmapped tracked paths: 1
  "results/.gitkeep"
Overlapping tracked paths: 1
  "cmd/evaluator/main.go": ["conocimiento" "interfaces"]
Generated sample "results/muestra.json": 1 matching areas ["conocimiento"]
`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapPath := filepath.Join(t.TempDir(), "areas.toml")
			if err := os.WriteFile(mapPath, []byte(tc.areaMap), 0o644); err != nil {
				t.Fatal(err)
			}
			relativeMap, err := filepath.Rel(invocationDir, mapPath)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("go", "run", "./verify-vault-areas.go", "-repo", repo, "-map", relativeMap)
			cmd.Dir = invocationDir
			output, err := cmd.Output()
			if (err == nil) != tc.valid || string(output) != tc.want {
				t.Fatalf("go run returned %v and stdout:\n%s\nwant success=%t and stdout:\n%s", err, output, tc.valid, tc.want)
			}
		})
	}
}
