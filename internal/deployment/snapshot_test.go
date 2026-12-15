package deployment

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dotloom/internal/repository"
)

func fixture(t testing.TB, n int) (repository.Repo, string, map[string]string) {
	dir := t.TempDir()
	r := repository.Repo(dir)
	git := func(args ...string) string {
		out, err := r.Git(args...)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(out)
	}
	git("init", "-q")
	files := map[string]string{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("file %d", i)
		files[name] = name
		data := fmt.Sprintf("%01024d", i/2)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	git("update-index", "--chmod=+x", "file 1")
	return r, git("write-tree"), files
}

func TestReuseAndModes(t *testing.T) {
	r, hash, files := fixture(t, 4)
	state := t.TempDir()
	files["duplicate"] = "file 0"
	var previous os.FileInfo
	for range 2 {
		next := t.TempDir()
		if err := materialize(r, state, next, hash, files); err != nil {
			t.Fatal(err)
		}
		stat := func(name string) os.FileInfo {
			info, err := os.Stat(filepath.Join(next, key(name)))
			if err != nil {
				t.Fatal(err)
			}
			return info
		}
		a, b := stat("file 0"), stat("file 1")
		if a.Mode() != 0400 || b.Mode() != 0500 || a.Size() != 1024 || !os.SameFile(a, stat("duplicate")) {
			t.Fatal("incorrect blob sharing or permissions")
		}
		if previous != nil && !os.SameFile(a, previous) {
			t.Fatal("snapshot duplicated unchanged blob")
		}
		previous = a
	}
}

func BenchmarkSnapshot100(b *testing.B) {
	r, hash, files := fixture(b, 100)
	for _, cold := range []bool{true, false} {
		b.Run(fmt.Sprintf("cold=%v", cold), func(b *testing.B) {
			state := b.TempDir()
			if !cold {
				if err := materialize(r, state, b.TempDir(), hash, files); err != nil {
					b.Fatal(err)
				}
			}
			b.ResetTimer()
			for range b.N {
				b.StopTimer()
				if cold {
					state = b.TempDir()
				}
				next := b.TempDir()
				b.StartTimer()
				if err := materialize(r, state, next, hash, files); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
