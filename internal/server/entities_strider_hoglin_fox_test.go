//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 炽足兽 / 疣猪兽 / 僵尸疣猪兽 / 狐狸的行为测试：
//   - 炽足兽把岩浆表面当可站立地面、在岩浆中不受岩浆伤害；
//   - 疣猪兽躲避诡异菌，并在主世界停留 15 秒后转化为僵尸疣猪兽；
//   - 僵尸疣猪兽攻击附近的活体生物（不攻击同类/苦力怕）；
//   - 狐狸白天静止后进入睡觉姿态，受击/玩家靠近/夜晚唤醒。

// striderHoglinFoxPacketInEnvs 报告环境广播是否包含指定元数据包。
func striderHoglinFoxPacketInEnvs(envs []mobEnvironment, want []byte) bool {
	for _, env := range envs {
		for _, packet := range env.packets {
			if bytes.Equal(packet, want) {
				return true
			}
		}
	}
	return false
}

// striderHoglinFoxCountKind 统计存活的指定生物数量。
func striderHoglinFoxCountKind(instance *Server, kind mobKind) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := 0
	for _, m := range instance.mobs {
		if m.Kind == kind && !m.Dead {
			count++
		}
	}
	return count
}

// TestStriderMovesAcrossLavaAndIsLavaImmune 验证炽足兽把岩浆表面视为可站立
// 地面（可以走过岩浆）且不受岩浆伤害、不会着火；没有岩浆适应性的僵尸在同一
// 位置会受伤并且无法走进岩浆。
func TestStriderMovesAcrossLavaAndIsLavaImmune(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	// 在炽足兽前往目标列的路上铺一格岩浆源。
	placeBlockAt(t, instance, 8, groundY, 9, "minecraft:lava")

	strider := instance.addMob(world.DimensionOverworld, mobStrider, 8.5, float64(groundY+1), 8.5)
	if strider == nil {
		t.Fatal("生成炽足兽失败")
	}
	stats := mobKinds[mobStrider]

	instance.entityMu.Lock()
	for i := 0; i < 80; i++ {
		instance.navigateMob(gameWorld, strider, 8.5, strider.Y, 10.5, stats.walkSpeed)
	}
	walkedZ := strider.Z
	walkedY := strider.Y
	instance.entityMu.Unlock()
	if walkedZ <= 9.5 {
		t.Fatalf("炽足兽行走后 Z = %v, want > 9.5（应跨过岩浆）", walkedZ)
	}
	if math.Abs(walkedY-float64(groundY+1)) > 1e-6 {
		t.Fatalf("炽足兽在岩浆上的 Y = %v, want %d", walkedY, groundY+1)
	}

	// 脚部位于岩浆方块内部时：炽足兽不受岩浆伤害且不会着火。
	placeBlockAt(t, instance, 9, groundY, 8, "minecraft:lava")
	inLava := instance.addMob(world.DimensionOverworld, mobStrider, 9.5, float64(groundY), 8.5)
	if inLava == nil {
		t.Fatal("生成岩浆中的炽足兽失败")
	}
	instance.entityMu.Lock()
	before := inLava.Health
	instance.tickMobEnvironment(gameWorld, inLava)
	after, fireTicks := inLava.Health, inLava.FireTicks
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("炽足兽在岩浆中生命 %v → %v, want 不变", before, after)
	}
	if fireTicks != 0 {
		t.Fatalf("炽足兽着火时长 = %d, want 0", fireTicks)
	}

	// 负例 1：僵尸在岩浆中会受伤。
	zombieInLava := instance.addMob(world.DimensionOverworld, mobZombie, 9.5, float64(groundY), 8.5)
	if zombieInLava == nil {
		t.Fatal("生成岩浆中的僵尸失败")
	}
	instance.entityMu.Lock()
	zombieBefore := zombieInLava.Health
	instance.tickMobEnvironment(gameWorld, zombieInLava)
	zombieAfter := zombieInLava.Health
	instance.entityMu.Unlock()
	if zombieAfter >= zombieBefore {
		t.Fatalf("僵尸在岩浆中生命 = %v → %v, want 减少", zombieBefore, zombieAfter)
	}

	// 负例 2：僵尸无法把岩浆表面当作可站立地面走进去。
	walker := instance.addMob(world.DimensionOverworld, mobZombie, 6.5, float64(groundY+1), 6.5)
	if walker == nil {
		t.Fatal("生成行走僵尸失败")
	}
	instance.entityMu.Lock()
	stepInto := instance.tryMoveMob(gameWorld, walker, 8.5, 9.5)
	instance.entityMu.Unlock()
	if stepInto {
		t.Fatal("僵尸不应把岩浆当作可站立地面")
	}
}

