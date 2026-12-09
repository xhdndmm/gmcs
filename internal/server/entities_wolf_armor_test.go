//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 狼铠（1.20.5+）行为测试：装备/剪刀取回、完全吸收伤害与耐久消耗、
// 穿透 bypasses_wolf_armor 的伤害、耐久耗尽后损坏、以及 entities.json 持久化。

// wolfArmorStack 返回一个全新的狼铠堆栈（数量 1）。
func wolfArmorStack(t *testing.T) item.Stack {
	t.Helper()
	stack, err := item.FromName(wolfArmorItemName, 1)
	if err != nil {
		t.Fatalf("缺少 %s: %v", wolfArmorItemName, err)
	}
	return stack
}

// wolfArmorItemID 返回狼铠的注册表物品 ID。
func wolfArmorItemID(t *testing.T) int32 {
	t.Helper()
	id, err := registry.ItemID(wolfArmorItemName)
	if err != nil {
		t.Fatalf("缺少 %s: %v", wolfArmorItemName, err)
	}
	return id
}

// spawnArmorTestWolf 在玩家旁 2.5 格生成一只成年狼，并清出一块平地
// （近战判定要求视线通畅、脚下有可站立方块）。
func spawnArmorTestWolf(t *testing.T, instance *Server, player *session) *mob {
	t.Helper()
	px, py, pz, _, _ := player.playerPosition()
	baseX, baseY, baseZ := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	flattenTestArea(instance, baseX, baseY, baseZ, 4)
	wolf := instance.addMob(world.DimensionOverworld, mobWolf,
		float64(baseX)+2.5, float64(baseY), float64(baseZ)+0.5)
	if wolf == nil {
		t.Fatal("生成狼失败")
	}
	wolf.Tamed = true
	wolf.Owner = player.name
	return wolf
}

// wolfBodyArmor 返回当前 body 槽装备（读锁内拷贝）。
func wolfBodyArmor(instance *Server, wolf *mob) item.Stack {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return wolf.Equipment[protocol.EquipmentBody]
}

// armorTestItems 返回当前掉落的指定物品数量（读锁内统计）。
func armorTestItems(instance *Server, itemID int32) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, entity := range instance.items {
		if entity.Stack.ItemID == itemID {
			count++
		}
	}
	return count
}

// TestWolfArmorEquipAndShearRemoval 验证主人给已驯服狼装备狼铠（消耗 1 个），
// 以及主人手持剪刀右键取下狼铠（掉落物 + 剪刀耐久 -1）；潜行时原版不会剪取。
func TestWolfArmorEquipAndShearRemoval(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfArmorOwner")
	player := activeSession(t, instance, "WolfArmorOwner")
	wolf := spawnArmorTestWolf(t, instance, player)
	slot := player.selectedHotbarSlot()

	player.inventory.Set(slot, wolfArmorStack(t))
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: wolf.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	equipped := wolfBodyArmor(instance, wolf)
	if name, _ := registry.ItemName(equipped.ItemID); name != wolfArmorItemName {
		t.Fatalf("body 槽装备 = %q", name)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("装备后狼铠未从手中消耗: %+v", got)
	}
	// 已装备时第二件狼铠不能覆盖（原版要求 body 槽为空）。
	wolf.Equipment[protocol.EquipmentBody] = item.Stack{
		ItemID: equipped.ItemID, Count: 1, Damage: 5,
	}
	player.inventory.Set(slot, wolfArmorStack(t))
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: wolf.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := wolfBodyArmor(instance, wolf); got.Damage != 5 {
		t.Fatalf("已装备的狼铠被覆盖: damage=%d", got.Damage)
	}
	if got := player.inventory.Get(slot); got.IsEmpty() {
		t.Fatal("被拒绝的装备仍然消耗了狼铠")
	}

	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatalf("缺少剪刀: %v", err)
	}
	player.inventory.Set(slot, shears)
	// 潜行时原版 Entity.interact 不走 attemptToShearEquipment。
	player.sneaking = true
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: wolf.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := wolfBodyArmor(instance, wolf); got.IsEmpty() {
		t.Fatal("潜行时不应剪下狼铠")
	}
	player.sneaking = false
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: wolf.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if got := wolfBodyArmor(instance, wolf); !got.IsEmpty() {
		t.Fatalf("剪刀右键后 body 槽仍为 %+v", got)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("剪刀耐久损耗 = %d, want 1", got)
	}
	if got := armorTestItems(instance, wolfArmorItemID(t)); got != 1 {
		t.Fatalf("取下的狼铠掉落数量 = %d, want 1", got)
	}
}

