//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestTridentImpalingDamagesAquaticMobs 验证穿刺对
// minecraft:sensitive_to_impaling 目标每级 +2.5 伤害。
func TestTridentImpalingDamagesAquaticMobs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Impaler")
	defer conn.Close()
	player := findSession(t, instance, "Impaler")
	if typeID, ok := instance.mobTypeIDs[mobDrowned]; !ok ||
		!registry.EntityTypeInTag("minecraft:sensitive_to_impaling", typeID) {
		t.Skip("drowned is not in sensitive_to_impaling")
	}
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	drowned := instance.addMob(world.DimensionOverworld, mobDrowned, spawnX, spawnY, spawnZ+2)
	if drowned == nil {
		t.Fatal("生成测试溺尸失败")
	}
	instance.entityMu.Lock()
	drowned.Health = 30
	instance.entityMu.Unlock()
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 8, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.entityMu.Lock()
	arrow.Impaling = 1
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	health := drowned.Health
	instance.entityMu.Unlock()
	if health != 30-10.5 {
		t.Fatalf("drowned health after impaling = %v, want %v", health, 30-10.5)
	}
}

// TestTridentLoyaltyReturnsToOwner 验证忠诚三叉戟命中后返回并恢复物品。
func TestTridentLoyaltyReturnsToOwner(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Loyal")
	defer conn.Close()
	player := findSession(t, instance, "Loyal")
	x, y, z, _, _ := player.playerPosition()
	trident, err := item.FromName("minecraft:trident", 1)
	if err != nil {
		t.Fatal(err)
	}
	arrow := instance.spawnProjectile(world.DimensionOverworld, x+2, y+1, z,
		0, 0, 0, tridentThrowDamage, player.entityID, 0, false, 0,
		instance.tridentTypeID, trident.ItemID, "a trident")
	if arrow == nil {
		t.Fatal("spawnProjectile returned nil")
	}
	instance.entityMu.Lock()
	arrow.Loyalty = 1
	arrow.DealtDamage = true
	arrow.ItemStack = trident
	arrow.NoDrop = true
	instance.entityMu.Unlock()
	for i := 0; i < 80; i++ {
		instance.tickArrows([]*session{player})
	}
	found := false
	for _, slot := range player.inventory.Slots() {
		if slot.ItemID == trident.ItemID && slot.Count == 1 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("loyalty trident did not return to owner inventory")
	}
	instance.entityMu.Lock()
	remaining := len(instance.arrows)
	instance.entityMu.Unlock()
	if remaining != 0 {
		t.Fatalf("returning trident still in flight: %d", remaining)
	}
}

// TestTridentChannelingStrikesLightning 验证引雷在雷暴命中时生成闪电。
func TestTridentChannelingStrikesLightning(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Channeler")
	defer conn.Close()
	player := findSession(t, instance, "Channeler")
	if !instance.lightningEnabled {
		t.Skip("lightning disabled")
	}
	instance.weatherMu.Lock()
	instance.weather.thundering = true
	instance.weatherMu.Unlock()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 8, player.entityID, 0, false, 0)
	if arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.entityMu.Lock()
	arrow.Channeling = true
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	instance.entityMu.Lock()
	bolts := len(instance.lightningBolts)
	instance.entityMu.Unlock()
	if bolts == 0 {
		t.Fatal("channeling did not spawn lightning")
	}
}

func TestTridentRiptideLaunchesWithoutProjectile(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Riptide")
	defer conn.Close()
	player := findSession(t, instance, "Riptide")
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	w.SetBlock(int(x), int(y), int(z), world.WaterBlock)
	player.setPlayerPosition(x, y, z, 0, 0)
	trident, err := item.FromName("minecraft:trident", 1)
	if err != nil {
		t.Fatal(err)
	}
	trident = trident.WithEnchantment(enchants().riptide, 1)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, trident)
	player.tridentSlot = slot
	player.tridentItemID = trident.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)
	instance.firePlayerTrident(player)
	instance.entityMu.Lock()
	count := len(instance.arrows)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("riptide spawned %d projectiles", count)
	}
	if got := player.inventory.Get(slot); got.ItemID != trident.ItemID || got.Count != 1 {
		t.Fatalf("riptide consumed trident: %+v", got)
	}
}

// c2CollectSoundIDs 从离线测试会话缓冲里提取全部 Sound Effect 音效 ID。
func c2CollectSoundIDs(t *testing.T, buf *bytes.Buffer) []int32 {
	t.Helper()
	var ids []int32
	for _, packet := range f22CombatReadPackets(t, buf) {
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDSoundEffect {
			continue
		}
		ids = append(ids, decodeSoundEffectID(t, packet))
	}
	return ids
}

