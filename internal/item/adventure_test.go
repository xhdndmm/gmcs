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

// TestAdventureNBTAandNestedComponentPredicates 验证冒险模式 can_place_on / can_break
// 对方块实体 NBT 谓词与 DataComponentMatcher（精确组件 + 部分 NBT 谓词）的解析与匹配。
func TestAdventureNBTAandNestedComponentPredicates(t *testing.T) {
	stoneState, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少 minecraft:stone")
	}
	stoneBlockID, ok := registry.StaticEntryID("minecraft:block", "minecraft:stone")
	if !ok {
		t.Fatal("缺少 minecraft:stone 注册表 ID")
	}
	stoneItemID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}

	// 构造网络 NBT 复合体 {CustomName:"Vault"}
	nbtCompound := []byte{0x0A, 0x08, 0x00, 0x0A}
	nbtCompound = append(nbtCompound, []byte("CustomName")...)
	nbtCompound = append(nbtCompound, 0x00, 0x05)
	nbtCompound = append(nbtCompound, []byte("Vault")...)
	nbtCompound = append(nbtCompound, 0x00)

	// 构造带 NBT + 精确组件 (ID=6, payload=nbtCompound) + 部分谓词 (typeID=1, nbt=nbtCompound) 的 predicate
	var payload []byte
	payload = protocol.AppendVarInt(payload, 1) // 1 predicate
	payload = append(payload, 1)                // hasBlocks = true
	payload = protocol.AppendVarInt(payload, 2) // HolderSet size+1 = 2 (1 block)
	payload = protocol.AppendVarInt(payload, stoneBlockID+1)
	payload = append(payload, 0)                // hasState = false
	payload = append(payload, 1)                // hasNBT = true
	payload = append(payload, nbtCompound...)   // NBT compound
	payload = protocol.AppendVarInt(payload, 1) // exactCount = 1
	payload = protocol.AppendVarInt(payload, 6) // componentID = 6
	payload = append(payload, nbtCompound...)   // exact payload
	payload = protocol.AppendVarInt(payload, 1) // partialCount = 1
	payload = protocol.AppendVarInt(payload, 1) // partialTypeID = 1
	payload = append(payload, nbtCompound...)   // partial NBT

	stack := Stack{
		ItemID: stoneItemID,
		Count:  1,
		Components: []RawComponent{
			{ID: ComponentCanBreak, Data: payload},
		},
	}

	// 无上下文时应拒绝
	if stack.AdventureCanBreak(stoneState) {
		t.Fatal("无方块实体上下文时不应匹配带 NBT/组件谓词的 can_break")
	}
	// 上下文不匹配时应拒绝
	wrongCtx := &AdventureBlockContext{
		NBT:        map[string]string{"CustomName": "Other"},
		Components: map[int32][]byte{6: nbtCompound},
	}
	if stack.AdventureCanBreakWithContext(stoneState, wrongCtx) {
		t.Fatal("NBT 值不匹配时不应放行")
	}
	// NBT 与精确组件均匹配时应放行
	matchCtx := &AdventureBlockContext{
		NBT:        map[string]string{"CustomName": "Vault", "Extra": "Ignored"},
		Components: map[int32][]byte{6: nbtCompound},
	}
	if !stack.AdventureCanBreakWithContext(stoneState, matchCtx) {
		t.Fatal("NBT 与嵌套组件均匹配时应放行")
	}
}