// TestWolfArmorEquipRejected 验证未驯服狼、幼年狼、他人驯服的狼和非狼生物
// 都不能装备狼铠，且物品不被消耗。
func TestWolfArmorEquipRejected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfArmorReject")
	player := activeSession(t, instance, "WolfArmorReject")
	slot := player.selectedHotbarSlot()
	wolf := spawnArmorTestWolf(t, instance, player)

	attempt := func(target *mob) {
		t.Helper()
		player.inventory.Set(slot, wolfArmorStack(t))
		instance.handleInteract(player, protocol.InteractDetails{
			TargetID: target.ID, Action: protocol.InteractActionInteract, Hand: 0,
		})
		if got := player.inventory.Get(slot); got.IsEmpty() {
			t.Fatalf("拒绝装备时不应消耗狼铠（生物 %d）", target.Kind)
		}
	}

	wolf.Tamed = false
	wolf.Owner = ""
	attempt(wolf)
	if got := wolfBodyArmor(instance, wolf); !got.IsEmpty() {
		t.Fatalf("未驯服狼装备了狼铠: %+v", got)
	}

	wolf.Tamed = true
	wolf.Owner = "SomeoneElse"
	attempt(wolf)
	if got := wolfBodyArmor(instance, wolf); !got.IsEmpty() {
		t.Fatalf("非主人给狼装备了狼铠: %+v", got)
	}

	wolf.Owner = player.name
	wolf.Baby = true
	attempt(wolf)
	if got := wolfBodyArmor(instance, wolf); !got.IsEmpty() {
		t.Fatalf("幼年狼装备了狼铠: %+v", got)
	}

	px, py, pz, _, _ := player.playerPosition()
	cow := instance.addMob(world.DimensionOverworld, mobCow, px+1.5, py, pz+0.5)
	if cow == nil {
		t.Fatal("生成牛失败")
	}
	attempt(cow)
	if got := cow.Equipment[protocol.EquipmentBody]; !got.IsEmpty() {
		t.Fatalf("牛装备了狼铠: %+v", got)
	}
}

// TestWolfArmorAbsorbsDamage 验证装备狼铠后原版语义：伤害被完全吸收
// （生命值不变），耐久按 ceil(伤害) 消耗；生物互殴与玩家近战两条路径一致。
func TestWolfArmorAbsorbsDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfArmorAbsorb")
	player := activeSession(t, instance, "WolfArmorAbsorb")
	wolf := spawnArmorTestWolf(t, instance, player)
	if registry.DamageTypeInTag("minecraft:bypasses_wolf_armor", instance.mobAttackDamageTypeID) {
		t.Fatal("mob_attack 不应在 bypasses_wolf_armor 标签内")
	}
	wolf.Equipment[protocol.EquipmentBody] = wolfArmorStack(t)
	wolf.HurtCooldown = 0

	// 生物互殴路径：damageMobFrom 是生物受伤的唯一入口。
	var env mobEnvironment
	instance.entityMu.Lock()
	absorbed := instance.damageMob(wolf, 5.5, instance.mobAttackDamageTypeID, &env)
	health := wolf.Health
	damage := wolf.Equipment[protocol.EquipmentBody].Damage
	instance.entityMu.Unlock()
	if !absorbed {
		t.Fatal("狼铠未吸收生物攻击伤害")
	}
	if health != mobKinds[mobWolf].health {
		t.Fatalf("被吸收的伤害仍然扣血: health=%v", health)
	}
	if want := int32(math.Ceil(5.5)); damage != want {
		t.Fatalf("狼铠耐久损耗 = %d, want %d", damage, want)
	}

	// 玩家近战路径（handleAttack 自行结算生命值）。
	instance.entityMu.Lock()
	wolf.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.handleAttack(player, wolf.ID)
	instance.entityMu.Lock()
	health = wolf.Health
	damage = wolf.Equipment[protocol.EquipmentBody].Damage
	instance.entityMu.Unlock()
	if health != mobKinds[mobWolf].health {
		t.Fatalf("近战伤害未被狼铠吸收: health=%v", health)
	}
	if damage <= int32(math.Ceil(5.5)) {
		t.Fatalf("近战后狼铠耐久未增加: %d", damage)
	}
}

// TestWolfArmorBypassedDamageType 验证 bypasses_wolf_armor 标签内的伤害
// （溺水/魔法/围仒等）照常扣血且不消耗狼铠耐久；而摔落、着火等
// “绕过其他护甲”的伤害仍被狼铠吸收（与 1.21.11 标签一致）。
func TestWolfArmorBypassedDamageType(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfArmorBypass")
	player := activeSession(t, instance, "WolfArmorBypass")
	wolf := spawnArmorTestWolf(t, instance, player)
	if !registry.DamageTypeInTag("minecraft:bypasses_wolf_armor", instance.drownDamageTypeID) {
		t.Fatal("drown 伤害类型应在 bypasses_wolf_armor 标签内")
	}
	if registry.DamageTypeInTag("minecraft:bypasses_wolf_armor", instance.fallDamageTypeID) {
		t.Fatal("fall 伤害类型不应在 bypasses_wolf_armor 标签内（原版仍被狼铠吸收）")
	}
	wolf.Equipment[protocol.EquipmentBody] = wolfArmorStack(t)
	wolf.HurtCooldown = 0

	var env mobEnvironment
	instance.entityMu.Lock()
	damaged := instance.damageMob(wolf, 3, instance.drownDamageTypeID, &env)
	health := wolf.Health
	damage := wolf.Equipment[protocol.EquipmentBody].Damage
	instance.entityMu.Unlock()
	if !damaged {
		t.Fatal("溺水伤害未生效")
	}
	wantHealth := mobKinds[mobWolf].health - 3
	if health != wantHealth {
		t.Fatalf("穿透伤害后 health = %v, want %v", health, wantHealth)
	}
	if damage != 0 {
		t.Fatalf("穿透伤害消耗了狼铠耐久: %d", damage)
	}

	// 摔落伤害不在标签内：狼铠仍完全吸收。
	instance.entityMu.Lock()
	wolf.HurtCooldown = 0
	instance.damageMob(wolf, 4, instance.fallDamageTypeID, &env)
	health = wolf.Health
	damage = wolf.Equipment[protocol.EquipmentBody].Damage
	instance.entityMu.Unlock()
	if health != wantHealth {
		t.Fatalf("摔落伤害未被狼铠吸收: health = %v, want %v", health, wantHealth)
	}
	if damage != 4 {
		t.Fatalf("摔落伤害后狼铠耐久损耗 = %d, want 4", damage)
	}
}

