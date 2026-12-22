//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// buildAdventurePayload 构造常见 can_place_on/can_break 组件网络负载：
// Predicate 列表（1 项）→ blocks HolderSet（单个 direct 方块）→ 可选属性
// 谓词 → 无 NBT → 空 DataComponentMatcher。
func buildAdventurePayload(t *testing.T, component int32, blockName string, propKey, propValue string) RawComponent {
	t.Helper()
	blockID, ok := registry.StaticEntryID("minecraft:block", blockName)
	if !ok {
		t.Fatalf("缺少方块注册表项 %s", blockName)
	}
	payload := protocol.AppendVarInt(nil, 1)    // 1 predicate
	payload = append(payload, 1)                // blocks present
	payload = protocol.AppendVarInt(payload, 2) // HolderSet count+1（1 个 holder）
	payload = protocol.AppendVarInt(payload, 0) // direct holder
	payload = protocol.AppendVarInt(payload, blockID)
	if propKey != "" {
		payload = append(payload, 1) // state present
		payload = protocol.AppendVarInt(payload, 1)
		payload = protocol.AppendString(payload, propKey)
		payload = append(payload, 1) // exact matcher
		payload = protocol.AppendString(payload, propValue)
	} else {
		payload = append(payload, 0) // state absent
	}
	payload = append(payload, 0)                // nbt absent
	payload = protocol.AppendVarInt(payload, 0) // exact components empty
	payload = protocol.AppendVarInt(payload, 0) // partial components empty
	return RawComponent{ID: component, Data: payload}
}

func TestAdventurePredicatesAndBlockStateComponent(t *testing.T) {
	stoneState, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("stone state missing")
	}
	dirtState, ok := registry.BlockStateIDs["minecraft:dirt"]
	if !ok {
		t.Fatal("dirt state missing")
	}
	stoneStack, err := FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	if stoneStack.AdventureCanPlaceOn(stoneState) || stoneStack.AdventureCanBreak(stoneState) {
		t.Fatal("无组件时冒险模式不应允许放置/破坏")
	}
	placeComp := buildAdventurePayload(t, ComponentCanPlaceOn, "minecraft:stone", "", "")
	breakComp := buildAdventurePayload(t, ComponentCanBreak, "minecraft:stone", "", "")
	stack := stoneStack.WithRawComponents([]RawComponent{placeComp, breakComp})
	if !stack.AdventureCanPlaceOn(stoneState) {
		t.Fatal("can_place_on stone 应匹配 stone")
	}
	if stack.AdventureCanPlaceOn(dirtState) {
		t.Fatal("can_place_on stone 不应匹配 dirt")
	}
	if !stack.AdventureCanBreak(stoneState) || stack.AdventureCanBreak(dirtState) {
		t.Fatal("can_break stone 匹配结果错误")
	}

	// 属性谓词：拉杆 facing=east 只匹配 facing=east 的状态。
	leverEast, ok := registry.BlockStateWithProps("minecraft:lever",
		map[string]string{"face": "floor", "facing": "east", "powered": "false"})
	if !ok {
		t.Fatal("lever facing=east state missing")
	}
	leverWest, ok := registry.BlockStateWithProps("minecraft:lever",
		map[string]string{"face": "floor", "facing": "west", "powered": "false"})
	if !ok {
		t.Fatal("lever facing=west state missing")
	}
	lever, err := FromName("minecraft:lever", 1)
	if err != nil {
		t.Fatal(err)
	}
	lever = lever.WithRawComponents([]RawComponent{
		buildAdventurePayload(t, ComponentCanPlaceOn, "minecraft:lever", "facing", "east"),
	})
	if !lever.AdventureCanPlaceOn(leverEast) {
		t.Fatal("属性谓词应匹配 facing=east")
	}
	if lever.AdventureCanPlaceOn(leverWest) {
		t.Fatal("属性谓词不应匹配 facing=west")
	}

	// block_state 组件（map<String,String>）：加载/应用属性。
	bsPayload := protocol.AppendVarInt(nil, 1)
	bsPayload = protocol.AppendString(bsPayload, "facing")
	bsPayload = protocol.AppendString(bsPayload, "east")
	bsStack := stoneStack.WithRawComponents([]RawComponent{{ID: ComponentBlockState, Data: bsPayload}})
	props, ok := bsStack.BlockStateProperties()
	if !ok || props["facing"] != "east" {
		t.Fatalf("BlockStateProperties = %v (ok=%v)", props, ok)
	}
	oriented, ok := registry.StateWithProps("minecraft:oak_stairs",
		map[string]string{"facing": "west", "half": "bottom", "shape": "straight", "waterlogged": "false"})
	if !ok {
		t.Fatal("oak_stairs west missing")
	}
	applied, ok := ApplyBlockStateProperties(oriented, props)
	if !ok {
		t.Fatal("ApplyBlockStateProperties failed")
	}
	wantEast, ok := registry.StateWithProps("minecraft:oak_stairs", map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("oak_stairs facing=east state missing")
	}
	if applied != wantEast {
		t.Fatalf("应用 block_state 后 state=%d, want facing=east state=%d", applied, wantEast)
	}
}
