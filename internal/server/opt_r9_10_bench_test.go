//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"
)

func BenchmarkOptR910_FormatUUIDDashed(b *testing.B) {
	u := [16]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = formatUUIDDashed(u)
	}
}

func BenchmarkOptR910_ParseUndashedUUID(b *testing.B) {
	const raw = "12345678-9abc-def0-1122-334455667788"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseUndashedUUID(raw)
	}
}

func BenchmarkOptR910_NormalizeIP(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = normalizeIP("127.0.0.1")
	}
}

func BenchmarkOptR910_ValidateStrictJSON(b *testing.B) {
	payload := []byte(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":"strict ok"},"nested":{"a":1,"b":2,"c":3,"d":4}}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := ValidateStrictJSON(payload); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR910_CodeOfConductSelect(b *testing.B) {
	store := codeOfConductStore{
		byLocale: map[string]string{
			"fr_fr": "regles",
			"de_de": "regeln",
			"ja_jp": "rule",
			"zh_cn": "规则",
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = store.Select("es_es")
	}
}

func BenchmarkOptR910_MSMPOpenRPCSchema(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = msmpOpenRPCSchema()
	}
}

func BenchmarkOptR910_MSMPDecodeBoolParam(b *testing.B) {
	params := json.RawMessage(`[true]`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseMSMPBoolParam(params, "use")
	}
}

func BenchmarkOptR910_ResourcePackDisconnectCached(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = encodeConfigurationDisconnectTranslatable(requiredResourcePackDisconnectKey)
	}
}
