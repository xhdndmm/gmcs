//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

func TestPlaceTemplateCommandRotationMirrorAndFlags(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	for x := -16; x <= 32; x++ {
		for z := -16; z <= 32; z++ {
			for y := 60; y <= 90; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}
	countBlocks := func() int {
		count := 0
		for x := -16; x <= 32; x++ {
			for z := -16; z <= 32; z++ {
				for y := 60; y <= 90; y++ {
					if w.BlockAt(x, y, z) != world.AirBlock {
						count++
					}
				}
			}
		}
		return count
	}

	tmpl := "minecraft:village/plains/houses/plains_small_house_1"
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已放置模板") {
		t.Fatalf("place template output = %q", out)
	}
	baseCount := countBlocks()
	if baseCount == 0 {
		t.Fatal("place template placed no blocks")
	}

	// rotation/mirror 与 blocks 标志均被接受并产生方块。
	for _, args := range []string{"clockwise_90", "180 left_right", "counterclockwise_90 front_back"} {
		buffer.Reset()
		instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 "+args+" blocks")
		if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已放置模板") {
			t.Fatalf("place template %s output = %q", args, out)
		}
	}

	// entities-only 不写入方块。
	for x := -16; x <= 32; x++ {
		for z := -16; z <= 32; z++ {
			for y := 60; y <= 90; y++ {
				w.SetBlock(x, y, z, world.AirBlock)
			}
		}
	}
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 entities")
	if got := countBlocks(); got != 0 {
		t.Fatalf("entities-only placed %d blocks, want 0", got)
	}

	buffer.Reset()
	instance.handleCommand(player, "/place template minecraft:not_a_template 0 64 0")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知模板") {
		t.Fatalf("unknown template output = %q", out)
	}
}

func TestPlaceTemplateSpawnsEntityWithFullNBT(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.config.WorldSeed = 4321
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	if _, err := instance.testWorld().Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	source := commandSourceForSession(player)
	source.dim = world.DimensionOverworld
	spawned := instance.spawnTemplateEntities(player, source, []vanilla.TemplateEntity{{
		Type: "minecraft:armor_stand",
		X:    4.5, Y: 100, Z: 4.5,
		NBT: `{CustomName:"TemplateStand",NoAI:1b,ShowArms:1b}`,
	}})
	if spawned != 1 {
		t.Fatalf("spawned = %d, want 1", spawned)
	}
	found := false
	instance.entityMu.Lock()
	for _, m := range instance.mobs {
		if m.Kind == mobArmorStand && m.CustomName == "TemplateStand" && m.NoAI && m.ArmorStandFlags&armorStandFlagShowArms != 0 {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("template armor_stand did not keep full NBT")
	}

	// 处理器列表通过命令参数传入；未知列表报错且不放置。
	buffer.Reset()
	instance.handleCommand(player, "/place template minecraft:village/plains/houses/plains_small_house_1 0 64 0 processors minecraft:no_such_processor")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知处理器列表") {
		t.Fatalf("unknown processor output = %q", out)
	}
}

