//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本批（issue #23–#48）修复的回归测试。只放“此前没有测试覆盖、且行为
// 容易回退”的用例，按功能分组。

// TestPlaceReplacesReplaceableBlock 验证在可替换方块（雪层）上放方块时
// 替换被点击方块本身，而不是放到它上方一格（原版
// BlockPlaceContext.getClickedPos + #minecraft:replaceable）。
func TestPlaceReplacesReplaceableBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 70, 70
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	snow, ok := registry.BlockStateIDs["minecraft:snow"]
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(groundY+1), float64(z)+0.5)
	if id, err := registry.ItemID("minecraft:stone"); err == nil {
		player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: id, Count: 1})
	} else {
		t.Fatal(err)
	}
	// 雪层放在脚下上方的格子；点击它的顶面。
	snowY := groundY + 1
	if !w.SetBlock(x, snowY, z, snow) {
		t.Fatal("放置雪层失败")
	}
	use := protocol.UseItemOn{X: x, Y: snowY, Z: z, CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Direction: 1}
	instance.handleUseItemOn(player, use)
	if got := w.BlockAt(x, snowY, z); got != stone {
		t.Fatalf("雪层上的石头没有替换雪层：方块 = %d, want stone(%d)", got, stone)
	}
	if got := w.BlockAt(x, snowY+1, z); got != world.AirBlock {
		t.Fatalf("石头被放到了雪层上方：方块 = %d, want air", got)
	}

	// 对照：点击不可替换方块（石头）的顶面时仍然放在上方一格。
	baseY := snowY + 1
	if !w.SetBlock(x, baseY, z, stone) {
		t.Fatal("放置石头失败")
	}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: playerStoneItemID(t), Count: 1})
	use = protocol.UseItemOn{X: x, Y: baseY, Z: z, CursorX: 0.5, CursorY: 1, CursorZ: 0.5, Direction: 1}
	instance.handleUseItemOn(player, use)
	if got := w.BlockAt(x, baseY, z); got != stone {
		t.Fatalf("点击石头顶面后石头被替换：%d", got)
	}
	if got := w.BlockAt(x, baseY+1, z); got != stone {
		t.Fatalf("点击石头顶面没有在上方放置：%d", got)
	}
}

// playerStoneItemID 返回石头物品 ID（测试辅助）。
func playerStoneItemID(t *testing.T) int32 {
	t.Helper()
	id, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// TestEffectCommandInstantHealth 验证 /effect give instant_health 立即治疗，
// 而不是只写入持续效果列表。
func TestEffectCommandInstantHealth(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"HealTarget"}
	instance, conn := joinServer(t, cfg, "HealTarget")
	defer conn.Close()
	processBarrier(t, conn)
	player := findSession(t, instance, "HealTarget")
	player.stateMu.Lock()
	player.health = 12
	player.stateMu.Unlock()

	sendChatCommand(t, conn, "/effect give HealTarget minecraft:instant_health 1 1")
	deadline := time.Now().Add(3 * time.Second)
	for {
		health, _, _ := player.healthStatus()
		if health == 20 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("/effect give instant_health 未立即治疗：health=%v", health)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if player.hasEffect(registry.MobEffectInstantHealth) {
		t.Fatal("瞬时效果不应留在持续效果列表里")
	}
}

// TestDamageCommandSuccessFeedback 验证 /damage 成功时返回原版风格的
// "Applied N damage to X"。
func TestDamageCommandSuccessFeedback(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"DamagerFeedback"}
	_, conn := joinServer(t, cfg, "DamagerFeedback")
	defer conn.Close()
	processBarrier(t, conn)

	sendChatCommand(t, conn, "/damage DamagerFeedback 4")
	expectSystemChat(t, conn, "Applied 4.0 damage to DamagerFeedback")
}

