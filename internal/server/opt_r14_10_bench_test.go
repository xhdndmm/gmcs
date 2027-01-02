//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR1410ParseSimpleSNBT(b *testing.B) {
	inputs := []string{
		`{id:"minecraft:stone"}`,
		`{id:"minecraft:diamond_sword",count:1,tags:["a","b"]}`,
		`{CustomName:'{"text":"Boss"}',Health:20.0f,PersistenceRequired:1b}`,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := parseSimpleSNBT(inputs[i%len(inputs)]); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkR1410SplitTopLevelSingle(b *testing.B) {
	input := `type=minecraft:zombie`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = splitTopLevel(input, ',')
	}
}

func BenchmarkR1410NextTopLevelMulti(b *testing.B) {
	input := `type=minecraft:zombie,limit=1,sort=nearest,distance=..32,nbt={NoAI:1b,Tags:["a","b"]}`
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for pos := 0; pos <= len(input); {
			_, next := r1410NextTopLevel(input, ',', pos)
			if next < 0 {
				break
			}
			pos = next
		}
	}
}

func BenchmarkR1410DefaultVanillaTimelines(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = defaultVanillaTimelines()
	}
}

func BenchmarkR1410AdvancementEmptyConditions(b *testing.B) {
	empty := json.RawMessage(`{}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !advancementEntityConditionsMatch(empty, "minecraft:zombie") {
			b.Fatal("expected match")
		}
		if !advancementEnterBlockConditionsMatch(empty, world.AirBlock, true) {
			b.Fatal("expected match")
		}
	}
}

func BenchmarkR1410MSMPBatchDispatch(b *testing.B) {
	srv := &Server{}
	payload := []byte(`[
		{"jsonrpc":"2.0","id":1,"method":"unknown/a"},
		{"jsonrpc":"2.0","id":2,"method":"unknown/b"},
		{"jsonrpc":"2.0","id":3,"method":"unknown/c"},
		{"jsonrpc":"2.0","id":4,"method":"unknown/d"}
	]`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		resp := srv.dispatchMSMPPayload(payload)
		if len(resp) == 0 {
			b.Fatal("expected batch response")
		}
	}
}
