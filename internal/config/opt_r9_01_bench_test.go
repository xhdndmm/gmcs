package config

import (
	"encoding/json"
	"testing"
)

func BenchmarkOptR901_ConfigValidate(b *testing.B) {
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

func BenchmarkOptR901_StringListUnmarshal(b *testing.B) {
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