// TestHoglinAvoidsWarpedFungus 验证疣猪兽在诡异菌附近朝反方向移动，没有
// 排斥方块时不影响移动。
func TestHoglinAvoidsWarpedFungus(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	hoglin := instance.addMob(world.DimensionOverworld, mobHoglin, 8.5, float64(groundY+1), 8.5)
	if hoglin == nil {
		t.Fatal("生成疣猪兽失败")
	}
	stats := mobKinds[mobHoglin]

	instance.entityMu.Lock()
	avoided := instance.tickHoglinRepellent(gameWorld, hoglin, stats)
	instance.entityMu.Unlock()
	if avoided {
		t.Fatal("没有诡异菌时疣猪兽不应躲避")
	}

	placeBlockAt(t, instance, 9, groundY+1, 8, "minecraft:warped_fungus")
	instance.entityMu.Lock()
	moved := instance.tickHoglinRepellent(gameWorld, hoglin, stats)
	xAfter := hoglin.X
	instance.entityMu.Unlock()
	if !moved {
		t.Fatal("诡异菌旁边的疣猪兽没有移动")
	}
	if xAfter >= 8.5 {
		t.Fatalf("疣猪兽 X = %v, want < 8.5（应远离诡异菌）", xAfter)
	}
}

// TestHoglinConvertsToZoglinInOverworld 验证疣猪兽在主世界停留满 15 秒后
// 被替换为僵尸疣猪兽；未满阈值时仍是疣猪兽。
func TestHoglinConvertsToZoglinInOverworld(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	hoglin := instance.addMob(world.DimensionOverworld, mobHoglin, 8.5, float64(groundY+1), 8.5)
	if hoglin == nil {
		t.Fatal("生成疣猪兽失败")
	}
	instance.entityMu.Lock()
	hoglin.NoAI = true // 保持位置确定，转化计时与移动 AI 无关
	instance.entityMu.Unlock()

	for i := 0; i < hoglinZoglinConversionTicks-1; i++ {
		instance.tickMobs(nil)
	}
	if got := striderHoglinFoxCountKind(instance, mobHoglin); got != 1 {
		t.Fatalf("未满阈值时疣猪兽数量 = %d, want 1", got)
	}
	if got := striderHoglinFoxCountKind(instance, mobZoglin); got != 0 {
		t.Fatalf("未满阈值时僵尸疣猪兽数量 = %d, want 0", got)
	}

	for i := 0; i < 5; i++ {
		instance.tickMobs(nil)
	}
	if got := striderHoglinFoxCountKind(instance, mobHoglin); got != 0 {
		t.Fatalf("转化后疣猪兽数量 = %d, want 0", got)
	}
	if got := striderHoglinFoxCountKind(instance, mobZoglin); got != 1 {
		t.Fatalf("转化后僵尸疣猪兽数量 = %d, want 1", got)
	}
}

// TestZoglinAttacksNearbyLivingMob 验证僵尸疣猪兽会近战攻击附近的活体生物，
// 但不会攻击同类或苦力怕。
func TestZoglinAttacksNearbyLivingMob(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	zoglin := instance.addMob(world.DimensionOverworld, mobZoglin, 8.5, float64(groundY+1), 8.5)
	cow := instance.addMob(world.DimensionOverworld, mobCow, 9.5, float64(groundY+1), 8.5)
	if zoglin == nil || cow == nil {
		t.Fatal("生成僵尸疣猪兽/牛失败")
	}
	cow.NoAI = true
	instance.tickMobs(nil)

	instance.entityMu.Lock()
	cowHealth := cow.Health
	instance.entityMu.Unlock()
	if cowHealth >= mobKinds[mobCow].health {
		t.Fatalf("僵尸疣猪兽攻击后牛生命 = %v, want < %v", cowHealth, mobKinds[mobCow].health)
	}

	// 负例：同类与苦力怕不会被攻击。
	other := instance.addMob(world.DimensionOverworld, mobZoglin, 10.5, float64(groundY+1), 8.5)
	creeper := instance.addMob(world.DimensionOverworld, mobCreeper, 8.5, float64(groundY+1), 9.5)
	if other == nil || creeper == nil {
		t.Fatal("生成第二只僵尸疣猪兽/苦力怕失败")
	}
	other.NoAI = true
	creeper.NoAI = true
	instance.tickMobs(nil)
	instance.entityMu.Lock()
	otherHealth := other.Health
	creeperHealth := creeper.Health
	instance.entityMu.Unlock()
	if otherHealth != mobKinds[mobZoglin].health {
		t.Fatalf("同类僵尸疣猪兽生命 = %v, want %v", otherHealth, mobKinds[mobZoglin].health)
	}
	if creeperHealth != mobKinds[mobCreeper].health {
		t.Fatalf("苦力怕生命 = %v, want %v", creeperHealth, mobKinds[mobCreeper].health)
	}
}

