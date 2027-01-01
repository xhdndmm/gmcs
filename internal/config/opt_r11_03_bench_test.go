package config

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func BenchmarkOptR1103_ConfigValidate(b *testing.B) {
	cfg := Default()
	cfg.ServerLinks = []ServerLink{
		{Type: "bug_report", URL: "https://example.com/bugs"},
		{Label: "Community", URL: "https://example.com/community"},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := cfg.Validate(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1103_ConfigValidateInvalid(b *testing.B) {
	cfg := Default()
	cfg.ListenAddress = ""
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := cfg.Validate(); err == nil {
			b.Fatal("expected error")
		}
	}
}

func BenchmarkOptR1103_StringListUnmarshal(b *testing.B) {
	nullData := []byte("null")
	singleData := []byte(`"Alice"`)
	arrayData := []byte(`["Alice","Bob","Charlie"]`)
	var list StringList
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := json.Unmarshal(nullData, &list); err != nil {
			b.Fatal(err)
		}
		if err := json.Unmarshal(singleData, &list); err != nil {
			b.Fatal(err)
		}
		if err := json.Unmarshal(arrayData, &list); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1103_Load(b *testing.B) {
	path := filepath.Join(b.TempDir(), "config.json")
	cfg := Default()
	if err := Save(path, cfg); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Load(path); err != nil {
			b.Fatal(err)
		}
	}
}
