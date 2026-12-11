package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// isolate redirects dotloom's config directory and home to temp dirs so tests
// never touch the real user environment.
func isolate(t *testing.T) (configHome, home string) {
	t.Helper()
	configHome = t.TempDir()
	home = t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("HOME", home)
	t.Setenv(envHome, "")
	return configHome, home
}

func TestLoadMissingFileReturnsEmptySettings(t *testing.T) {
	isolate(t)

	s, err := Load()
	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	if s.Location != "" {
		t.Errorf("Location = %q, want empty", s.Location)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	configHome, _ := isolate(t)

	want := &Settings{Location: "/tmp/dotfiles"}
	if err := want.Save(); err != nil {
		t.Fatalf("Save: unexpected error: %v", err)
	}

	path := filepath.Join(configHome, appName, fileName)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("settings file not written to %s: %v", path, err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: unexpected error: %v", err)
	}
	if got.Location != want.Location {
		t.Errorf("Location = %q, want %q", got.Location, want.Location)
	}
}

func TestRepoDirPrecedence(t *testing.T) {
	_, home := isolate(t)

	// With nothing configured anywhere, the default applies.
	got, err := RepoDir("")
	if err != nil {
		t.Fatalf("RepoDir: unexpected error: %v", err)
	}
	if want := filepath.Join(home, "dotfiles"); got != want {
		t.Errorf("default RepoDir = %q, want %q", got, want)
	}

	// A saved location beats the default.
	if err := (&Settings{Location: filepath.Join(home, "saved")}).Save(); err != nil {
		t.Fatalf("Save: unexpected error: %v", err)
	}
	got, err = RepoDir("")
	if err != nil {
		t.Fatalf("RepoDir: unexpected error: %v", err)
	}
	if want := filepath.Join(home, "saved"); got != want {
		t.Errorf("saved RepoDir = %q, want %q", got, want)
	}

	// $DOTLOOM_HOME beats the saved location.
	t.Setenv(envHome, filepath.Join(home, "env"))
	got, err = RepoDir("")
	if err != nil {
		t.Fatalf("RepoDir: unexpected error: %v", err)
	}
	if want := filepath.Join(home, "env"); got != want {
		t.Errorf("env RepoDir = %q, want %q", got, want)
	}

	// The flag beats $DOTLOOM_HOME.
	got, err = RepoDir(filepath.Join(home, "flag"))
	if err != nil {
		t.Fatalf("RepoDir: unexpected error: %v", err)
	}
	if want := filepath.Join(home, "flag"); got != want {
		t.Errorf("flag RepoDir = %q, want %q", got, want)
	}
}

func TestRepoDirJoinsRelativeLocations(t *testing.T) {
	_, home := isolate(t)

	got, err := RepoDir("mydots")
	if err != nil {
		t.Fatalf("RepoDir: unexpected error: %v", err)
	}
	if want := filepath.Join(home, "mydots"); got != want {
		t.Errorf("relative RepoDir = %q, want %q", got, want)
	}
}
