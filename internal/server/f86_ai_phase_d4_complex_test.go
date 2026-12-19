//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 阶段 D4：复杂 AI 家族的定向行为对拍。
//   - Warden：振动/愤怒事件链已有 entities_warden_sonic_test.go /
//     f22_ai_residual_test.go 覆盖；这里补声波穿墙（SonicBoomGoal 不要求视线）。
//   - Breeze：风弹/击退已有 entities_breeze_test.go；这里贴身跳跃后撤。
//   - Fish：FollowFlockLeaderGoal 的领队聚合/11 格解除跟随与 Salmon 变体。

func TestD4WardenSonicBoomIgnoresWall(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "D4Warden")
	defer conn.Close()
	player := findSession(t, instance, "D4Warden")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 16)
	player.setPlayerPosition(px, py, pz, 0, 0)
	w := instance.testWorld()
	wallZ := int(pz) + 5
	for dy := 0; dy < 3; dy++ {
		w.SetBlock(int(px), int(py)+dy, wallZ, world.StoneBlock)
	}
	warden := instance.addMob(world.DimensionOverworld, mobWarden, px, py, pz+10)
	if warden == nil {
		t.Fatal("生成监守者失败")
	}
	instance.entityMu.Lock()
	warden.HurtByName = player.name
	warden.HurtByTicks = 20000
	warden.ShootCooldown = wardenSonicBoomChargeTicks
	instance.entityMu.Unlock()
	before, _, _ := player.healthStatus()
	for i := 0; i < wardenSonicBoomChargeTicks+2; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("Warden 声波被墙阻挡: health %v -> %v", before, after)
	}
}

func TestD4BreezeCloseRangeLeap(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "D4Breeze")
	defer conn.Close()
	player := findSession(t, instance, "D4Breeze")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	player.setPlayerPosition(px, py, pz, 0, 0)
	breeze := instance.addMob(world.DimensionOverworld, mobBreeze, px+2, py, pz)
	if breeze == nil {
		t.Fatal("生成旋风人失败")
	}
	instance.entityMu.Lock()
	breeze.LeapCooldown = 0
	breeze.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	leap := breeze.LeapCooldown
	gotY := breeze.Y
	instance.entityMu.Unlock()
	if leap != 40 {
		t.Fatalf("Breeze 贴身跳跃冷却 = %d, want 40", leap)
	}
	if gotY < py+1.4 {
		t.Fatalf("Breeze 贴身跳跃高度 = %.3f, 期望向上约 1.5", gotY-py)
	}
}

func setupD4FishPool(t *testing.T, name string) (*Server, *session, int, int) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	t.Cleanup(func() { conn.Close() })
	player := findSession(t, instance, name)
	px, py, pz, _, _ := player.playerPosition()
	w := instance.testWorld()
	baseX, floorY, baseZ := int(px), int(py)-1, int(pz)
	for dx := -3; dx <= 4; dx++ {
		for dz := -2; dz <= 2; dz++ {
			for dy := 1; dy <= 3; dy++ {
				w.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.WaterBlock)
			}
		}
	}
	return instance, player, baseX, floorY
}

func TestD4FishSchoolingLeaderAndRange(t *testing.T) {
	instance, player, baseX, floorY := setupD4FishPool(t, "D4FishSchool")
	_, _, pz, _, _ := player.playerPosition()
	baseZ := int(pz)
	fish := make([]*mob, 0, 3)
	for i := 0; i < 3; i++ {
		m := instance.addMob(world.DimensionOverworld, mobCod,
			float64(baseX+i)+0.5, float64(floorY+2), float64(baseZ)+0.5)
		if m == nil {
			t.Fatal("生成鳕鱼失败")
		}
		fish = append(fish, m)
	}
	instance.entityMu.Lock()
	for _, m := range fish {
		m.FishSchoolLeaderID = 0
		m.FishSchoolSize = 1
		m.FishSchoolNextJoinTicks = 0
		m.FishSchoolPathTicks = 0
	}
	instance.entityMu.Unlock()

	instance.tickMobs(nil)
	instance.entityMu.Lock()
	var leader *mob
	followers := 0
	for _, m := range fish {
		if m.FishSchoolSize > 1 {
			leader = m
		}
	}
	if leader == nil {
		instance.entityMu.Unlock()
		t.Fatal("鱼群未选出领队")
	}
	if leader.FishSchoolSize != 3 {
		got := leader.FishSchoolSize
		instance.entityMu.Unlock()
		t.Fatalf("领队 SchoolSize = %d, want 3", got)
	}
	for _, m := range fish {
		if m == leader {
			continue
		}
		if m.FishSchoolLeaderID != leader.ID {
			instance.entityMu.Unlock()
			t.Fatalf("跟随者 LeaderID = %d, want %d", m.FishSchoolLeaderID, leader.ID)
		}
		followers++
	}
	if followers != 2 {
		instance.entityMu.Unlock()
		t.Fatalf("跟随者数 = %d, want 2", followers)
	}
	far := fish[0]
	if far == leader {
		far = fish[1]
	}
	far.X = leader.X + 12
	instance.entityMu.Unlock()

	instance.tickMobs(nil)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if far.FishSchoolLeaderID != 0 {
		t.Fatalf("距离 >11 格的跟随者未解除跟随: leader=%d", far.FishSchoolLeaderID)
	}
	if leader.FishSchoolSize != 2 {
		t.Fatalf("解除跟随后领队 SchoolSize = %d, want 2", leader.FishSchoolSize)
	}
}

func TestD4SalmonVariantMetadata(t *testing.T) {
	instance, _, baseX, floorY := setupD4FishPool(t, "D4Salmon")
	player := findSession(t, instance, "D4Salmon")
	_, _, pz, _, _ := player.playerPosition()
	salmon := instance.addMob(world.DimensionOverworld, mobSalmon,
		float64(baseX)+0.5, float64(floorY+2), float64(pz)+0.5)
	if salmon == nil {
		t.Fatal("生成鲑鱼失败")
	}
	instance.entityMu.Lock()
	variant := salmon.SalmonVariant
	packets := mobMetadataPackets(salmon)
	instance.entityMu.Unlock()
	if variant > 2 {
		t.Fatalf("SalmonVariant = %d, want 0..2", variant)
	}
	want := salmonVariantMetadata(salmon.ID, variant)
	found := false
	for _, packet := range packets {
		if string(packet) == string(want) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("鲑鱼元数据缺少 DATA_TYPE=%d（索引 %d）", variant, protocol.EntityMetadataSalmonVariantIndex)
	}
}
