//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package oracle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLimitedBufferTruncatesAtLimit(t *testing.T) {
	b := &limitedBuffer{limit: 8}
	n, err := b.Write([]byte("12345"))
	if err != nil || n != 5 || b.truncated {
		t.Fatalf("first write unexpected: n=%d err=%v truncated=%v", n, err, b.truncated)
	}
	n, err = b.Write([]byte("67890"))
	if err != nil || n != 5 || !b.truncated {
		t.Fatalf("second write unexpected: n=%d err=%v truncated=%v", n, err, b.truncated)
	}
	if got := b.String(); got != "12345678" {
		t.Fatalf("buffer = %q, want %q", got, "12345678")
	}
}

func TestCollectJarsSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	realJar := filepath.Join(dir, "real.jar")
	if err := os.WriteFile(realJar, []byte("jar"), 0o644); err != nil {
		t.Fatalf("write real jar: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.jar")
	if err := os.WriteFile(outside, []byte("jar"), 0o644); err != nil {
		t.Fatalf("write outside jar: %v", err)
	}
	linkJar := filepath.Join(dir, "link.jar")
	if err := os.Symlink(outside, linkJar); err != nil {
		t.Skipf("symlink unsupported in environment: %v", err)
	}
	jars, err := collectJars(dir)
	if err != nil {
		t.Fatalf("collectJars: %v", err)
	}
	if len(jars) != 1 || jars[0] != realJar {
		t.Fatalf("collectJars = %v, want [%s]", jars, realJar)
	}
}