// TestWolfArmorBreaksWhenDurabilityExhausted 验证耐久耗尽后铠甲损坏移除
// （原版：破甲的那一击仍被完全吸收，铠甲消失且不掉落）。
func TestWolfArmorBreaksWhenDurabilityExhausted(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "WolfArmorBreak")
	player := activeSession(t, instance, "WolfArmorBreak")
	wolf := spawnArmorTestWolf(t, instance, player)
	armor := wolfArmorStack(t)
	limit, ok := registry.MaxDamage(armor.ItemID)
	if !ok {
		t.Fatal("狼铠缺少耐久数据")
	}
	armor.Damage = limit - 3
	instance.entityMu.Lock()
	wolf.Equipment[protocol.EquipmentBody] = armor
	wolf.HurtCooldown = 0
	instance.entityMu.Unlock()

	var env mobEnvironment
	instance.entityMu.Lock()
	instance.damageMob(wolf, 5, instance.mobAttackDamageTypeID, &env)
	health := wolf.Health
	remaining := wolf.Equipment[protocol.EquipmentBody]
	instance.entityMu.Unlock()
	if health != mobKinds[mobWolf].health {
		t.Fatalf("破甲的一击仍然扣血: health=%v", health)
	}
	if !remaining.IsEmpty() {
		t.Fatalf("耐久耗尽的狼铠仍然装备着: %+v", remaining)
	}
	if got := armorTestItems(instance, wolfArmorItemID(t)); got != 0 {
		t.Fatalf("损坏的狼铠不应掉落，掉落数量 = %d", got)
	}

	// 铠甲消失后伤害恢复正常结算。
	instance.entityMu.Lock()
	wolf.HurtCooldown = 0
	instance.entityMu.Unlock()
	instance.entityMu.Lock()
	instance.damageMob(wolf, 2, instance.mobAttackDamageTypeID, &env)
	health = wolf.Health
	instance.entityMu.Unlock()
	if want := mobKinds[mobWolf].health - 2; health != want {
		t.Fatalf("无甲后 health = %v, want %v", health, want)
	}
}

// TestWolfArmorPersistence 验证狼铠随 entities.json 保存与恢复：body 槽物品
// 与耐久损耗、驯服归属都保留。
func TestWolfArmorPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	spawnX, spawnY, spawnZ := first.spawnPositionFor(world.DimensionOverworld)
	wolf := first.addMob(world.DimensionOverworld, mobWolf, spawnX+1, spawnY, spawnZ)
	if wolf == nil {
		t.Fatal("生成狼失败")
	}
	wolf.Tamed = true
	wolf.Sitting = true
	wolf.Owner = "WolfArmorStore"
	wolf.PersistenceRequired = true
	armor := wolfArmorStack(t)
	armor.Damage = 12
	wolf.Equipment[protocol.EquipmentBody] = armor

	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfg.WorldDir, entityFileName)); err != nil {
		t.Fatalf("expected %s to be written: %v", entityFileName, err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	restored := make([]*mob, 0, len(second.mobs))
	for _, restoredMob := range second.mobs {
		restored = append(restored, restoredMob)
	}
	second.entityMu.Unlock()
	if len(restored) != 1 {
		t.Fatalf("expected 1 restored mob, got %d", len(restored))
	}
	got := restored[0]
	if !got.Tamed || got.Owner != "WolfArmorStore" {
		t.Fatalf("驯服状态未恢复: tamed=%v owner=%q", got.Tamed, got.Owner)
	}
	name, _ := registry.ItemName(got.Equipment[protocol.EquipmentBody].ItemID)
	if name != wolfArmorItemName {
		t.Fatalf("恢复后的 body 槽物品 = %q", name)
	}
	if damage := got.Equipment[protocol.EquipmentBody].Damage; damage != 12 {
		t.Fatalf("恢复后的狼铠耐久损耗 = %d, want 12", damage)
	}
}
