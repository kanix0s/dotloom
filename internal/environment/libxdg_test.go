package environment

import (
	"errors"
	"path/filepath"
	"testing"
)

// staticEnv returns a lookupEnv backed by a fixed map, so tests never touch or
// mutate the real process environment.
func staticEnv(m map[string]string) lookupEnv {
	return func(key string) (string, bool) {
		v, ok := m[key]
		return v, ok
	}
}

func TestResolveXDGDefaults(t *testing.T) {
	home := "/home/tester"
	got, err := resolveXDG(staticEnv(nil), func() (string, error) { return home, nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := XDG{
		ConfigHome: filepath.Join(home, ".config"),
		CacheHome:  filepath.Join(home, ".cache"),
		DataHome:   filepath.Join(home, ".local/share"),
		StateHome:  filepath.Join(home, ".local/state"),
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestResolveXDGRespectsUserValues(t *testing.T) {
	env := map[string]string{
		"XDG_CONFIG_HOME": "/etc/xdg-user",
		"XDG_CACHE_HOME":  "/var/cache/user",
		"XDG_DATA_HOME":   "/srv/data",
		"XDG_STATE_HOME":  "/var/state",
	}
	// Home must be irrelevant when every variable is user-defined.
	got, err := resolveXDG(staticEnv(env), func() (string, error) {
		return "/should/not/be/used", nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := XDG{
		ConfigHome: "/etc/xdg-user",
		CacheHome:  "/var/cache/user",
		DataHome:   "/srv/data",
		StateHome:  "/var/state",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestResolveXDGRejectsRelativePath(t *testing.T) {
	env := map[string]string{"XDG_CONFIG_HOME": "relative/config"}
	_, err := resolveXDG(staticEnv(env), func() (string, error) { return "/home/tester", nil })
	if !errors.Is(err, ErrRelativePath) {
		t.Fatalf("expected ErrRelativePath, got %v", err)
	}
}

func TestResolveXDGEmptyValueUsesDefault(t *testing.T) {
	home := "/home/tester"
	env := map[string]string{"XDG_CACHE_HOME": ""}
	got, err := resolveXDG(staticEnv(env), func() (string, error) { return home, nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if want := filepath.Join(home, ".cache"); got.CacheHome != want {
		t.Errorf("CacheHome = %q, want %q", got.CacheHome, want)
	}
}

func TestResolveXDGHomeRequiredForDefault(t *testing.T) {
	_, err := resolveXDG(staticEnv(nil), func() (string, error) {
		return "", errors.New("$HOME is not defined")
	})
	if err == nil {
		t.Fatal("expected error when home is unavailable and a default is needed")
	}
}

func TestResolveXDGHomeNotNeededWhenAllSet(t *testing.T) {
	env := map[string]string{
		"XDG_CONFIG_HOME": "/a",
		"XDG_CACHE_HOME":  "/b",
		"XDG_DATA_HOME":   "/c",
		"XDG_STATE_HOME":  "/d",
	}
	got, err := resolveXDG(staticEnv(env), func() (string, error) {
		t.Error("homeDir should not be consulted when all XDG vars are set")
		return "", errors.New("unexpected home lookup")
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := XDG{ConfigHome: "/a", CacheHome: "/b", DataHome: "/c", StateHome: "/d"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}
