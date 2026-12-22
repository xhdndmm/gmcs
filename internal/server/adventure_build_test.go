//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func adventurePredicateComponent(t *testing.T, id int32, blockName string) item.RawComponent {
	t.Helper()
	blockID, ok := registry.StaticEntryID("minecraft:block", blockName)
	if !ok {
		t.Fatalf("缺少方块 %s", blockName)
	}
	payload := protocol.AppendVarInt(nil, 1)
	payload = append(payload, 1)
	payload = protocol.AppendVarInt(payload, 2)
	payload = protocol.AppendVarInt(payload, 0)
	payload = protocol.AppendVarInt(payload, blockID)
	payload = append(payload, 0, 0)
	payload = protocol.AppendVarInt(payload, 0)
	payload = protocol.AppendVarInt(payload, 0)
	return item.RawComponent{ID: id, Data: payload}
}

// TestAdventureModePlaceBreakComponents 验证冒险模式 mayBuild：无组件不能
// 放置/破坏方块；can_place_on 匹配点击方块才允许放置；can_break 匹配目标
// 方块才允许破坏。
func TestAdventureModePlaceBreakComponents(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AdvBuilder")
	player := findSession(t, instance, "AdvBuilder")
	player.setGameMode(uint8(config.GameModeAdventure))
	w := instance.testWorld()
	x, floorY, z := findDigTarget(t, instance)
	// 点击目标：石头；其上方为空气用于放置。
	stoneState, _ := registry.BlockStateID("minecraft:stone")
	dirtState, _ := registry.BlockStateID("minecraft:dirt")
	if !w.SetBlock(x, floorY, z, stoneState) || !w.SetBlock(x, floorY+1, z, world.AirBlock) {
		t.Fatal("setup blocks failed")
	}
	slot := player.selectedHotbarSlot()
	stoneItem, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	// 无 can_place_on：冒险模式放置被拒绝。
	player.inventory.Set(slot, stoneItem)
	use := protocol.UseItemOn{Hand: 0, X: x, Y: floorY, Z: z, Direction: 1}
	instance.handleUseItemOn(player, use)
	if got := w.BlockAt(x, floorY+1, z); got != world.AirBlock {
		t.Fatalf("冒险模式无 can_place_on 仍放置了方块 state=%d", got)
	}
	// 带 can_place_on={blocks:["minecraft:stone"]}：点击石头允许放置并被消耗。
	stoneForStone := stoneItem.WithRawComponents([]item.RawComponent{
		adventurePredicateComponent(t, item.ComponentCanPlaceOn, "minecraft:stone"),
	})
	player.inventory.Set(slot, stoneForStone)
	instance.handleUseItemOn(player, use)
	if got := w.BlockAt(x, floorY+1, z); got != stoneState {
		t.Fatalf("冒险模式 can_place_on stone 放置结果 state=%d, want stone %d", got, stoneState)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("放置成功后物品未消耗: %+v", got)
	}
	// 点击泥土时 can_place_on stone 不匹配：拒绝。
	if !w.SetBlock(x, floorY, z, dirtState) || !w.SetBlock(x, floorY+1, z, world.AirBlock) {
		t.Fatal("reset blocks failed")
	}
	player.inventory.Set(slot, stoneForStone)
	instance.handleUseItemOn(player, use)
	if got := w.BlockAt(x, floorY+1, z); got != world.AirBlock {
		t.Fatalf("冒险模式 can_place_on 不匹配点击方块仍放置了方块 state=%d", got)
	}

	// 破坏：无 can_break 拒绝，can_break stone 仅匹配石头。
	if !instance.blockBreakDenied(player, item.Empty(), stoneState) {
		t.Fatal("冒险模式空手不应允许破坏石头")
	}
	pick, err := item.FromName("minecraft:diamond_pickaxe", 1)
	if err != nil {
		t.Fatal(err)
	}
	if !instance.blockBreakDenied(player, pick, stoneState) {
		t.Fatal("冒险模式无 can_break 不应允许破坏石头")
	}
	pickForStone := pick.WithRawComponents([]item.RawComponent{
		adventurePredicateComponent(t, item.ComponentCanBreak, "minecraft:stone"),
	})
	if instance.blockBreakDenied(player, pickForStone, stoneState) {
		t.Fatal("冒险模式 can_break stone 应允许破坏石头")
	}
	if !instance.blockBreakDenied(player, pickForStone, dirtState) {
		t.Fatal("冒险模式 can_break stone 不应允许破坏泥土")
	}

	// block_state 组件：放置橡木楼梯时覆盖朝向为 east。
	player.setGameMode(uint8(config.GameModeAdventure))
	stairs, err := item.FromName("minecraft:oak_stairs", 1)
	if err != nil {
		t.Fatal(err)
	}
	bsPayload := protocol.AppendVarInt(nil, 1)
	bsPayload = protocol.AppendString(bsPayload, "facing")
	bsPayload = protocol.AppendString(bsPayload, "east")
	stairs = stairs.WithRawComponents([]item.RawComponent{
		adventurePredicateComponent(t, item.ComponentCanPlaceOn, "minecraft:stone"),
		{ID: item.ComponentBlockState, Data: bsPayload},
	})
	if !w.SetBlock(x, floorY, z, stoneState) || !w.SetBlock(x, floorY+1, z, world.AirBlock) {
		t.Fatal("reset stone failed")
	}
	// 玩家站在附近，避免距离/朝向造成交互失败。
	px, _, pz, _, _ := player.playerPosition()
	if math.Abs(px-float64(x)) > 4 || math.Abs(pz-float64(z)) > 4 {
		player.setPlayerPosition(float64(x)+0.5, float64(floorY)+1, float64(z)+2.5, 0, 0)
	}
	player.inventory.Set(slot, stairs)
	instance.handleUseItemOn(player, use)
	placed := w.BlockAt(x, floorY+1, z)
	wantPlaced, ok := registry.StateWithProps("minecraft:oak_stairs", map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("oak_stairs facing=east state missing")
	}
	if placed != wantPlaced {
		t.Fatalf("block_state 组件放置后 state=%d, want facing=east state=%d", placed, wantPlaced)
	}
}
