package deployment

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"dotloom/internal/repository"
)

// Include permissions in the key because hard links share their inode's mode.
func materialize(r repository.Repo, state, next, hash string, files map[string]string) error {
	tree, err := r.Tree(hash)
	if err != nil {
		return err
	}
	cache := filepath.Join(state, "objects")
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	objects := map[repository.Blob]string{}
	var missing []repository.Blob
	for _, src := range files {
		b, ok := tree[src]
		if !ok {
			return fmt.Errorf("expected committed regular file %q", src)
		}
		if _, ok := objects[b]; ok {
			continue
		}
		path := filepath.Join(cache, fmt.Sprintf("%s-%o", b.ID, b.Mode))
		objects[b] = path
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			missing = append(missing, b)
		} else if err != nil {
			return err
		} else if info.Mode() != b.Mode {
			return fmt.Errorf("unexpected object mode at %s", path)
		}
	}
	err = r.Blobs(missing, func(b repository.Blob, src io.Reader) error {
		tmp, err := os.CreateTemp(cache, ".blob-")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		defer tmp.Close()
		if _, err := io.Copy(tmp, src); err != nil {
			return err
		}
		if lr, ok := src.(*io.LimitedReader); ok && lr.N != 0 {
			return io.ErrUnexpectedEOF
		}
		if err := tmp.Chmod(b.Mode); err != nil {
			return err
		}
		if err := tmp.Sync(); err != nil {
			return err
		}
		if err := tmp.Close(); err != nil {
			return err
		}
		return os.Rename(tmp.Name(), objects[b])
	})
	if err != nil {
		return err
	}
	for target, src := range files {
		if err := os.Link(objects[tree[src]], filepath.Join(next, key(target))); err != nil {
			return err
		}
	}
	return repository.Flush(cache)
}