// TestFoxSleepsDuringDayAndWakes 验证狐狸白天静止一段时间后进入睡觉姿态、
// 迟到观察者能收到 Pose.SLEEPING、受击/玩家靠近/夜晚/移动时不会睡觉或醒来。
func TestFoxSleepsDuringDayAndWakes(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	gameWorld := instance.testWorld()
	fox := instance.addMob(world.DimensionOverworld, mobFox, 8.5, float64(groundY+1), 8.5)
	if fox == nil {
		t.Fatal("生成狐狸失败")
	}
	sleepingPose := protocol.EncodeEntityMetadataPose(fox.ID, protocol.EntityMetadataPoseIndex, foxPoseSleeping)
	standingPose := protocol.EncodeEntityMetadataPose(fox.ID, protocol.EntityMetadataPoseIndex, foxPoseStanding)

	var envs []mobEnvironment
	instance.entityMu.Lock()
	for i := 0; i < foxSleepIdleTicks+1; i++ {
		instance.tickFoxSleep(gameWorld, fox, false, &envs)
	}
	sleeping := fox.FoxSleeping
	instance.entityMu.Unlock()
	if !sleeping {
		t.Fatal("狐狸白天静止后没有进入睡觉状态")
	}
	if !striderHoglinFoxPacketInEnvs(envs, sleepingPose) {
		t.Fatal("狐狸睡觉时没有广播 Pose.SLEEPING")
	}

	// 迟到观察者的生成元数据也要带上睡觉姿态。
	hasMetadataPose := false
	for _, packet := range mobMetadataPackets(fox) {
		if bytes.Equal(packet, sleepingPose) {
			hasMetadataPose = true
			break
		}
	}
	if !hasMetadataPose {
		t.Fatal("跟踪元数据缺少狐狸的 Pose.SLEEPING")
	}

	// 受伤唤醒：广播回到 Pose.STANDING。
	instance.entityMu.Lock()
	var hurtEnv mobEnvironment
	instance.damageMob(fox, 1, instance.mobAttackDamageTypeID, &hurtEnv)
	woke := !fox.FoxSleeping
	instance.entityMu.Unlock()
	if !woke {
		t.Fatal("狐狸受伤后仍在睡觉")
	}
	if !striderHoglinFoxPacketInEnvs([]mobEnvironment{hurtEnv}, standingPose) {
		t.Fatal("狐狸受伤唤醒时没有广播 Pose.STANDING")
	}

	// 负例 1：8 格内有玩家时不睡觉。
	playerFox := instance.addMob(world.DimensionOverworld, mobFox, 9.5, float64(groundY+1), 8.5)
	if playerFox == nil {
		t.Fatal("生成第二只狐狸失败")
	}
	var nearEnvs []mobEnvironment
	instance.entityMu.Lock()
	for i := 0; i < foxSleepIdleTicks+5; i++ {
		instance.tickFoxSleep(gameWorld, playerFox, true, &nearEnvs)
	}
	playerFoxSleeping := playerFox.FoxSleeping
	instance.entityMu.Unlock()
	if playerFoxSleeping {
		t.Fatal("玩家靠近时狐狸仍在睡觉")
	}

	// 负例 2：持续移动时不进入睡眠。
	moving := instance.addMob(world.DimensionOverworld, mobFox, 7.5, float64(groundY+1), 7.5)
	if moving == nil {
		t.Fatal("生成第三只狐狸失败")
	}
	var movingEnvs []mobEnvironment
	instance.entityMu.Lock()
	for i := 0; i < foxSleepIdleTicks+5; i++ {
		if i%2 == 0 {
			moving.X += 0.2
		} else {
			moving.X -= 0.2
		}
		instance.tickFoxSleep(gameWorld, moving, false, &movingEnvs)
	}
	movingSleeping := moving.FoxSleeping
	instance.entityMu.Unlock()
	if movingSleeping {
		t.Fatal("持续移动的狐狸不应进入睡眠")
	}

	// 负例 3：夜晚不睡觉（世界时间切到夜晚后恢复）。
	instance.worldAge.Store(worldNightStart)
	defer instance.worldAge.Store(0)
	nightFox := instance.addMob(world.DimensionOverworld, mobFox, 6.5, float64(groundY+1), 6.5)
	if nightFox == nil {
		t.Fatal("生成夜晚狐狸失败")
	}
	var nightEnvs []mobEnvironment
	instance.entityMu.Lock()
	for i := 0; i < foxSleepIdleTicks+5; i++ {
		instance.tickFoxSleep(gameWorld, nightFox, false, &nightEnvs)
	}
	nightSleeping := nightFox.FoxSleeping
	instance.entityMu.Unlock()
	if nightSleeping {
		t.Fatal("夜晚狐狸不应进入睡眠")
	}
}
