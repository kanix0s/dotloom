package deployment

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRollbackOnPointerFailure(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	next := filepath.Join(repo, "next")
	current := filepath.Join(repo, "current")
	target := filepath.Join(dir, "config")
	for _, p := range []string{next, current} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	// Rename cannot replace the existing directory with a symlink.
	err := activate(repo, current, next, []change{{target, filepath.Join(current, key(target)), false, true}})
	if err == nil {
		t.Fatal("expected rename failure")
	}
	if _, err := os.Stat(filepath.Join(next, key(target)+".original")); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(target); err != nil || string(b) != "original" {
		t.Fatalf("rollback failed: %v", err)
	}
}

func TestRecoverInterruptedSwitch(t *testing.T) {
	for _, committed := range []bool{false, true} {
		state := t.TempDir()
		next := filepath.Join(state, "snapshot")
		target := filepath.Join(state, "config")
		tmp, err := os.MkdirTemp(state, ".dotloom-")
		if err != nil {
			t.Fatal(err)
		}
		check := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		check(os.Mkdir(next, 0700))
		check(os.WriteFile(filepath.Join(tmp, "old"), []byte("original"), 0600))
		check(os.Symlink("pending", filepath.Join(tmp, "witness")))
		check(os.Symlink("pending", target))
		tx := transaction{Next: next, Items: []item{{Target: target, Temp: tmp, Exists: true}}}
		check(tx.publish(state))
		if committed {
			check(os.Symlink(next, filepath.Join(state, "current")))
		}
		check(recoverTransaction(state))
		check(recoverTransaction(state))
		if committed {
			if dest, err := os.Readlink(target); err != nil || dest != "pending" {
				t.Fatal("lost committed link")
			}
		} else if b, err := os.ReadFile(target); err != nil || string(b) != "original" {
			t.Fatal("failed to undo interrupted replacement")
		}
		if _, err := os.Stat(tmp); !os.IsNotExist(err) {
			t.Fatal("staging directory retained")
		}
	}
}