// TestScoreboardAddDisplayNameWithSpaces 验证 /scoreboard objectives add 的
// 显示名取剩余整段文本（带空格/引号/JSON 组件），且 players get 在记分项
// 不存在时报错。
func TestScoreboardAddDisplayNameWithSpaces(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Boarder"}
	instance, conn := joinServer(t, cfg, "Boarder")
	defer conn.Close()
	processBarrier(t, conn)

	waitObjective := func(name string) *scoreboardObjective {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			instance.scoreboardMu.Lock()
			objective := instance.objectives[name]
			instance.scoreboardMu.Unlock()
			if objective != nil || time.Now().After(deadline) {
				return objective
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	sendChatCommand(t, conn, `/scoreboard objectives add test_score dummy "Test Score"`)
	objective := waitObjective("test_score")
	if objective == nil {
		t.Fatal("带空格的显示名没有创建记分项")
	}
	if objective.display != "Test Score" {
		t.Fatalf("显示名 = %q, want %q", objective.display, "Test Score")
	}

	// JSON 文本组件显示名原样保留（引号不能被命令分词删除）。
	sendChatCommand(t, conn, `/scoreboard objectives add json_score dummy {"text":"JSON Score"}`)
	jsonObjective := waitObjective("json_score")
	if jsonObjective == nil || jsonObjective.display != `{"text":"JSON Score"}` {
		t.Fatalf("JSON 显示名未被保留：%+v", jsonObjective)
	}

	// players get：记分项不存在时必须报错（而不是静默返回 0）。
	sendChatCommand(t, conn, "/scoreboard players get Boarder missing_score")
	expectSystemChat(t, conn, "未知记分项")
}

// TestRedstoneSignalIgnitesTntBlock 验证 TNT 被红石信号（红石块相邻）
// 点燃：方块被移除并生成 80 tick 引信的点燃 TNT。
func TestRedstoneSignalIgnitesTntBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 90, 90
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	tnt, ok := registry.BlockStateIDs["minecraft:tnt"]
	if !ok {
		t.Fatal("缺少 TNT 方块状态")
	}
	redstone, ok := registry.BlockStateIDs["minecraft:redstone_block"]
	if !ok {
		t.Fatal("缺少红石块状态")
	}
	y := groundY + 1
	if !w.SetBlock(x, y, z, tnt) {
		t.Fatal("放置 TNT 失败")
	}
	// 红石块放到 TNT 旁边，然后触发与方块放置相同的红石邻域更新。
	if !w.SetBlock(x+1, y, z, redstone) {
		t.Fatal("放置红石块失败")
	}
	instance.updateRedstoneAround(world.DimensionOverworld, x+1, y, z)
	if got := w.BlockAt(x, y, z); got == tnt {
		t.Fatalf("红石信号没有点燃 TNT：方块 = %d", got)
	}
	instance.entityMu.Lock()
	count := len(instance.tnts)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("点燃的 TNT 实体数 = %d, want 1", count)
	}
}

// TestItemReplaceBlockRefreshesComparator 验证 /item replace block 写入容器
// 后会通知相邻比较器重新读取填充度（比较器被安排重算）。
func TestItemReplaceBlockRefreshesComparator(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 154, 123, 4)
	y := groundY + 1
	chest := registry.BlockStateIDs["minecraft:chest"]
	comparator, ok := registry.StateWithProps("minecraft:comparator", map[string]string{
		"facing": "west", "mode": "compare", "powered": "false",
	})
	if !ok {
		t.Fatal("缺少比较器状态")
	}
	w.SetBlock(154, y, 123, chest)
	w.SetBlock(155, y, 123, comparator)

	instance.handleCommand(player, "/item replace block 154 "+itoa(y)+" 123 0 with minecraft:stone 64")
	if !instance.hasRedstoneTick(world.DimensionOverworld, [3]int{155, y, 123}) {
		t.Fatal("写入容器后没有为相邻比较器安排输出刷新")
	}
}

// itoa 是测试用的十进制转换（避免额外依赖）。
func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var digits [12]byte
	index := len(digits)
	for value > 0 {
		index--
		digits[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		digits[index] = '-'
	}
	return string(digits[index:])
}

// TestKnockbackResistance 验证 knockback_resistance 衰减：铁傀儡（1.0）不被
// 普通近战击退，僵尸仍会被击退。
func TestKnockbackResistance(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 40, 40, 8)
	golem := instance.addMob(world.DimensionOverworld, mobIronGolem, 41.5, float64(groundY+1), 40.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 42.5, float64(groundY+1), 40.5)
	if golem == nil || zombie == nil {
		t.Fatal("生成生物失败")
	}
	instance.entityMu.Lock()
	golemX, golemZ := golem.X, golem.Z
	zombieX, zombieZ := zombie.X, zombie.Z
	if packet := instance.knockbackMob(golem, 40.5, 40.5, 0.4); packet != nil {
		t.Fatal("击退抗性 1.0 的铁傀儡不应产生位置同步包")
	}
	if packet := instance.knockbackMob(zombie, 41.5, 40.5, 0.4); packet == nil {
		t.Fatal("僵尸应被击退")
	}
	instance.entityMu.Unlock()
	if golem.X != golemX || golem.Z != golemZ {
		t.Fatalf("铁傀儡被击退：(%v,%v) → (%v,%v)", golemX, golemZ, golem.X, golem.Z)
	}
	if zombie.X == zombieX && zombie.Z == zombieZ {
		t.Fatal("僵尸没有被击退")
	}
}

