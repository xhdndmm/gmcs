//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"
)

func BenchmarkR1809LowerTrimASCII(b *testing.B) {
	samples := []string{"steve", "Alex", "  Notch_123  ", "192.168.1.1"}
	b.ReportAllocs()
	for b.Loop() {
		for _, s := range samples {
			_ = r1809LowerTrimASCII(s)
		}
	}
}

func BenchmarkR1809PackFormatParse(b *testing.B) {
	rawArr := json.RawMessage(`[94, 1]`)
	rawObj := json.RawMessage(`{"min_inclusive":81,"max_inclusive":94}`)
	rawDesc := json.RawMessage(`{"text":"Custom Pack"}`)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = parsePackFormatVersion(rawArr, true)
		_, _, _ = parseSupportedFormats(rawObj)
		_ = parsePackDescription(rawDesc)
	}
}

func BenchmarkR1809PackFormatString(b *testing.B) {
	v := PackFormatVersion{Major: DataPackFormatMajor, Minor: DataPackFormatMinor}
	b.ReportAllocs()
	for b.Loop() {
		_ = v.String()
	}
}

func BenchmarkR1809ZipPathHelpers(b *testing.B) {
	names := []string{"pack.zip", "PACK.ZIP", "datapack.tar.gz"}
	paths := []string{
		"data/minecraft/advancement/adventure/spear_many_mobs.json",
		"data/custom/function/tick.mcfunction",
		"data/custom/../evil.json",
	}
	b.ReportAllocs()
	for b.Loop() {
		for _, n := range names {
			_ = isZipDatapackFile(n)
		}
		for _, p := range paths {
			_, _ = isSafeZipEntryPath(p)
			_, _, _, _ = splitDatapackResourcePath(p)
		}
	}
}

func BenchmarkR1809DecodeUUIDHex(b *testing.B) {
	const id = "0123456789abcdef0123456789abcdef"
	b.ReportAllocs()
	for b.Loop() {
		_, _ = r1809DecodeUUIDHex(id)
	}
}

func BenchmarkR1809DialogEncodeInlineNBT(b *testing.B) {
	defs := defaultVanillaDialogs()
	def := defs["minecraft:quick_actions"]
	b.ReportAllocs()
	for b.Loop() {
		_ = encodeDialogInlineNBT(def)
	}
}

func BenchmarkR1809DialogExpandTemplate(b *testing.B) {
	vals := map[string]string{
		"player": "Steve",
		"amount": "64",
		"item":   "minecraft:diamond",
	}
	const tmpl = "give $(player) $(item) $(amount)"
	b.ReportAllocs()
	for b.Loop() {
		_ = expandDialogTemplate(tmpl, vals)
	}
}

func BenchmarkR1809SanitizeBanIPReason(b *testing.B) {
	const clean = "Repeated griefing at spawn"
	b.ReportAllocs()
	for b.Loop() {
		_ = sanitizeBanIPReason(clean)
	}
}

func BenchmarkR1809NormalizeIP(b *testing.B) {
	samples := []string{"127.0.0.1", "192.168.1.10:25565", "10.0.0.0/8"}
	b.ReportAllocs()
	for b.Loop() {
		for _, s := range samples {
			_ = normalizeIP(s)
		}
	}
}

func BenchmarkR1809IsBannedAndIPBanned(b *testing.B) {
	s := &Server{
		bannedPlayers: map[string]string{"griefer": "griefing"},
		bannedIPs:     map[string]string{"203.0.113.5": "spam"},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = s.isBanned("steve")
		_ = s.isIPBanned("198.51.100.7")
	}
}

func BenchmarkR1809TrimJSONSpace(b *testing.B) {
	raw := []byte("  \n\t {\"effects\":{}} \r\n")
	b.ReportAllocs()
	for b.Loop() {
		_ = r1809TrimJSONSpace(raw)
	}
}
