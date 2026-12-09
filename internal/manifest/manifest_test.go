package manifest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSaveLoadPackagesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := &Config{
		Package: map[string]Package{
			"git": {Files: []File{
				{Source: ".gitconfig", Target: ".gitconfig"},
				{Source: ".gitignore", Target: ".gitignore"},
			}},
			"zsh": {Files: []File{{Source: ".zshrc", Target: ".zshrc"}}},
		},
	}

	if err := SavePackages(dir, want); err != nil {
		t.Fatalf("SavePackages: %v", err)
	}
	got, err := LoadPackages(dir)
	if err != nil {
		t.Fatalf("LoadPackages: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestSavePackagesRendersKeyedLayout(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{
		Package: map[string]Package{
			"zsh": {Files: []File{{Source: ".zshrc", Target: ".zshrc"}}},
		},
	}
	if err := SavePackages(dir, cfg); err != nil {
		t.Fatalf("SavePackages: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "dotfiles.toml"))
	if err != nil {
		t.Fatalf("manifest not written to dotfiles.toml: %v", err)
	}
	for _, want := range []string{
		"[package.zsh]",
		"[[package.zsh.file]]",
		"source = ",
		"target = ",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("package manifest missing %q; got:\n%s", want, data)
		}
	}
	// Deployment data belongs in commit_history.toml, not here.
	if strings.Contains(string(data), "deployment") || strings.Contains(string(data), "version") {
		t.Errorf("package manifest leaked deployment data:\n%s", data)
	}
}

// A manifest seeded by init has an empty [package] section. Load must hand
// back an assignable map, not nil, or every consumer's first
// cfg.Package[name] = ... panics.
func TestLoadPackagesEmptySection(t *testing.T) {
	dir := t.TempDir()
	if err := SavePackages(dir, &Config{Package: map[string]Package{}}); err != nil {
		t.Fatalf("SavePackages: %v", err)
	}
	got, err := LoadPackages(dir)
	if err != nil {
		t.Fatalf("LoadPackages: %v", err)
	}
	if got.Package == nil {
		t.Error("Package map is nil after loading an empty [package] section")
	}
}

func TestLoadPackagesMissing(t *testing.T) {
	if _, err := LoadPackages(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("LoadPackages on missing manifest: got %v, want fs.ErrNotExist", err)
	}
}

func TestLoadPackagesRejectsInvalidTOML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "dotfiles.toml"), []byte("\x00garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPackages(dir); err == nil {
		t.Error("LoadPackages accepted invalid TOML")
	}
}

func TestSaveLoadHistoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := &History{
		Deployments: []Deployment{
			{Version: 1, Commit: "aaa111"},
			{Version: 2, Commit: "bbb222"},
		},
	}

	if err := SaveHistory(dir, want); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}
	got, err := LoadHistory(dir)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip mismatch:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestSaveHistoryRendersAppendLogLayout(t *testing.T) {
	dir := t.TempDir()
	h := &History{Deployments: []Deployment{
		{Version: 1, Commit: "aaa111"},
		{Version: 2, Commit: "bbb222"},
	}}
	if err := SaveHistory(dir, h); err != nil {
		t.Fatalf("SaveHistory: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, "commit_history.toml"))
	if err != nil {
		t.Fatalf("history not written to commit_history.toml: %v", err)
	}
	for _, want := range []string{
		"[[deployment]]",
		"version = 1",
		"commit = 'aaa111'",
		"version = 2",
		"commit = 'bbb222'",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("history missing %q; got:\n%s", want, data)
		}
	}
}

func TestLoadHistoryMissing(t *testing.T) {
	if _, err := LoadHistory(t.TempDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("LoadHistory on missing history: got %v, want fs.ErrNotExist", err)
	}
}
