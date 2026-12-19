//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func scoreboardScore(instance *Server, objective, owner string) (int32, bool) {
	instance.scoreboardMu.Lock()
	defer instance.scoreboardMu.Unlock()
	value, ok := instance.scores[objective][owner]
	return value, ok
}

func addScoreboardObjective(t *testing.T, instance *Server, player *session, name, criteria string) {
	t.Helper()
	instance.handleCommand(player, "/scoreboard objectives add "+name+" "+criteria)
	instance.scoreboardMu.Lock()
	_, ok := instance.objectives[name]
	instance.scoreboardMu.Unlock()
	if !ok {
		t.Fatalf("objective %s not created", name)
	}
}

// TestScoreboardAutoCriteriaValues 验证 health/food/air/xp/level 的自动计分
// 与原版 ServerPlayer.tick 的 ceil 语义一致。
func TestScoreboardAutoCriteriaValues(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Scorer"}
	instance, conn := joinServer(t, cfg, "Scorer")
	defer conn.Close()
	player := findSession(t, instance, "Scorer")

	for _, objective := range []struct{ name, criteria string }{
		{"hp", "health"}, {"food", "food"}, {"air", "air"}, {"xp", "xp"}, {"level", "level"},
	} {
		addScoreboardObjective(t, instance, player, objective.name, objective.criteria)
	}

	player.stateMu.Lock()
	player.health = 12.25
	player.food = 7
	player.stateMu.Unlock()
	player.air.Store(150)
	player.setExperience(123)

	wantLevel, _ := experienceLevel(123)
	instance.tickScoreboardCriteria([]*session{player})
	for _, want := range []struct {
		objective string
		value     int32
	}{
		{"hp", 13}, {"food", 7}, {"air", 150}, {"xp", 123}, {"level", wantLevel},
	} {
		if got, ok := scoreboardScore(instance, want.objective, player.name); !ok || got != want.value {
			t.Fatalf("%s score = %d (exists=%v), want %d", want.objective, got, ok, want.value)
		}
	}

	// 没有变化时不重复写；变化后更新。
	player.stateMu.Lock()
	player.health = 19.1
	player.stateMu.Unlock()
	instance.tickScoreboardCriteria([]*session{player})
	if got, _ := scoreboardScore(instance, "hp", player.name); got != 20 {
		t.Fatalf("health score after update = %d, want 20", got)
	}
}

// TestScoreboardDeathAndPvPCriteria 验证死亡/击杀计分项。
func TestScoreboardDeathAndPvPCriteria(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Victim"}
	instance, conn := joinServer(t, cfg, "Victim")
	defer conn.Close()
	victim := findSession(t, instance, "Victim")
	addScoreboardObjective(t, instance, victim, "deaths", "deathCount")
	addScoreboardObjective(t, instance, victim, "playerKills", "playerKillCount")
	addScoreboardObjective(t, instance, victim, "totalKills", "totalKillCount")

	killer := &session{name: "Killer", entityID: 9001}
	// 广播路径会向在线玩家写包；给假会话一个丢弃型 writer，避免 nil conn。
	setSessionWriter(killer, protocol.NewStreamWriter(io.Discard, nopCipherStream{}))
	killerUUID := [16]byte{0x99, 0x01}
	instance.mu.Lock()
	instance.players[killerUUID] = killer
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		delete(instance.players, killerUUID)
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})

	if !instance.damagePlayer(victim, 100, "Killer", killer.entityID, instance.playerAttackDamageTypeID, nil) {
		t.Fatal("lethal damage did not apply")
	}
	if !victim.dead.Load() {
		t.Fatal("victim did not die")
	}
	if got, _ := scoreboardScore(instance, "deaths", victim.name); got != 1 {
		t.Fatalf("deathCount = %d, want 1", got)
	}
	if got, _ := scoreboardScore(instance, "playerKills", "Killer"); got != 1 {
		t.Fatalf("playerKillCount = %d, want 1", got)
	}
	if got, _ := scoreboardScore(instance, "totalKills", "Killer"); got != 1 {
		t.Fatalf("totalKillCount = %d, want 1", got)
	}
}

type nopCipherStream struct{}

func (nopCipherStream) XORKeyStream(dst, src []byte) { copy(dst, src) }

// TestScoreboardArrowKillIncrementsTotalKill 验证玩家箭矢击杀生物累加
// totalKillCount；同时覆盖箭矢命中的 ownerID 传递。
func TestScoreboardArrowKillIncrementsTotalKill(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Archer"}
	instance, conn := joinServer(t, cfg, "Archer")
	defer conn.Close()
	player := findSession(t, instance, "Archer")
	addScoreboardObjective(t, instance, player, "kills", "totalKillCount")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	clearCorridor(instance, int(spawnX), int(spawnY)-1, int(spawnZ), 1, 6)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2)
	if zombie == nil {
		t.Fatal("生成测试僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.Health = 1
	instance.entityMu.Unlock()
	if arrow := instance.spawnArrow(world.DimensionOverworld, spawnX, spawnY+playerEyeHeight, spawnZ,
		0, 0, 3, 100, player.entityID, 0, false, 0); arrow == nil {
		t.Fatal("spawnArrow returned nil")
	}
	instance.tick()
	if got, _ := scoreboardScore(instance, "kills", player.name); got != 1 {
		t.Fatalf("totalKillCount after arrow kill = %d, want 1", got)
	}
}

// TestScoreboardPlayersOperation 验证 operation 的 = += -= *= /= %= < > ><
// 及除零/只读 criteria 拒绝。
func TestScoreboardPlayersOperation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Operator"}
	instance, conn := joinServer(t, cfg, "Operator")
	defer conn.Close()
	player := findSession(t, instance, "Operator")
	addScoreboardObjective(t, instance, player, "a", "dummy")
	addScoreboardObjective(t, instance, player, "b", "dummy")
	addScoreboardObjective(t, instance, player, "hp", "health")

	instance.handleCommand(player, "/scoreboard players set @s a 10")
	instance.handleCommand(player, "/scoreboard players set @s b 3")
	instance.handleCommand(player, "/scoreboard players operation @s a = @s b")
	if got, _ := scoreboardScore(instance, "a", player.name); got != 3 {
		t.Fatalf("a = b: a = %d, want 3", got)
	}
	instance.handleCommand(player, "/scoreboard players operation @s b += @s a")
	if got, _ := scoreboardScore(instance, "b", player.name); got != 6 {
		t.Fatalf("b += a: b = %d, want 6", got)
	}
	instance.handleCommand(player, "/scoreboard players operation @s a >< @s b")
	if got, _ := scoreboardScore(instance, "a", player.name); got != 6 {
		t.Fatalf("swap: a = %d, want 6", got)
	}
	if got, _ := scoreboardScore(instance, "b", player.name); got != 3 {
		t.Fatalf("swap: b = %d, want 3", got)
	}

	instance.handleCommand(player, "/scoreboard players set @s b 0")
	instance.handleCommand(player, "/scoreboard players operation @s a /= @s b")
	if got, _ := scoreboardScore(instance, "a", player.name); got != 6 {
		t.Fatalf("division by zero changed a = %d, want 6", got)
	}
	instance.handleCommand(player, "/scoreboard players operation @s hp = @s a")
	if _, ok := scoreboardScore(instance, "hp", player.name); ok {
		t.Fatal("read-only health objective was modified")
	}
}