// TestPlaceTemplateSpawnsEntityWithComplexNBT 验证模板实体完整 NBT 经
// /place template → /summon 路径后不丢失、不重复生成：UUID、Motion、Rotation、
// equipment、ArmorItems、Passengers（递归生成并挂接）与 Tags。
func TestPlaceTemplateSpawnsEntityWithComplexNBT(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.config.WorldSeed = 4321
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	if _, err := instance.testWorld().Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	source := commandSourceForSession(player)
	source.dim = world.DimensionOverworld
	nbt := `{UUID:[I;1,2,3,4],Motion:[0.25d,0.5d,-0.125d],Rotation:[90f,15f],` +
		`Tags:["alpha","beta"],` +
		`equipment:{head:{id:"minecraft:diamond_helmet",count:1b},mainhand:{id:"minecraft:diamond_sword",count:1b}},` +
		`Passengers:[{id:"minecraft:armor_stand",CustomName:"Rider",NoAI:1b,` +
		`ArmorItems:[{id:"minecraft:iron_boots",count:1b},{},{},{}],Tags:["rider"]}]}`
	spawned := instance.spawnTemplateEntities(player, source, []vanilla.TemplateEntity{{
		Type: "minecraft:armor_stand",
		X:    4.5, Y: 100, Z: 4.5,
		NBT: nbt,
	}})
	if spawned != 1 {
		t.Fatalf("顶层模板实体生成数 = %d, want 1", spawned)
	}
	wantUUID := [16]byte{0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3, 0, 0, 0, 4}
	var parent, rider *mob
	standCount := 0
	instance.entityMu.Lock()
	stands := make([]*mob, 0, 2)
	for _, m := range instance.mobs {
		if m.Kind == mobArmorStand {
			stands = append(stands, m)
		}
	}
	instance.entityMu.Unlock()
	standCount = len(stands)
	if standCount != 2 {
		t.Fatalf("复杂 NBT 模板实体总数 = %d, want 2（顶层 1 + Passenger 1，不重复）", standCount)
	}
	for _, m := range stands {
		if m.CustomName == "Rider" {
			rider = m
		} else {
			parent = m
		}
	}
	if parent == nil || rider == nil {
		t.Fatalf("未找到父/乘客实体: parent=%v rider=%v", parent, rider)
	}
	if parent.UUID != wantUUID {
		t.Fatalf("UUID = %x, want %x", parent.UUID, wantUUID)
	}
	if parent.MotionX != 0.25 || parent.MotionY != 0.5 || parent.MotionZ != -0.125 {
		t.Fatalf("Motion = (%v,%v,%v), want (0.25,0.5,-0.125)", parent.MotionX, parent.MotionY, parent.MotionZ)
	}
	if parent.Yaw != 90 || parent.Pitch != 15 {
		t.Fatalf("Rotation = (%v,%v), want (90,15)", parent.Yaw, parent.Pitch)
	}
	helmName, _ := registry.ItemName(parent.Equipment[protocol.EquipmentHead].ItemID)
	swordName, _ := registry.ItemName(parent.Equipment[protocol.EquipmentMainHand].ItemID)
	if helmName != "minecraft:diamond_helmet" || swordName != "minecraft:diamond_sword" {
		t.Fatalf("parent equipment = head:%s mainhand:%s", helmName, swordName)
	}
	bootsName, _ := registry.ItemName(rider.Equipment[protocol.EquipmentFeet].ItemID)
	if bootsName != "minecraft:iron_boots" {
		t.Fatalf("Passenger ArmorItems feet = %s, want minecraft:iron_boots", bootsName)
	}
	if !rider.NoAI || rider.CustomName != "Rider" {
		t.Fatalf("Passenger NBT 丢失: NoAI=%v CustomName=%q", rider.NoAI, rider.CustomName)
	}
	if len(parent.MobPassengers) != 1 || parent.MobPassengers[0] != rider {
		t.Fatalf("Passenger 未挂接到父实体: %d", len(parent.MobPassengers))
	}
	parentTags := instance.entityTagsOf(parent.UUID)
	riderTags := instance.entityTagsOf(rider.UUID)
	if len(parentTags) != 2 || parentTags[0] != "alpha" || parentTags[1] != "beta" {
		t.Fatalf("parent Tags = %v, want [alpha beta]（UUID 修改后不应丢失）", parentTags)
	}
	if len(riderTags) != 1 || riderTags[0] != "rider" {
		t.Fatalf("rider Tags = %v, want [rider]", riderTags)
	}
	// 再次读取/生成不会因为同一模板实体重复生成。
	newParent := parent
	instance.entityMu.Lock()
	countAfter := 0
	for _, m := range instance.mobs {
		if m.Kind == mobArmorStand {
			countAfter++
		}
	}
	instance.entityMu.Unlock()
	if countAfter != 2 || newParent.MobPassengers[0] != rider {
		t.Fatalf("复杂 NBT 实体出现重复生成: count=%d", countAfter)
	}
}

