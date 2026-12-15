package deployment

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dotloom/internal/repository"
)

type transaction struct {
	Next  string
	Items []item
}
type item struct {
	Target, Temp   string
	Exists, Delete bool
}

const journal = "transaction.json"

func (tx transaction) publish(state string) error {
	data, err := json.Marshal(tx)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(state, ".transaction-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(state, journal))
}

// macOS link(2) follows symlinks. Preserve the link itself, including
// dangling links that will resolve only after activation.
func preserve(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		dest, err := os.Readlink(from)
		if err != nil {
			return err
		}
		return os.Symlink(dest, to)
	}
	return os.Link(from, to)
}

func same(a, b string) bool {
	if dest, err := os.Readlink(a); err == nil {
		other, err := os.Readlink(b)
		return err == nil && dest == other
	}
	x, err := os.Lstat(a)
	if err != nil {
		return false
	}
	y, err := os.Lstat(b)
	return err == nil && os.SameFile(x, y)
}
func (tx transaction) cleanup() {
	for _, it := range tx.Items {
		os.RemoveAll(it.Temp)
	}
}

// The current pointer is the commit record. Witness links distinguish our
// replacements from files edited independently after a process interruption.
func recoverTransaction(state string) error {
	path := filepath.Join(state, journal)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var tx transaction
	if err := json.Unmarshal(data, &tx); err != nil {
		return err
	}
	if filepath.Dir(tx.Next) != state {
		return errors.New("invalid snapshot in journal")
	}
	active, err := os.Readlink(filepath.Join(state, "current"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		if info, e := os.Lstat(filepath.Join(state, "current")); e != nil || info.Mode()&os.ModeSymlink != 0 {
			return err
		}
	}
	for _, it := range tx.Items {
		if filepath.Dir(it.Temp) != filepath.Dir(it.Target) || !strings.HasPrefix(filepath.Base(it.Temp), ".dotloom-") {
			return errors.New("invalid staging directory in journal")
		}
		if active == tx.Next {
			continue
		}
		old := filepath.Join(it.Temp, "old")
		_, err := os.Lstat(it.Target)
		missing := errors.Is(err, os.ErrNotExist)
		if same(it.Target, old) || (!it.Exists && missing) {
			continue
		}
		if !(it.Delete && missing) && !same(it.Target, filepath.Join(it.Temp, "witness")) {
			return fmt.Errorf("cannot roll back modified target %s", it.Target)
		}
		if it.Exists {
			// Keep old available if the process stops during rollback.
			restore := filepath.Join(it.Temp, "restore")
			if !same(old, restore) {
				if err := preserve(old, restore); err != nil {
					return err
				}
			}
			err = os.Rename(restore, it.Target)
		} else {
			err = os.Remove(it.Target)
		}
		if err != nil {
			return err
		}
		if err := repository.Flush(filepath.Dir(it.Target)); err != nil {
			return err
		}
	}
	if err := repository.Flush(state); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	if err := repository.Flush(state); err != nil {
		return err
	}
	tx.cleanup()
	return nil
}

// Stage replacements beside their destinations so each rename stays on one
// filesystem. Keep the previous entry until the shared pointer has switched.
func activate(dir, current, next string, changes []change) (result error) {
	state := filepath.Dir(current)
	tx := transaction{Next: next}
	published := false
	defer func() {
		if published {
			result = errors.Join(result, recoverTransaction(state))
		} else {
			tx.cleanup()
		}
	}()
	for _, c := range changes {
		parent := filepath.Dir(c.target)
		// A parent symlink must never redirect a deployment into the repository.
		ancestor := parent
		for {
			resolved, err := filepath.EvalSymlinks(ancestor)
			if errors.Is(err, os.ErrNotExist) && ancestor != filepath.Dir(ancestor) {
				ancestor = filepath.Dir(ancestor)
				continue
			}
			if err != nil {
				return err
			}
			if inside, err := repository.Inside(dir, resolved); err != nil || inside {
				return fmt.Errorf("target inside repository: %s", c.target)
			}
			break
		}
		if c.remove {
			dest, err := os.Readlink(c.target)
			if err != nil || dest != c.link {
				return fmt.Errorf("managed target changed: %s", c.target)
			}
		} else {
			info, err := os.Lstat(c.target)
			if (c.exists && (err != nil || !info.Mode().IsRegular())) || (!c.exists && !errors.Is(err, os.ErrNotExist)) {
				return fmt.Errorf("target changed during deployment: %s", c.target)
			}
		}
		if err := os.MkdirAll(parent, 0700); err != nil {
			return err
		}
		tmp, err := os.MkdirTemp(parent, ".dotloom-")
		if err != nil {
			return err
		}
		saved := filepath.Join(tmp, "old")
		staged := filepath.Join(tmp, "new")
		tx.Items = append(tx.Items, item{Target: c.target, Temp: tmp, Exists: c.exists})
		if c.exists {
			if err := preserve(c.target, saved); err != nil {
				return err
			}
		}
		if c.remove {
			backup := c.link + ".original"
			if err := copyOriginal(backup, staged); errors.Is(err, os.ErrNotExist) {
				tx.Items[len(tx.Items)-1].Delete = true
			} else if err != nil {
				return err
			}
		} else {
			if c.exists {
				if err := backupOriginal(state, next, c.target, saved); err != nil {
					return err
				}
			}
			if err := os.Symlink(c.link, staged); err != nil {
				return err
			}
		}
		if !tx.Items[len(tx.Items)-1].Delete {
			if err := preserve(staged, filepath.Join(tmp, "witness")); err != nil {
				return err
			}
		}
		if err := repository.Flush(tmp); err != nil {
			return err
		}
		if err := repository.Flush(parent); err != nil {
			return err
		}
	}
	if err := repository.Flush(next); err != nil {
		return err
	}
	if err := tx.publish(state); err != nil {
		return err
	}
	published = true
	if err := repository.Flush(state); err != nil {
		return err
	}
	for _, it := range tx.Items {
		if it.Exists {
			if !same(it.Target, filepath.Join(it.Temp, "old")) {
				return fmt.Errorf("target changed: %s", it.Target)
			}
		} else if _, err := os.Lstat(it.Target); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("target appeared: %s", it.Target)
		}
		if it.Delete {
			if err := os.Remove(it.Target); err != nil {
				return err
			}
		} else if err := os.Rename(filepath.Join(it.Temp, "new"), it.Target); err != nil {
			return err
		}
		if err := repository.Flush(filepath.Dir(it.Target)); err != nil {
			return err
		}
	}
	pointer := next + ".link"
	if err := os.Symlink(next, pointer); err != nil {
		return err
	}
	defer os.Remove(pointer)
	return os.Rename(pointer, current)
}
