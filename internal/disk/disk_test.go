package disk

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReadsWholeFilesWhileOthersWrite(t *testing.T) {
	const size, rounds = 20_000, 60
	path := filepath.Join(t.TempDir(), "new folder", "profile.yaml")
	if err := Write(path, []byte(strings.Repeat("z", size))); err != nil {
		t.Fatal(err)
	}
	var all sync.WaitGroup
	for _, letter := range []string{"a", "b", "c"} {
		all.Go(func() {
			for range rounds {
				if err := Write(path, []byte(strings.Repeat(letter, size))); err != nil {
					t.Error(err)
				}
			}
		})
		all.Go(func() {
			for range rounds {
				b, err := Read(path)
				if err != nil || len(b) != size || strings.Trim(string(b), string(b[:1])) != "" {
					t.Errorf("read %d bytes that don't belong together: %v", len(b), err)
				}
			}
		})
	}
	all.Wait()
	if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
		t.Errorf("left behind: %v, %v", files, err)
	}
}

func TestWaitsForAnotherProgram(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.yaml")
	if err := Write(path, []byte("old")); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, func() { _ = reader.Close() })
	if err := Write(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, err := Read(path); err != nil || string(b) != "new" {
		t.Errorf("got %q, %v", b, err)
	}
}

func TestMissingFileIsNoProblem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "career.yaml")
	if b, err := Read(path); b != nil || err != nil {
		t.Errorf("got %q, %v", b, err)
	}
	if err := Remove(path); err != nil {
		t.Error(err)
	}
}
