//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestTellrawExtendedComponentsAndDynamicResolution 验证 1.21.11 /tellraw 扩展字段
// （insertion、keybind、type、shadow_color 整数与 RGBA 数组、show_item.components）
// 以及服务端动态解析 score（含 "*" 按接收者解析）与 selector（含自定义 separator）。
func TestTellrawExtendedComponentsAndDynamicResolution(t *testing.T) {
	encoded, err := encodeTellrawComponent(`{
		"type":"keybind",
		"keybind":"key.jump",
		"insertion":"jump_here",
		"shadow_color":[1.0,0.0,0.5,0.5],
		"hover_event":{
			"action":"show_item",
			"id":"minecraft:diamond_sword",
			"count":1,
			"components":{"minecraft:damage":5}
		}
	}`)
	if err != nil {
		t.Fatalf("encodeTellrawComponent(extended) failed: %v", err)
	}
	for _, want := range [][]byte{
		[]byte("key.jump"),
		[]byte("jump_here"),
		[]byte("shadow_color"),
		[]byte("components"),
		[]byte("minecraft:damage"),
	} {
		if !bytes.Contains(encoded, want) {
			t.Fatalf("encoded tellraw NBT missing %q", string(want))
		}
	}
	// shadow_color=[1.0, 0.0, 0.5, 0.5] -> a=128 (0x80), r=255 (0xFF), g=0 (0x00), b=128 (0x80) -> 0x80FF0080
	wantShadow := []byte{0x80, 0xFF, 0x00, 0x80}
	if !bytes.Contains(encoded, wantShadow) {
		t.Fatalf("encoded tellraw NBT missing expected ARGB shadow_color bytes %x", wantShadow)
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s.testWorld().Close() })

	makePlayer := func(name string, id byte, x float64) (*session, *bytes.Buffer) {
		buf := &bytes.Buffer{}
		p := &session{server: s, writer: buf, name: name, uuid: [16]byte{id}, entityID: int32(id)}
		p.setPlayerPosition(x, 65, 8.5, 0, 0)
		p.joined.Store(true)
		s.mu.Lock()
		s.players[p.uuid] = p
		s.mu.Unlock()
		return p, buf
	}
	admin, adminBuf := makePlayer("Admin", 1, 8.5)
	alice, aliceBuf := makePlayer("Alice", 2, 10.5)
	bob, bobBuf := makePlayer("Bob", 3, 12.5)
	_ = adminBuf

	s.scoreboardMu.Lock()
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	s.scores["kills"] = map[string]int32{
		"Alice": 7,
		"Bob":   42,
	}
	s.scoreboardMu.Unlock()

	src := commandSource{
		dim: world.DimensionOverworld,
		x:   8.5, y: 65, z: 8.5,
	}
	aliceBuf.Reset()
	bobBuf.Reset()

	// 1) score name="*" 按每个接收者各自解析
	s.executeTellRawCommand(admin, src, `@a {"score":{"name":"*","objective":"kills"},"shadow_color":-16777216}`)
	if !bytes.Contains(aliceBuf.Bytes(), []byte("7")) || bytes.Contains(aliceBuf.Bytes(), []byte("42")) {
		t.Fatalf("Alice should receive her own score 7, got %q", aliceBuf.Bytes())
	}
	if !bytes.Contains(bobBuf.Bytes(), []byte("42")) {
		t.Fatalf("Bob should receive his own score 42, got %q", bobBuf.Bytes())
	}
	_ = alice
	_ = bob

	// 2) selector + 自定义 separator
	aliceBuf.Reset()
	s.executeTellRawCommand(admin, src, `Alice {"selector":"@a","separator":{"text":" | ","color":"gold"}}`)
	got := aliceBuf.Bytes()
	for _, want := range []string{"Admin", "Alice", "Bob", " | "} {
		if !bytes.Contains(got, []byte(want)) {
			t.Fatalf("selector tellraw missing %q in %q", want, got)
		}
	}
}

