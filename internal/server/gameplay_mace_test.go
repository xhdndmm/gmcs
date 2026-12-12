//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// TestMaceSmashBonusDamageCurve 验证重锤下落攻击的额外伤害分段公式
// （1.21.11 MaceItem：前 3 格每格 4 点、之后 5 格每格 2 点、之后每格 1 点）。
func TestMaceSmashBonusDamageCurve(t *testing.T) {
	cases := []struct {
		fall float64
		want float32
	}{
		{0, 0},   // 未下落
		{1.5, 0}, // 原版要求下落距离严格大于 1.5 格
		{2, 8},   // 前 3 格：每格 4 点
		{3, 12},
		{4, 14}, // 之后 5 格：每格 2 点
		{8, 22},
	}
	for _, tc := range cases {
		if got := maceSmashBonusDamage(tc.fall); got != tc.want {
			t.Errorf("maceSmashBonusDamage(%v) = %v, want %v", tc.fall, got, tc.want)
		}
	}
}

// TestMaceSmashBonusDamageHasNoCap 验证落距超过 8 格后加成仍按每格 1 点继续
// 增长：原版 Mace 条目明确下落攻击可累计的伤害没有上限，因此这里不设封顶。
func TestMaceSmashBonusDamageHasNoCap(t *testing.T) {
	previous := maceSmashBonusDamage(8)
	for fall := 9.0; fall <= 40; fall++ {
		bonus := maceSmashBonusDamage(fall)
		if want := 22 + float32(fall-8); bonus != want {
			t.Fatalf("落距 %v 的加成 = %v, want %v", fall, bonus, want)
		}
		if bonus <= previous {
			t.Fatalf("落距 %v 的加成 %v 未超过上一格的 %v（原版无上限）", fall, bonus, previous)
		}
		previous = bonus
	}
}

// maceTestArena 生成测试服务器、清出一块平地，并让玩家手持指定物品站在
// 地面中央；返回的 px/py/pz 是玩家站位（生物生成与击退断言的基准）。
func maceTestArena(t *testing.T, playerName, itemName string) (instance *Server, player *session, px, py, pz float64) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ = joinServer(t, cfg, playerName)
	// 固定为夜晚：白天阳光下亡灵会着火，干扰生命值断言。
	instance.worldAge.Store(worldNightStart)
	player = findSession(t, instance, playerName)
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, itemName), Count: 1})

	px, py, pz, _, _ = player.playerPosition()
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	baseY := int(math.Floor(py)) - 1
	// 击退要求目标列有可站立地面：铺一层石头并清空上方空气。
	for dx := -4; dx <= 4; dx++ {
		for dz := -2; dz <= 6; dz++ {
			instance.testWorld().SetBlock(baseX+dx, baseY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 8; dy++ {
				instance.testWorld().SetBlock(baseX+dx, baseY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	return instance, player, px, py, pz
}

// TestMaceSmashAttackDamageAndFallReset 验证手持重锤下落 2 格攻击时伤害为
// (基础 6 + 落距加成 8) × 暴击 1.5 = 21，且命中后下落起点重置到攻击高度
// （原版下落攻击命中会把 fallDistance 归零，命中前累计的摔落伤害不再结算）。
func TestMaceSmashAttackDamageAndFallReset(t *testing.T) {
	instance, player, px, py, pz := maceTestArena(t, "Smasher", "minecraft:mace")
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+1)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	player.fallStartY = py + 2
	player.airborne.Store(true)
	if fall := player.playerFallDistance(py); math.Abs(fall-2) > 1e-9 {
		t.Fatalf("下落距离 = %v, want 2", fall)
	}

	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	// 21 点伤害超过僵尸的 20 点生命，生命值被夹到 0。
	if want := max(mobKinds[mobZombie].health-21, 0); health != want {
		t.Fatalf("下落攻击后僵尸生命 = %v, want %v", health, want)
	}
	if player.fallStartY != py {
		t.Fatalf("命中后下落起点 = %v, want %v（落地重置）", player.fallStartY, py)
	}
	if !player.airborne.Load() {
		t.Fatal("命中后玩家仍在下落，不应被标记为着地")
	}
}

// TestMaceSmashAttackKnockback 验证下落攻击的击退强于普通攻击，并把命中点
// 周围 2.5 格内的其他生物一起推开（原版下落攻击的击退范围与 >5 格时的强化）。
func TestMaceSmashAttackKnockback(t *testing.T) {
	instance, player, px, py, pz := maceTestArena(t, "Slam", "minecraft:mace")
	target := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+1)
	neighbor := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz+2.5)
	if target == nil || neighbor == nil {
		t.Fatal("生成僵尸失败")
	}
	// 落距 6 格（> 5 格）：基础击退 0.4 + 强化击退 1.2 = 1.6 格。
	// 落距 6 格的下落攻击伤害会直接击杀僵尸（(4+16)×1.5 = 30 > 20），
	// 因此先把生命值调高，让击退与附近击退可以被观测。
	instance.entityMu.Lock()
	target.Health = 200
	neighbor.Health = 200
	instance.entityMu.Unlock()
	player.fallStartY = py + 6
	player.airborne.Store(true)

	instance.handleAttack(player, target.ID)
	instance.entityMu.Lock()
	targetX, targetZ := target.X, target.Z
	neighborX, neighborZ := neighbor.X, neighbor.Z
	instance.entityMu.Unlock()

	if distance := math.Hypot(targetX-px, targetZ-pz); distance < 1.5 {
		t.Fatalf("目标被击退 %v 格, want 至少 1.5 格（起点 1 格 + 1.6 格击退）", distance)
	}
	if distance := math.Hypot(neighborX-(px+1.5), neighborZ-(pz+2.5)); distance < 0.5 {
		t.Fatalf("命中点 2.5 格内的生物只移动了 %v 格，未受到下落攻击击退", distance)
	}
}

// TestSwordAttackKeepsBaseDamageWhileFalling 是非重锤对照：同样是下落中攻击，
// 剑只获得暴击 1.5 倍与基础 0.4 格击退，没有落距加成、额外击退或落地重置。
func TestSwordAttackKeepsBaseDamageWhileFalling(t *testing.T) {
	instance, player, px, py, pz := maceTestArena(t, "Slasher", "minecraft:diamond_sword")
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px, py, pz+1)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	player.fallStartY = py + 6
	player.airborne.Store(true)

	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health := zombie.Health
	distance := math.Hypot(zombie.X-px, zombie.Z-pz)
	instance.entityMu.Unlock()
	// 钻石剑基础 7（1 + 武器 +6）× 暴击 1.5 = 10.5，没有落距加成。
	if want := mobKinds[mobZombie].health - 10.5; health != want {
		t.Fatalf("下落中剑击后僵尸生命 = %v, want %v", health, want)
	}
	// 起点 1 格 + 基础击退 0.4 格。
	if math.Abs(distance-1.4) > 1e-6 {
		t.Fatalf("剑击的击退距离 = %v, want 1.4", distance)
	}
	if player.fallStartY != py+6 {
		t.Fatalf("非重锤攻击重置了下落起点：%v", player.fallStartY)
	}
}