// TestSweepWithoutEnchantment 验证未附魔的剑也能触发基础横扫（1 点伤害）。
func TestSweepWithoutEnchantment(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 60, 60, 6)
	mainTarget := instance.addMob(world.DimensionOverworld, mobZombie, 60.5, float64(groundY+1), 60.5)
	other := instance.addMob(world.DimensionOverworld, mobZombie, 61.1, float64(groundY+1), 60.5)
	if mainTarget == nil || other == nil {
		t.Fatal("生成生物失败")
	}
	sword, err := item.FromName("minecraft:iron_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	player := trialChamberTestPlayer(t, instance, 58.5, float64(groundY+1), 60.5)
	instance.applySweepAttack(player, sword, world.DimensionOverworld, mainTarget.ID,
		mainTarget.X, mainTarget.Y, mainTarget.Z, 58.5, 60.5, playerMeleeDamage(player), 1.0, false)
	instance.entityMu.Lock()
	otherHealth := other.Health
	mainHealth := mainTarget.Health
	instance.entityMu.Unlock()
	// 未附魔剑的 sweeping_damage_ratio 为 0：横扫伤害 = 1 × 蓄力 = 1。
	if want := mobKinds[mobZombie].health - 1; otherHealth != want {
		t.Fatalf("附近生物生命 = %v, want %v（未附魔剑的横扫应为 1 点伤害）", otherHealth, want)
	}
	if mainHealth != mobKinds[mobZombie].health {
		t.Fatalf("横扫不应伤害主目标：%v", mainHealth)
	}
}

// TestOcelotTrustingMetadataIsBoolean 验证豹猫索引 17 使用 Boolean 类型
// （0x08），而不是 TamableAnimal 的 Byte（0x00）。
func TestOcelotTrustingMetadataIsBoolean(t *testing.T) {
	instance := newHopperTestServer(t)
	ocelot := instance.addMob(world.DimensionOverworld, mobOcelot, 20.5, 100, 20.5)
	if ocelot == nil {
		t.Fatal("生成豹猫失败")
	}
	instance.entityMu.Lock()
	ocelot.Trusting = true
	packets := mobMetadataPackets(ocelot)
	instance.entityMu.Unlock()
	found := false
	for _, packet := range packets {
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatal(err)
		}
		if _, next, err := protocol.DecodeVarInt(packet[offset:]); err != nil {
			t.Fatal(err)
		} else {
			offset += next
		}
		index := packet[offset]
		offset++
		dataType, next, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += next
		if index != protocol.EntityMetadataOcelotTrustingIndex {
			continue
		}
		found = true
		if dataType != 8 {
			t.Fatalf("豹猫索引 17 元数据类型 = %d, want 8(Boolean)", dataType)
		}
		if len(packet) <= offset || packet[offset] != 1 {
			t.Fatalf("豹猫信任值未同步为 true：%v", packet[offset:])
		}
	}
	if !found {
		t.Fatal("豹猫元数据没有包含索引 17（DATA_TRUSTING）")
	}
}

// TestFallDeathMessageText 验证摔落死亡消息使用
// death.fell.accident.generic（"%s fell from a high place"），而不是
// "was slain by a fall"。
func TestFallDeathMessageText(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Faller")
	defer conn.Close()
	processBarrier(t, conn)
	player := findSession(t, instance, "Faller")
	x, y, z, _, _ := player.playerPosition()
	player.stateMu.Lock()
	player.health = 1
	player.stateMu.Unlock()
	// 模拟从 25 格高处落下：下落起点在当前位置上方 25 格。
	player.setPlayerPosition(x, y, z, 0, 0)
	player.airborne.Store(true)
	player.fallStartY = y + 25
	player.updateFallState(instance.testWorld(), x, y, z)
	if !player.isDead() {
		t.Fatalf("25 格摔落没有致死：health=%v", func() float32 { h, _, _ := player.healthStatus(); return h }())
	}
	expectSystemChat(t, conn, "fell from a high place")
}

// TestSessionOutputSpillKeepsOrder 验证写队列溢出时进入有界溢出缓冲并保持
// FIFO 顺序（突发广播不再直接断开连接）。
func TestSessionOutputSpillKeepsOrder(t *testing.T) {
	output := &sessionOutput{
		session:  &session{},
		messages: make(chan outboundMessage, 2),
	}
	frames := make([][]byte, 6)
	for i := range frames {
		frames[i] = []byte{byte(i)}
	}
	for _, frame := range frames {
		if err := output.enqueue(frame); err != nil {
			t.Fatalf("enqueue(%v) 失败：%v", frame, err)
		}
	}
	if output.closed.Load() {
		t.Fatal("突发入队不应直接关闭输出")
	}
	// 先取主队列中的两帧，再取溢出缓冲，顺序必须与入队一致。
	var got [][]byte
	for i := 0; i < 2; i++ {
		select {
		case message := <-output.messages:
			got = append(got, message.frame)
		default:
			t.Fatalf("主队列第 %d 帧缺失", i)
		}
	}
	spill := output.takeSpill(len(frames))
	if len(spill) != 4 {
		t.Fatalf("溢出缓冲消息数 = %d, want 4", len(spill))
	}
	for _, message := range spill {
		got = append(got, message.frame)
	}
	for i, frame := range frames {
		if len(got[i]) != 1 || got[i][0] != frame[0] {
			t.Fatalf("第 %d 帧 = %v, want %v（FIFO 顺序被打乱）", i, got[i], frame)
		}
	}
}
