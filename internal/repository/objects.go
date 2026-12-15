package repository

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
)

type Blob struct {
	ID   string
	Mode os.FileMode
}

func (r Repo) Tree(hash string) (map[string]Blob, error) {
	data, err := r.Git("ls-tree", "-rz", hash)
	if err != nil {
		return nil, err
	}
	tree := map[string]Blob{}
	for _, line := range strings.Split(data, "\x00") {
		meta, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		parts := strings.Fields(meta)
		if len(parts) != 3 {
			return nil, fmt.Errorf("invalid tree record %q", meta)
		}
		switch parts[0] {
		case "100644":
			tree[name] = Blob{parts[2], 0400}
		case "100755":
			tree[name] = Blob{parts[2], 0500}
		}
	}
	return tree, nil
}

// Supply all requests through Cmd.Stdin so Git can read and write concurrently.
func (r Repo) Blobs(blobs []Blob, consume func(Blob, io.Reader) error) error {
	if len(blobs) == 0 {
		return nil
	}
	var requests strings.Builder
	for _, b := range blobs {
		fmt.Fprintln(&requests, b.ID)
	}
	cmd := exec.Command("git", "--no-replace-objects", "cat-file", "--batch")
	cmd.Dir = string(r)
	cmd.Stdin = strings.NewReader(requests.String())
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	rd := bufio.NewReader(out)
	for _, b := range blobs {
		header, err := rd.ReadString('\n')
		if err != nil {
			return err
		}
		var id string
		var size int64
		if _, err := fmt.Sscanf(header, "%s blob %d", &id, &size); err != nil || id != b.ID || size < 0 {
			return fmt.Errorf("unexpected Git blob header %q", header)
		}
		stream := &io.LimitedReader{R: rd, N: size}
		if err := consume(b, stream); err != nil {
			return err
		}
		if end, err := rd.ReadByte(); err != nil || end != '\n' || stream.N != 0 {
			return io.ErrUnexpectedEOF
		}
	}
	return cmd.Wait()
}

func Flush(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
