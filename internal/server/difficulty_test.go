//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestJoinSendsChangeDifficulty(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Difficulty = "hard"
	cfg.DifficultyLocked = true
	var gotDifficulty byte
	var gotLocked bool
	var seen bool
	instance, _ := joinServerObserved(t, cfg, "DifficultyJoin", func(id int32, payload []byte) {
		if id != protocol.PlayPacketIDChangeDifficulty {
			return
		}
		_, offset, err := protocol.DecodeVarInt(payload)
		if err != nil || offset+2 > len(payload) {
			t.Fatalf("invalid change difficulty payload: %x", payload)
		}
		gotDifficulty, gotLocked, seen = payload[offset], payload[offset+1] != 0, true
	})
	if !seen || gotDifficulty != byte(config.DifficultyHard) || !gotLocked {
		t.Fatalf("difficulty packet = seen=%v difficulty=%d locked=%v", seen, gotDifficulty, gotLocked)
	}
	if instance.difficultyID() != byte(config.DifficultyHard) || !instance.difficultyLocked() {
		t.Fatalf("server difficulty = %d/%v", instance.difficultyID(), instance.difficultyLocked())
	}
}

func TestPeacefulRemovesHostileMobs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Difficulty = "peaceful"
	instance, conn := joinServer(t, cfg, "PeacefulHostiles")
	defer conn.Close()
	player := findSession(t, instance, "PeacefulHostiles")
	x, y, z, _, _ := player.playerPosition()
	m := instance.addMob(world.DimensionOverworld, mobZombie, x, y, z)
	if m == nil {
		t.Fatal("could not add zombie")
	}
	instance.tick()
	instance.entityMu.Lock()
	_, exists := instance.mobs[m.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("peaceful did not remove hostile mob")
	}
}

func TestHungerDifficultyRules(t *testing.T) {
	// 期望值对应 1.21.11 FoodData.tick 的饥饿伤害分支：
	//   health > 10 || difficulty == HARD || (health > 1 && difficulty == NORMAL)
	// 其中和平难度不会因疲劳掉饥饿值；这里直接把 food 设为 0，只验证伤害规则。
	cases := []struct {
		name       string
		difficulty config.Difficulty
		health     float32
		wantHealth float32
		wantDead   bool
	}{
		{"peaceful does not starve", config.DifficultyPeaceful, 10, 10, false},
		{"easy does not starve", config.DifficultyEasy, 10, 10, false},
		{"normal starves above ten", config.DifficultyNormal, 11, 10, false},
		{"normal starves at ten", config.DifficultyNormal, 10, 9, false},
		{"normal stops at one", config.DifficultyNormal, 1, 1, false},
		{"hard starves above one", config.DifficultyHard, 2, 1, false},
		{"hard starves to death at one", config.DifficultyHard, 1, 0, true},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			cfg.DifficultyLocked = false
			name := "Hunger" + string(rune('A'+i))
			instance, conn := joinServer(t, cfg, name)
			defer conn.Close()
			player := findSession(t, instance, name)
			instance.setDifficulty(tc.difficulty, false)
			player.stateMu.Lock()
			player.health = tc.health
			player.food = 0
			player.saturation = 0
			player.foodTimer = playerStarvationInterval - 1
			player.stateMu.Unlock()
			instance.tickHunger([]*session{player})
			health, _, _ := player.healthStatus()
			if health != tc.wantHealth {
				t.Fatalf("health = %v, want %v", health, tc.wantHealth)
			}
			if dead := player.dead.Load(); dead != tc.wantDead {
				t.Fatalf("dead = %v, want %v", dead, tc.wantDead)
			}
		})
	}
}

// TestHungerExhaustionDrainsOnePerTick 对应 FoodData.tick 的
// "exhaustionLevel > 4 时每 tick 只扣 1 点饱食度/饥饿值"。
func TestHungerExhaustionDrainsOnePerTick(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Exhausted")
	defer conn.Close()
	player := findSession(t, instance, "Exhausted")

	player.stateMu.Lock()
	player.food = 20
	player.saturation = 5
	player.exhaustion = 10
	player.foodTimer = 0
	player.stateMu.Unlock()

	player.applyHungerTick()
	player.stateMu.Lock()
	food, saturation, exhaustion := player.food, player.saturation, player.exhaustion
	player.stateMu.Unlock()
	if food != 20 || saturation != 4 || math.Abs(float64(exhaustion-6)) > 1e-6 {
		t.Fatalf("first drain = food %d saturation %v exhaustion %v, want 20/4/6", food, saturation, exhaustion)
	}

	// 再经过一帧只会再扣 1 点饱食度，不会把剩余疲劳度一次性清零。
	player.applyHungerTick()
	player.stateMu.Lock()
	food, saturation, exhaustion = player.food, player.saturation, player.exhaustion
	player.stateMu.Unlock()
	if food != 20 || saturation != 3 || math.Abs(float64(exhaustion-2)) > 1e-6 {
		t.Fatalf("second drain = food %d saturation %v exhaustion %v, want 20/3/2", food, saturation, exhaustion)
	}
}

