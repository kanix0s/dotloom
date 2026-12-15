package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"dotloom/internal/manifest"
	"dotloom/internal/repository"
)

func TestSyncAndApply(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "repo")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(buildRepo(dir))
	check(createFiles(dir))
	r := repository.Repo(dir)
	git := func(args ...string) string { t.Helper(); s, err := r.Git(args...); check(err); return s }
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.org")
	git("config", "commit.gpgsign", "false")
	write := func(p, s string) { check(os.WriteFile(p, []byte(s), 0600)) }
	read := func(p string) string { b, err := os.ReadFile(p); check(err); return string(b) }
	target := filepath.Join(base, "a")
	src := filepath.Join(dir, "config")
	write(target, "original")
	write(src, "first")
	write(filepath.Join(dir, "other"), "unrelated")
	git("add", "other")
	cfg := &manifest.Config{Package: map[string]manifest.Package{"test": {Files: []manifest.File{{Source: "config", Target: target}}}}}
	check(manifest.SavePackages(dir, cfg))
	if _, err := applyRepo(dir); err == nil {
		t.Fatal("applied without a pin")
	}
	first, err := syncRepo(dir)
	check(err)
	if git("diff", "--cached", "--name-only") != "other\n" {
		t.Fatal("lost unrelated staged change")
	}
	same, err := syncRepo(dir)
	check(err)
	h, err := manifest.LoadHistory(dir)
	check(err)
	if same != first || len(h.Deployments) != 1 || h.Deployments[0].Commit != first {
		t.Fatal(h)
	}
	if read(target) != "original" {
		t.Fatal("sync deployed a file")
	}
	// Move HEAD past the pin, then change the working manifest too.
	write(src, "unpin")
	git("commit", "--only", "-m", "manual edit", "--", "config")
	check(manifest.SavePackages(dir, &manifest.Config{}))
	applied, err := applyRepo(dir)
	check(err)
	if applied != first || read(target) != "first" || read(src) != "unpin" {
		t.Fatal("apply did not use the pin")
	}
	check(manifest.SavePackages(dir, cfg))
	write(src, "second")
	if read(target) != "first" {
		t.Fatal("working tree edit leaked")
	}
	second, err := syncRepo(dir)
	check(err)
	if read(target) != "first" {
		t.Fatal("sync switched active snapshot")
	}
	_, err = applyRepo(dir)
	check(err)
	_, err = applyRepo(dir)
	check(err)
	if first == second || read(target) != "second" {
		t.Fatal("failed to update")
	}
	// Preflight must refuse a non-directory parent.
	extra := filepath.Join(base, "b")
	write(extra, "untouched")
	blocked := filepath.Join(base, "c")
	write(blocked, "file")
	cfg.Package["more"] = manifest.Package{Files: []manifest.File{{Source: "config", Target: extra}, {Source: "config", Target: filepath.Join(blocked, "child")}}}
	check(manifest.SavePackages(dir, cfg))
	write(src, "third")
	third, err := syncRepo(dir)
	check(err)
	if _, err := applyRepo(dir); err == nil {
		t.Fatal("expected failure")
	}
	h, err = manifest.LoadHistory(dir)
	check(err)
	if read(extra) != "untouched" || read(target) != "second" || h.Deployments[len(h.Deployments)-1].Commit != third {
		t.Fatal("deployment changed on failure")
	}
	check(os.Remove(blocked))
	applied, err = applyRepo(dir)
	check(err)
	if applied != third || read(target) != "third" || read(extra) != "third" {
		t.Fatal("retry did not deploy pending pin")
	}
	check(manifest.SavePackages(dir, &manifest.Config{}))
	git("rm", "config")
	_, err = syncRepo(dir)
	check(err)
	if read(target) != "third" {
		t.Fatal("sync removed a link")
	}
	_, err = applyRepo(dir)
	check(err)
	if read(target) != "original" || read(extra) != "untouched" || git("ls-tree", "HEAD", "--", "config") != "" {
		t.Fatal("removal failed")
	}
}