// TestC2TridentThrowAndRiptideSounds 验证三叉戟使用对应注册表音效：
// 普通投掷播放 item.trident.throw（不再误用箭矢音效）；激流按等级播放
// item.trident.riptide_1/2/3（修复此前查询不存在的 item.trident.riptide
// 导致激流无音效的问题）。
func TestC2TridentThrowAndRiptideSounds(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 24)
	feet := float64(floor + 1)

	// 普通投掷。
	var throwBuf bytes.Buffer
	thrower := newOfflineTestSession(t, instance, "C2TridentThrowSound", 31, &throwBuf)
	thrower.setPlayerPosition(40.5, feet, 40.5, 0, 0)
	trident := testStack(t, "minecraft:trident", 1)
	slot := thrower.selectedHotbarSlot()
	thrower.inventory.Set(slot, trident)
	thrower.tridentSlot = slot
	thrower.tridentItemID = trident.ItemID
	thrower.tridentStart = time.Now().Add(-2 * time.Second)
	instance.firePlayerTrident(thrower)
	if ids := c2CollectSoundIDs(t, &throwBuf); !containsInt32(ids, instance.soundTridentThrow) {
		t.Fatalf("三叉戟投掷音效 = %v, want %d (item.trident.throw)", ids, instance.soundTridentThrow)
	}

	// 激流 II：应在水中弹射并播放对应等级音效。
	var riptideBuf bytes.Buffer
	player := newOfflineTestSession(t, instance, "C2TridentRiptideSound", 32, &riptideBuf)
	player.setPlayerPosition(40.5, feet, 40.5, 0, 0)
	instance.testWorld().SetBlock(40, floor+1, 40, world.WaterBlock)
	riptide := testStack(t, "minecraft:trident", 1).WithEnchantment(enchants().riptide, 2)
	player.inventory.Set(slot, riptide)
	player.tridentSlot = slot
	player.tridentItemID = riptide.ItemID
	player.tridentStart = time.Now().Add(-2 * time.Second)
	instance.firePlayerTrident(player)
	if ids := c2CollectSoundIDs(t, &riptideBuf); !containsInt32(ids, instance.soundTridentRiptide2) {
		t.Fatalf("激流 II 音效 = %v, want %d (item.trident.riptide_2)", ids, instance.soundTridentRiptide2)
	}
}

// TestC2TridentReturnAndHitSounds 验证忠诚三叉戟开始返回时向附近玩家广播
// item.trident.return，命中方块移除时广播 item.trident.hit_ground。
func TestC2TridentReturnAndHitSounds(t *testing.T) {
	instance := newHopperTestServer(t)
	floor := hopperTestPad(t, instance, 40, 40, 16)
	feet := float64(floor + 1)
	var buf bytes.Buffer
	player := newOfflineTestSession(t, instance, "C2TridentReturnSound", 33, &buf)
	player.setPlayerPosition(40.5, feet, 40.5, 0, 0)

	// 忠诚返回：命中后下一 tick 开始返回，应播放 return 音效。
	trident := testStack(t, "minecraft:trident", 1)
	arrow := instance.spawnProjectile(world.DimensionOverworld, 42.5, feet+1, 40.5,
		0, 0, 0, tridentThrowDamage, player.entityID, 0, false, 0,
		instance.tridentTypeID, trident.ItemID, "a trident")
	if arrow == nil {
		t.Fatal("spawnProjectile 返回 nil")
	}
	instance.entityMu.Lock()
	arrow.Loyalty = 1
	arrow.DealtDamage = true
	arrow.ItemStack = trident
	arrow.NoDrop = true
	instance.entityMu.Unlock()
	instance.tickArrows([]*session{player})
	if ids := c2CollectSoundIDs(t, &buf); !containsInt32(ids, instance.soundTridentReturn) {
		t.Fatalf("忠诚三叉戟返回音效 = %v, want %d (item.trident.return)", ids, instance.soundTridentReturn)
	}

	// 命中方块：三叉戟向下落地并移除时播放 hit_ground 音效。
	buf.Reset()
	falling := instance.spawnProjectile(world.DimensionOverworld, 42.5, feet+2, 40.5,
		0, -2, 0, tridentThrowDamage, 0, 0, false, 0,
		instance.tridentTypeID, trident.ItemID, "a trident")
	if falling == nil {
		t.Fatal("spawnProjectile 返回 nil")
	}
	var hitGroundIDs []int32
	for i := 0; i < 8 && !containsInt32(hitGroundIDs, instance.soundTridentHitGround); i++ {
		instance.tickArrows([]*session{player})
		hitGroundIDs = append(hitGroundIDs, c2CollectSoundIDs(t, &buf)...)
	}
	if !containsInt32(hitGroundIDs, instance.soundTridentHitGround) {
		t.Fatalf("三叉戟落地音效 = %v, want %d (item.trident.hit_ground)", hitGroundIDs, instance.soundTridentHitGround)
	}
}

func containsInt32(values []int32, want int32) bool {
	for _, v := range values {
		if v == want {
			return true
		}
	}
	return false
}
