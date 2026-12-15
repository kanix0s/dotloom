package repository

import "testing"

func TestLock(t *testing.T) {
	dir := t.TempDir()
	f, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Lock(dir); err == nil {
		other.Close()
		t.Fatal("second lock succeeded")
	}
	f.Close()
	f, err = Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
}
