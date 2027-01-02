package server

import "testing"

func BenchmarkR2110FormatPos3(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r2110FormatPos3(128.5, 64.0, -256.25)
	}
}

func BenchmarkR2110FormatSimpleItem(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r2110FormatSimpleItem("minecraft:diamond_sword", 1)
	}
}

func BenchmarkR2110FunctionTagArg(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = r2110FunctionTagArg("minecraft:tick")
		_ = r2110FunctionTagArg("minecraft:load")
	}
}

func BenchmarkR2110ParseExecuteAlignAxes(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _, _ = parseExecuteAlignAxes("xyz")
	}
}

func BenchmarkR2110ParseExecuteAnchor(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseExecuteAnchor("eyes")
		_, _ = parseExecuteAnchor("feet")
	}
}

func BenchmarkR2110IsExecuteSubcommand(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = isExecuteSubcommand("positioned")
		_ = isExecuteSubcommand("run")
	}
}

func BenchmarkR2110ResolveItemName(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = resolveItemName("minecraft:stone")
		_, _, _ = resolveItemName("diamond")
	}
}

func BenchmarkR2110NodeMatches(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = nodeMatches("gmcs.command.*", "gmcs.command.execute")
	}
}

func BenchmarkR2110NormalizeSelectorType(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = r2110NormalizeSelectorType("!zombie")
		_, _ = r2110NormalizeSelectorType("minecraft:player")
	}
}

func BenchmarkR2110ParseSelectorFloatRange(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _, _ = parseSelectorFloatRange("-45.5..90.0")
	}
}

func BenchmarkR2110ParseCommandFloatList(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = parseCommandFloatList("[12.5d, 64.0d, -32.25d]", 3)
	}
}

func BenchmarkR2110ArmorStandPoseIndex(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = armorStandPoseIndex("RightArm")
	}
}

func BenchmarkR2110AppendScoreComponent(b *testing.B) {
	input := map[string]any{"name": "@s", "objective": "score"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = appendScoreComponent(input)
	}
}

func BenchmarkR2110AppendClickEvent(b *testing.B) {
	input := map[string]any{"action": "run_command", "command": "/say hello"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, _ = appendClickEvent(input)
	}
}