// TestFallingBlockAndPaintingInteractionAndStalactiteLength 验证：
// 1) 沙子墙转为落方块时，挂在墙上的画会脱落并掉落物品；
// 2) 落方块落入画的占位格时，画会脱落并掉落物品；
// 3) 坠落石钟乳按锥体长度设置 HurtEntities 与 FallDamagePerDistance=max(6, length)。
func TestFallingBlockAndPaintingInteractionAndStalactiteLength(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s.testWorld().Close() })

	w := s.worldFor(world.DimensionOverworld)
	sand, ok := registry.BlockStateIDs["minecraft:sand"]
	if !ok {
		t.Fatal("minecraft:sand block state missing")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("minecraft:stone block state missing")
	}

	var variant1x1 int32 = -1
	for i := int32(0); i < int32(len(registry.SyncEntryNames("minecraft:painting_variant"))); i++ {
		pw, ph, ok := paintingVariantDimensions(i)
		if ok && pw == 1 && ph == 1 {
			variant1x1 = i
			break
		}
	}
	if variant1x1 < 0 {
		t.Fatal("no 1x1 painting variant found")
	}

	// 场景 A：画挂在 (20, 70, 20) 的沙子北面（面向北 Direction=2，占位格 (20, 70, 19)）
	w.SetBlock(20, 70, 20, sand)
	w.SetBlock(20, 69, 20, world.AirBlock)
	w.SetBlock(20, 70, 19, world.AirBlock)
	p1 := &paintingEntity{
		ID:        s.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       world.DimensionOverworld,
		X:         20,
		Y:         70,
		Z:         19,
		Direction: 2,
		Variant:   variant1x1,
	}
	s.entityMu.Lock()
	if s.paintings == nil {
		s.paintings = make(map[int32]*paintingEntity)
	}
	s.paintings[p1.ID] = p1
	s.entityMu.Unlock()

	if !s.tryStartFallingAt(w, world.DimensionOverworld, 20, 70, 20) {
		t.Fatal("expected sand at (20,70,20) to start falling")
	}
	s.entityMu.Lock()
	_, stillExists := s.paintings[p1.ID]
	s.entityMu.Unlock()
	if stillExists {
		t.Fatal("painting attached to falling sand wall should have popped off")
	}

	// 场景 B：画挂在石头墙 (30, 70, 30) 北面，占位格 (30, 70, 29)；沙子落入 (30, 70, 29) 后画应脱落。
	w.SetBlock(30, 70, 30, stone)
	w.SetBlock(30, 69, 29, stone)
	w.SetBlock(30, 70, 29, world.AirBlock)
	w.SetBlock(30, 71, 29, world.AirBlock)
	p2 := &paintingEntity{
		ID:        s.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       world.DimensionOverworld,
		X:         30,
		Y:         70,
		Z:         29,
		Direction: 2,
		Variant:   variant1x1,
	}
	fb := &fallingBlock{
		ID:    s.entityIDs.Add(1),
		UUID:  newEntityUUID(),
		Dim:   world.DimensionOverworld,
		X:     30.5,
		Y:     70.2,
		Z:     29.5,
		State: sand,
	}
	s.entityMu.Lock()
	s.paintings[p2.ID] = p2
	s.fallingBlocks[fb.ID] = fb
	s.entityMu.Unlock()

	for i := 0; i < 15; i++ {
		s.tickFallingBlocks()
	}
	if got := w.BlockAtNoLoad(30, 70, 29); got != sand {
		t.Fatalf("expected falling sand to land at (30,70,29), got state %d", got)
	}
	s.entityMu.Lock()
	_, p2Exists := s.paintings[p2.ID]
	s.entityMu.Unlock()
	if p2Exists {
		t.Fatal("painting occupied by landed falling sand should have popped off")
	}

	// 场景 C：长 8 格的石钟乳坠落，tip 实体应设置 HurtEntities=true 且 FallDamagePerDistance=8
	baseDrip, ok := registry.BlockStateIDs["minecraft:pointed_dripstone"]
	if !ok {
		t.Fatal("minecraft:pointed_dripstone missing")
	}
	tipState, ok := pointedDripstoneStateFor(baseDrip, pointedDripstoneThicknessTip, true, false)
	if !ok {
		t.Fatal("tip dripstone state missing")
	}
	midState, ok := pointedDripstoneStateFor(baseDrip, 3, true, false)
	if !ok {
		t.Fatal("middle dripstone state missing")
	}
	topY := 80
	for y := topY; y > topY-7; y-- {
		w.SetBlock(40, y, 40, midState)
	}
	w.SetBlock(40, topY-7, 40, tipState)
	s.spawnFallingStalactite(w, world.DimensionOverworld, 40, topY, 40, midState)

	foundTip := false
	s.entityMu.Lock()
	for _, f := range s.fallingBlocks {
		if int(f.X) == 40 && int(f.Z) == 40 && f.HurtEntities {
			foundTip = true
			if f.FallDamagePerDistance != 8 || f.FallDamageMax != 40 {
				s.entityMu.Unlock()
				t.Fatalf("stalactite length 8 damage = (%v, %v), want (8, 40)",
					f.FallDamagePerDistance, f.FallDamageMax)
			}
		}
	}
	s.entityMu.Unlock()
	if !foundTip {
		t.Fatal("expected falling stalactite tip with HurtEntities=true")
	}
}

