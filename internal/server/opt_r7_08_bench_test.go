//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"testing"
)

func BenchmarkOptR708_ParseStoragePath(b *testing.B) {
	const path = "player.inventory[0].components.custom_data.stats[2].value"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		segs, err := parseStoragePath(path)
		if err != nil || len(segs) == 0 {
			b.Fatalf("parseStoragePath failed: %v", err)
		}
	}
}

func BenchmarkOptR708_StorageGetPath(b *testing.B) {
	root := map[string]any{
		"player": map[string]any{
			"inventory": []any{
				map[string]any{
					"components": map[string]any{
						"custom_data": map[string]any{
							"stats": []any{float64(1), float64(2), map[string]any{"value": float64(42)}},
						},
					},
				},
			},
		},
	}
	const path = "player.inventory[0].components.custom_data.stats[2].value"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		val, ok, err := storageGetPath(root, path)
		if err != nil || !ok || val != float64(42) {
			b.Fatalf("unexpected result: val=%v ok=%v err=%v", val, ok, err)
		}
	}
}

func BenchmarkOptR708_StorageModifyPath_PrependInsert(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		root := map[string]any{"items": []any{float64(1), float64(2), float64(3), float64(4)}}
		if err := storageModifyPath(root, "items", "prepend", 0, float64(0)); err != nil {
			b.Fatal(err)
		}
		if err := storageModifyPath(root, "items", "insert", 2, float64(99)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR708_ParseStorageSNBT(b *testing.B) {
	const raw = `{id:"minecraft:diamond_sword",count:1b,tags:["sharp","unbreaking"],meta:{level:5,active:true,desc:"plain text value"}}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		val, err := parseStorageSNBTValue(raw)
		if err != nil || val == nil {
			b.Fatalf("parseStorageSNBTValue failed: %v", err)
		}
	}
}

func BenchmarkOptR708_FormatStorageSNBT(b *testing.B) {
	val, err := parseStorageSNBTValue(`{id:"minecraft:diamond_sword",count:1b,tags:["sharp","unbreaking"],meta:{level:5,active:true,desc:"plain text value"}}`)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		out := formatStorageSNBT(val)
		if len(out) == 0 {
			b.Fatal("empty SNBT")
		}
	}
}

func BenchmarkOptR708_ParseFunctionFile(b *testing.B) {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	for i := 0; i < 64; i++ {
		buf.WriteString("# comment line for mcfunction benchmark\r\n")
		buf.WriteString("execute as @s at @s run scoreboard players add @s ticks 1\r\n")
	}
	data := buf.Bytes()
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		lines, err := parseFunctionFile(data)
		if err != nil || len(lines) != 64 {
			b.Fatalf("parseFunctionFile failed: len=%d err=%v", len(lines), err)
		}
	}
}

func BenchmarkOptR708_ExpandFunctionMacroLine(b *testing.B) {
	args := map[string]string{"target": "@s", "obj": "score", "val": "10"}
	const withMacro = "$scoreboard players add $(target) $(obj) $(val)"
	const noMacro = "$scoreboard players list"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s1, err := expandFunctionMacroLine(withMacro, args)
		if err != nil || len(s1) == 0 {
			b.Fatal(err)
		}
		s2, err := expandFunctionMacroLine(noMacro, args)
		if err != nil || len(s2) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR708_NormalizeFunctionID(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = normalizeFunctionID("minecraft:tick")
		_ = normalizeFunctionID("custom_fn")
		_ = normalizeFunctionID("Namespace:Path/To/Fn")
	}
}

func BenchmarkOptR708_FormatScoreboardEntityUUID(b *testing.B) {
	u := [16]byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		s := formatScoreboardEntityUUID(u)
		if len(s) != 36 {
			b.Fatalf("unexpected uuid len: %d", len(s))
		}
	}
}

func BenchmarkOptR708_ExecuteCommand_Chain(b *testing.B) {
	srv := &Server{}
	player := &session{server: srv, name: "BenchPlayer", writer: io.Discard, system: true, systemLevel: 4}
	src := commandSource{}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res := srv.handleExecuteCommand(player, player, src, "positioned 10 64 20 align xz anchored eyes if dimension overworld")
		if !res.success {
			b.Fatal("expected execute success")
		}
	}
}
