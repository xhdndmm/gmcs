//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestP5EndCrystalPersistenceAndPassengers 验证末地水晶坐标/UUID 与
// Passengers 子生物写入 entities.json，并在重载后重建运行时乘客表；
// 销毁水晶时同步解除乘客关系。
func TestP5EndCrystalPersistenceAndPassengers(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if instance.endCrystalTypeID == 0 {
		t.Fatal("末地水晶实体类型未注册")
	}
	uuid := [16]byte{0x11, 0x22, 0x33, 0x44}
	crystal := &endCrystal{
		ID: instance.entityIDs.Add(1), UUID: uuid, Dim: world.DimensionOverworld,
		X: 12.5, Y: 70, Z: -4.5,
	}
	instance.entityMu.Lock()
	instance.dragonCrystals = append(instance.dragonCrystals, crystal)
	instance.entityMu.Unlock()
	child := instance.addMob(world.DimensionOverworld, mobZombie, crystal.X, crystal.Y+0.5, crystal.Z)
	if child == nil {
		t.Fatal("添加水晶乘客失败")
	}
	instance.entityMu.Lock()
	child.PassengerParentID = crystal.ID
	child.CustomName = "CrystalRider"
	if instance.entityPassengers == nil {
		instance.entityPassengers = make(map[int32][]*mob)
	}
	instance.entityPassengers[crystal.ID] = []*mob{child}
	instance.entityMu.Unlock()

	if err := instance.saveEntities(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(instance.entityFilePath(world.DimensionOverworld))
	if err != nil {
		t.Fatal(err)
	}
	var file entityFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Crystals) != 1 || len(file.Crystals[0].Passengers) != 1 {
		t.Fatalf("水晶记录保存不完整: %+v", file.Crystals)
	}
	if len(file.Mobs) != 0 {
		t.Fatalf("水晶乘客不应作为顶层 mob 保存: %d", len(file.Mobs))
	}
	if err := instance.closeWorlds(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	second.entityMu.Lock()
	loadedAtStartup := len(second.dragonCrystals)
	second.entityMu.Unlock()
	if loadedAtStartup == 0 {
		if err := second.loadEntitiesFor(world.DimensionOverworld); err != nil {
			t.Fatal(err)
		}
	}
	second.entityMu.Lock()
	if len(second.dragonCrystals) != 1 {
		second.entityMu.Unlock()
		t.Fatalf("重载后水晶数量 = %d, want 1", len(second.dragonCrystals))
	}
	restored := second.dragonCrystals[0]
	if restored.UUID != uuid || restored.Dim != world.DimensionOverworld ||
		restored.X != crystal.X || restored.Y != crystal.Y || restored.Z != crystal.Z {
		second.entityMu.Unlock()
		t.Fatalf("重载水晶 = %+v", restored)
	}
	children := second.entityPassengers[restored.ID]
	if len(children) != 1 || children[0] == nil || children[0].PassengerParentID != restored.ID ||
		children[0].CustomName != "CrystalRider" {
		second.entityMu.Unlock()
		t.Fatalf("重载水晶乘客 = %+v", children)
	}
	second.entityMu.Unlock()
	second.destroyDragonCrystal(restored)
	second.entityMu.Lock()
	defer second.entityMu.Unlock()
	if _, exists := second.entityPassengers[restored.ID]; exists {
		t.Fatal("销毁水晶后乘客表未清理")
	}
	if len(second.dragonCrystals) != 0 {
		t.Fatalf("销毁后水晶数量 = %d", len(second.dragonCrystals))
	}
}

// TestP5SignFilteredMessagesPersistence 验证模板 filtered_messages 进入
// 世界方块实体、区块存储往返，并可通过 /data 读取与修改。
func TestP5SignFilteredMessagesPersistence(t *testing.T) {
	const bx, by, bz = 8, 64, 8
	signTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:sign")
	if !ok {
		t.Fatal("缺少告示牌方块实体类型")
	}
	entity := world.BlockEntity{
		TypeID:            signTypeID,
		FrontText:         [4]string{"hello", "", "", ""},
		SignFrontFiltered: [4]string{"safe", "", "", ""},
		SignBackFiltered:  [4]string{"back-safe", "", "", ""},
		HasSignStyle:      true,
		SignFrontColor:    14,
		SignWaxed:         true,
	}
	dir := t.TempDir()
	gameWorld, err := world.Open(dir, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	if !gameWorld.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:oak_sign"]) {
		t.Fatal("设置告示牌方块失败")
	}
	if err := gameWorld.SetBlockEntity(bx, by, bz, entity); err != nil {
		t.Fatal(err)
	}
	if err := gameWorld.Flush(); err != nil {
		t.Fatal(err)
	}
	if err := gameWorld.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := world.Open(dir, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	restored, err := reopened.BlockEntityAt(bx, by, bz)
	if err != nil {
		t.Fatal(err)
	}
	if restored.SignFrontFiltered != entity.SignFrontFiltered ||
		restored.SignBackFiltered != entity.SignBackFiltered {
		t.Fatalf("区块存储 filtered_messages = %v / %v", restored.SignFrontFiltered, restored.SignBackFiltered)
	}

	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	w.SetBlock(bx, by, bz, registry.BlockStateIDs["minecraft:oak_sign"])
	if err := w.SetBlockEntity(bx, by, bz, entity); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data get block 8 64 8 front_text.filtered_messages[0]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "safe") {
		t.Fatalf("/data get filtered_messages = %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify block 8 64 8 back_text.filtered_messages set ["safe2","","",""]`)
	got, err := w.BlockEntityAt(bx, by, bz)
	if err != nil {
		t.Fatal(err)
	}
	if got.SignBackFiltered != ([4]string{"safe2", "", "", ""}) {
		t.Fatalf("/data modify filtered_messages = %v output=%q", got.SignBackFiltered, sessionOutputText(t, buffer.Bytes()))
	}
}

// TestP5EndCrystalShowBottomAndSignFilteredStyle 验证末地水晶 ShowBottom/BeamTarget
// 持久化往返，以及告示牌 filtered_messages 完整组件样式保留。
func TestP5EndCrystalShowBottomAndSignFilteredStyle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv1, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	target := [3]int{0, 128, 0}
	crystal := &endCrystal{
		ID: srv1.entityIDs.Add(1), UUID: [16]byte{0x55, 0x66},
		Dim: world.DimensionOverworld, X: 5.5, Y: 72, Z: 5.5,
		HideBottom: true, BeamTarget: &target,
	}
	srv1.entityMu.Lock()
	srv1.dragonCrystals = append(srv1.dragonCrystals, crystal)
	srv1.entityMu.Unlock()
	if err := srv1.saveEntities(); err != nil {
		t.Fatal(err)
	}
	srv1.closeWorlds()

	srv2, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv2.closeWorlds()

	srv2.entityMu.Lock()
	defer srv2.entityMu.Unlock()
	if len(srv2.dragonCrystals) != 1 {
		t.Fatalf("水晶数量 = %d, want 1", len(srv2.dragonCrystals))
	}
	restored := srv2.dragonCrystals[0]
	if !restored.HideBottom || restored.BeamTarget == nil || *restored.BeamTarget != target {
		t.Fatalf("水晶字段未恢复: HideBottom=%v BeamTarget=%v", restored.HideBottom, restored.BeamTarget)
	}

	// 验证 filtered_messages 完整组件样式解析保留
	parsed, err := parseCommandSignComponentText(`{messages:[{"text":"safe","color":"red","bold":true},"plain","",""]}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(parsed[0], `"color":"red"`) || !strings.Contains(parsed[0], `"bold":true`) {
		t.Fatalf("filtered_messages 样式丢失: %q", parsed[0])
	}
	if parsed[1] != "plain" {
		t.Fatalf("plain line = %q, want plain", parsed[1])
	}
}