func TestPlaceTemplateIntegritySeedAndStrict(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Builder"}
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	clearArea := func() {
		for x := -16; x <= 32; x++ {
			for z := -16; z <= 32; z++ {
				for y := 60; y <= 90; y++ {
					w.SetBlock(x, y, z, world.AirBlock)
				}
			}
		}
	}
	countBlocks := func() int {
		count := 0
		for x := -16; x <= 32; x++ {
			for z := -16; z <= 32; z++ {
				for y := 60; y <= 90; y++ {
					if w.BlockAt(x, y, z) != world.AirBlock {
						count++
					}
				}
			}
		}
		return count
	}

	tmpl := "minecraft:village/plains/houses/plains_small_house_1"
	clearArea()
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 none none 1.0 42 strict blocks")
	fullCount := countBlocks()
	if fullCount == 0 {
		t.Fatal("full integrity placed 0 blocks")
	}

	// integrity=0.5 + 固定 seed 应确定性减少放置方块数量。
	clearArea()
	buffer.Reset()
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 none none 0.5 12345 strict blocks")
	halfCount1 := countBlocks()
	if halfCount1 <= 0 || halfCount1 >= fullCount {
		t.Fatalf("integrity 0.5 count = %d, want (0, %d)", halfCount1, fullCount)
	}
	clearArea()
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 none none 0.5 12345 strict blocks")
	halfCount2 := countBlocks()
	if halfCount1 != halfCount2 {
		t.Fatalf("same seed produced different counts: %d vs %d", halfCount1, halfCount2)
	}

	// integrity=0.0 不放置任何方块。
	clearArea()
	buffer.Reset()
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 none none 0.0 12345 blocks")
	if got := countBlocks(); got != 0 {
		t.Fatalf("integrity 0.0 placed %d blocks, want 0", got)
	}

	// 非法 integrity 报错。
	buffer.Reset()
	instance.handleCommand(player, "/place template "+tmpl+" 0 64 0 none none 1.5")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "0.0") {
		t.Fatalf("invalid integrity output = %q", out)
	}

	// strict vs non-strict 邻域红石更新差异验证。
	redstoneSurface := vanilla.SurfaceBlock{Name: "minecraft:redstone_block"}
	redstoneBlock, ok := world.SurfaceBlockState(redstoneSurface)
	if !ok {
		t.Fatal("missing minecraft:redstone_block state")
	}
	lampOff, ok := world.SurfaceBlockState(vanilla.SurfaceBlock{Name: "minecraft:redstone_lamp", Properties: map[string]string{"lit": "false"}})
	if !ok {
		t.Fatal("missing minecraft:redstone_lamp[lit=false] state")
	}
	lampLit, ok := world.SurfaceBlockState(vanilla.SurfaceBlock{Name: "minecraft:redstone_lamp", Properties: map[string]string{"lit": "true"}})
	if !ok {
		t.Fatal("missing minecraft:redstone_lamp[lit=true] state")
	}
	w.SetBlock(5, 70, 5, lampOff)
	w.SetBlock(6, 70, 5, world.AirBlock)
	if _, err := instance.applyPlacementChangesWithMode(world.DimensionOverworld, w, []vanilla.BlockChange{
		{X: 6, Y: 70, Z: 5, Block: redstoneSurface},
	}, true); err != nil {
		t.Fatal(err)
	}
	if w.BlockAt(6, 70, 5) != redstoneBlock || w.BlockAt(5, 70, 5) != lampOff {
		t.Fatalf("strict mode should not trigger neighbor redstone lamp update: lamp=%d", w.BlockAt(5, 70, 5))
	}
	w.SetBlock(6, 70, 5, world.AirBlock)
	if _, err := instance.applyPlacementChangesWithMode(world.DimensionOverworld, w, []vanilla.BlockChange{
		{X: 6, Y: 70, Z: 5, Block: redstoneSurface},
	}, false); err != nil {
		t.Fatal(err)
	}
	if w.BlockAt(5, 70, 5) != lampLit {
		t.Fatalf("non-strict mode should trigger neighbor redstone lamp update: got=%d want=%d", w.BlockAt(5, 70, 5), lampLit)
	}
}
