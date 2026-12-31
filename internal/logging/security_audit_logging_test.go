package logging

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSecurityRotatingWriterPermissionsAndSymlink(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.log")
	w, err := NewRotatingWriter(path, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("hello\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			t.Fatalf("log file mode %o is too permissive (expected 0600 or stricter)", perm)
		}

		target := filepath.Join(dir, "target.log")
		if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "symlink.log")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, err := NewRotatingWriter(link, 1024); err == nil {
			t.Fatal("expected NewRotatingWriter to reject symlink")
		}
	}
}

func TestSecurityRotatingWriterOverflowCheck(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "overflow.log")
	w, err := NewRotatingWriter(path, math.MaxInt64)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	// Simulate w.size near math.MaxInt64 where w.size+int64(len(p)) would wrap negative.
	w.mu.Lock()
	w.size = math.MaxInt64 - 2
	w.mu.Unlock()

	if _, err := w.Write([]byte("12345")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("expected rotation without signed int64 overflow: %v", err)
	}
}