// TestRavagerBreaksLeavesWhenMobGriefingEnabled 验证劫掠兽在 mobGriefing 开启时会破坏
// 碰撞盒水平外扩 0.2 格范围内的 #minecraft:leaves 方块，关闭时保留树叶。
func TestRavagerBreaksLeavesWhenMobGriefingEnabled(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	s, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	t.Cleanup(func() { _ = s.testWorld().Close() })

	w := s.worldFor(world.DimensionOverworld)
	leaves, ok := registry.BlockStateIDs["minecraft:oak_leaves"]
	if !ok {
		t.Fatal("minecraft:oak_leaves missing")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("minecraft:stone missing")
	}

	for x := 14; x <= 18; x++ {
		for z := 14; z <= 18; z++ {
			w.SetBlock(x, 63, z, stone)
			w.SetBlock(x, 64, z, world.AirBlock)
			w.SetBlock(x, 65, z, world.AirBlock)
		}
	}
	w.SetBlock(17, 65, 16, leaves)

	m := &mob{
		ID:     s.entityIDs.Add(1),
		UUID:   newEntityUUID(),
		Kind:   mobRavager,
		Dim:    world.DimensionOverworld,
		X:      16.5,
		Y:      64.0,
		Z:      16.5,
		Health: 100,
	}

	// 1) mobGriefing=false 时不破坏树叶
	s.rules.mobGriefing.Store(false)
	ctx := &aiContext{s: s, w: w, m: m, stats: mobKinds[mobRavager]}
	ravagerBreakLeaves(ctx)
	if len(ctx.q.witherBreaks) != 0 {
		t.Fatalf("expected 0 leaf breaks when mobGriefing=false, got %d", len(ctx.q.witherBreaks))
	}

	// 2) mobGriefing=true 时破坏树叶并生成 2001 破坏事件包
	s.rules.mobGriefing.Store(true)
	ravagerBreakLeaves(ctx)
	if len(ctx.q.witherBreaks) != 1 || ctx.q.witherBreaks[0].x != 17 || ctx.q.witherBreaks[0].y != 65 || ctx.q.witherBreaks[0].z != 16 {
		t.Fatalf("unexpected ravager leaf breaks: %+v", ctx.q.witherBreaks)
	}
	wantEvent := protocol.EncodeWorldEvent(2001, 17, 65, 16, int32(leaves), false)
	foundEvent := false
	for _, env := range ctx.q.envs {
		for _, pkt := range env.packets {
			if bytes.Equal(pkt, wantEvent) {
				foundEvent = true
			}
		}
	}
	if !foundEvent {
		t.Fatal("expected world event 2001 packet for broken leaves")
	}
}
