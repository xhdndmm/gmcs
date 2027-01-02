//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSanitizeCommentLine(t *testing.T) {
	got := sanitizeCommentLine("1.21.11\npackage evil\r\n//\x00x")
	if strings.ContainsAny(got, "\r\n\x00") {
		t.Fatalf("expected control chars removed, got %q", got)
	}
	if !strings.HasPrefix(got, "1.21.11 ") {
		t.Fatalf("unexpected sanitized string: %q", got)
	}
}

func TestIsSafeZipEntryPath(t *testing.T) {
	valid := []string{
		"data/minecraft/recipe/stick.json",
		"data/minecraft/enchantment/sharpness.json",
		"assets/minecraft/lang/en_us.json",
	}
	for _, p := range valid {
		if !isSafeZipEntryPath(p) {
			t.Errorf("expected safe path %q to be accepted", p)
		}
	}
	invalid := []string{
		"",
		"/etc/passwd",
		"data/../evil.json",
		"../secret.json",
		`data\minecraft\evil.json`,
		"C:/Windows/win.ini",
		"data/minecraft/a\x00b.json",
	}
	for _, p := range invalid {
		if isSafeZipEntryPath(p) {
			t.Errorf("expected unsafe path %q to be rejected", p)
		}
	}
}

func TestReadReaderLimited(t *testing.T) {
	data, err := readReaderLimited(strings.NewReader("hello"), 5, "test")
	if err != nil || string(data) != "hello" {
		t.Fatalf("expected ok read, got %q err=%v", string(data), err)
	}
	if _, err := readReaderLimited(strings.NewReader("hello!"), 5, "test"); err == nil {
		t.Fatal("expected error when reader exceeds limit")
	}
	if _, err := readReaderLimited(strings.NewReader("a"), -1, "test"); err == nil {
		t.Fatal("expected error on negative limit")
	}
}

func TestReadFileLimited(t *testing.T) {
	if _, err := readFileLimited("bad\x00path", 10); err == nil {
		t.Fatal("expected error for null byte path")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(p, []byte("abcdef"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readFileLimited(p, 10)
	if err != nil || string(got) != "abcdef" {
		t.Fatalf("unexpected read result: %q err=%v", string(got), err)
	}
	if _, err := readFileLimited(p, 4); err == nil {
		t.Fatal("expected error when file exceeds limit")
	}
}

func TestReadZipFileRejectsUnsafeAndSymlink(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	hdr := &zip.FileHeader{Name: "data/minecraft/tags/item/../evil.json", Method: zip.Deflate}
	w, err := zw.CreateHeader(hdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{"values":[]}`))

	symHdr := &zip.FileHeader{Name: "data/minecraft/tags/item/sym.json", Method: zip.Deflate}
	symHdr.SetMode(os.ModeSymlink | 0o777)
	sw, err := zw.CreateHeader(symHdr)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sw.Write([]byte("/etc/passwd"))

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if _, err := readZipFile(f); err == nil {
			t.Errorf("expected readZipFile to reject %q", f.Name)
		}
	}
}

func TestTagResolverDepthCap(t *testing.T) {
	raw := make(map[string]rawTag)
	const n = maxTagResolveDepth + 5
	for i := 0; i < n; i++ {
		name := "minecraft:t" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		if i+1 < n {
			next := "minecraft:t" + string(rune('a'+(i+1)%26)) + string(rune('0'+(i+1)/26))
			raw[name] = rawTag{values: []rawValue{{id: "#" + next, required: true}}}
		} else {
			raw[name] = rawTag{values: []rawValue{{id: "minecraft:stone", required: true}}}
		}
	}
	r := &tagResolver{
		registryName: "minecraft:block",
		raw:          raw,
		index:        map[string]int32{"minecraft:stone": 1},
		memo:         make(map[string][]int32),
		visiting:     make(map[string]bool),
	}
	if _, err := r.resolve("minecraft:ta0"); err == nil {
		t.Fatal("expected recursion depth error for deeply nested tags")
	}
}

func TestLoadEnchantmentsRejectsOverflowCost(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("data/minecraft/enchantment/bad.json")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte(`{
		"max_level": 1,
		"weight": 1,
		"anvil_cost": 1,
		"min_cost": {"base": 1e300, "per_level_above_first": 0},
		"max_cost": {"base": 1, "per_level_above_first": 0},
		"supported_items": "minecraft:iron_sword"
	}`))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loadEnchantments(zr, []string{"minecraft:bad"}); err == nil {
		t.Fatal("expected error for overflowing enchantment cost")
	}
}

func TestWriteRecipesRejectsNonFiniteExperience(t *testing.T) {
	tables := &recipeTables{
		cooking: []resolvedCookingRecipe{
			{name: "minecraft:test", experience: math.NaN(), cookTime: 200, ingredient: resolvedIngredient{1}},
		},
	}
	if err := writeRecipes(t.TempDir(), "1.21.11", tables); err == nil {
		t.Fatal("expected error for NaN recipe experience")
	}
	tables.cooking[0].experience = math.Inf(1)
	if err := writeRecipes(t.TempDir(), "1.21.11", tables); err == nil {
		t.Fatal("expected error for Inf recipe experience")
	}
}

func TestWriteItemComponentsRejectsNonFiniteFloat(t *testing.T) {
	foods := map[string]foodValue{
		"minecraft:bad": {Nutrition: 1, Saturation: float32(math.NaN())},
	}
	err := writeItemComponents(
		t.TempDir(), "1.21.11",
		foods, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil,
	)
	if err == nil {
		t.Fatal("expected error for NaN food saturation")
	}
}

func TestStateShapeCakeBitesBounds(t *testing.T) {
	if _, err := stateShape("minecraft:cake", "minecraft:cake", map[string]string{"bites": "-1"}); err == nil {
		t.Fatal("expected error for negative cake bites")
	}
	if _, err := stateShape("minecraft:cake", "minecraft:cake", map[string]string{"bites": "7"}); err == nil {
		t.Fatal("expected error for cake bites > 6")
	}
	if boxes, err := stateShape("minecraft:cake", "minecraft:cake", map[string]string{"bites": "3"}); err != nil || len(boxes) != 1 {
		t.Fatalf("expected valid cake box, got %v err=%v", boxes, err)
	}
}

func TestLoadBlockLightGzip(t *testing.T) {
	dir := t.TempDir()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	_, _ = gw.Write([]byte("0 0 0\n1 15 0\n"))
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "light.txt.gz")
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	states, err := loadBlockLight(p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(states) != 2 || states[1].emission != 15 {
		t.Fatalf("unexpected light states: %+v", states)
	}
}

func TestWriteBlockFlagsSanitizesVersionComment(t *testing.T) {
	dir := t.TempDir()
	if err := writeBlockFlags(dir, "1.21.11\nvar injected = 1"); err != nil {
		t.Fatalf("writeBlockFlags failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "block_flags_generated.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "\nvar injected = 1") {
		t.Fatal("version newline escaped comment line")
	}
}
