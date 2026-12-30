//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecurityRound5DataStorageSNBTDepthLimit(t *testing.T) {
	deep := strings.Repeat("{a:", 80) + "1" + strings.Repeat("}", 80)
	if _, err := parseStorageSNBTValue(deep); err == nil {
		t.Fatal("expected parseStorageSNBTValue to reject nesting depth > 64")
	}
}

func TestSecurityRound5DatapackAndCodeOfConductRejectSymlinks(t *testing.T) {
	dir := t.TempDir()
	secret := filepath.Join(dir, "secret.txt")
	if err := os.WriteFile(secret, []byte("top-secret"), 0o600); err != nil {
		t.Fatalf("write secret: %v", err)
	}

	link := filepath.Join(dir, "en_us.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	if _, err := readDatapackFileLimited(link, &datapackReadBudget{}); err == nil {
		t.Fatal("expected readDatapackFileLimited to reject symlink")
	}

	store, err := loadCodeOfConductDir(dir)
	if err != nil {
		t.Fatalf("loadCodeOfConductDir: %v", err)
	}
	if _, ok := store.byLocale["en_us"]; ok {
		t.Fatal("expected loadCodeOfConductDir to ignore symlinked en_us.txt")
	}
}