// TestHungerFastRegeneration 对应 FoodData.tick 的快速恢复分支：
// 食物值 20、饱食度 > 0 且受伤时每 10 tick 恢复 min(saturation, 6)/6 点。
func TestHungerFastRegeneration(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FastHealer")
	defer conn.Close()
	player := findSession(t, instance, "FastHealer")
	player.stateMu.Lock()
	player.health = 10
	player.food = 20
	player.saturation = 5
	player.exhaustion = 0
	player.foodTimer = 0
	player.stateMu.Unlock()

	for i := 0; i < playerFastRegenInterval; i++ {
		player.applyHungerTick()
	}
	health, _, _ := player.healthStatus()
	if math.Abs(float64(health-(10+5.0/6.0))) > 1e-4 {
		t.Fatalf("health after fast regen = %v, want %v", health, 10+5.0/6.0)
	}
}

// TestDamageTagBypassesEffectsAndInvulnerability 验证原版伤害标签：
//   - bypasses_effects 的伤害（starve）不受抗性提升影响；
//   - bypasses_invulnerability 的伤害无视受伤冷却。
func TestDamageTagBypassesEffectsAndInvulnerability(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DamageTags")
	defer conn.Close()
	player := findSession(t, instance, "DamageTags")

	player.applyEffect(registry.MobEffectResistance, 200, 0, false)
	player.stateMu.Lock()
	player.health = 20
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()

	// starve 属于 bypasses_effects：抗性提升 1 级（-20%）不得减少伤害。
	player.applyDamage(instance, 10, instance.starveDamageTypeID, time.Now())
	health, _, _ := player.healthStatus()
	if health != 10 {
		t.Fatalf("starve damage with resistance = health %v, want 10", health)
	}

	// 同一帧内普通伤害会被无敌帧忽略。
	player.applyDamage(instance, 4, instance.mobAttackDamageTypeID, time.Now())
	health, _, _ = player.healthStatus()
	if health != 10 {
		t.Fatalf("damage during invulnerability = health %v, want 10", health)
	}

	// /kill 使用的 out_of_world 属于 bypasses_invulnerability，必须生效。
	killType, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:out_of_world")
	if !ok {
		t.Fatal("missing out_of_world damage type")
	}
	player.applyDamage(instance, 100, killType, time.Now())
	if !player.dead.Load() {
		t.Fatal("out_of_world damage did not kill the player")
	}
}

// TestDifficultyCommandAndPersistence 验证 /difficulty 运行时切换、广播和
// level.json 持久化。
func TestDifficultyCommandAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"DifficultyOp"}
	instance, conn := joinServer(t, cfg, "DifficultyOp")
	defer conn.Close()
	processBarrier(t, conn)

	sendChatCommand(t, conn, "/difficulty hard")
	expectSystemChat(t, conn, "难度已设置为 hard")
	if got := instance.difficultyID(); got != uint8(config.DifficultyHard) {
		t.Fatalf("difficulty = %d, want hard", got)
	}
	sendChatCommand(t, conn, "/difficulty")
	expectSystemChat(t, conn, "当前难度：hard")
	sendChatCommand(t, conn, "/difficulty impossible")
	expectSystemChat(t, conn, "未知难度：impossible")

	// /difficulty 的修改写入 level.json，但与原版专用服一致：重启后
	// gmcs.json 的 difficulty 强制生效（DedicatedServer.forceDifficulty）。
	if err := instance.saveLevelState(); err != nil {
		t.Fatal(err)
	}
	instance.difficulty.Store(uint32(config.DifficultyPeaceful))
	if err := instance.loadLevelState(); err != nil {
		t.Fatal(err)
	}
	if got := instance.difficultyID(); got != uint8(config.DifficultyEasy) {
		t.Fatalf("difficulty after reload = %d, want configured easy", got)
	}
	// 存档中的难度仍被记录：把配置改成 peaceful 后重新加载会覆盖存档值。
	cfg.Difficulty = "peaceful"
	instance.config = cfg
	if err := instance.loadLevelState(); err != nil {
		t.Fatal(err)
	}
	if got := instance.difficultyID(); got != uint8(config.DifficultyPeaceful) {
		t.Fatalf("difficulty after config change = %d, want peaceful", got)
	}
}
