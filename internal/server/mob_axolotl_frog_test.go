//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// metadataVarIntEntry 在 mobMetadataPackets 的单个 Set Entity Data 包中
// 查找指定实体的指定索引，并返回序列化器 ID 与 VarInt/布尔负载。
func metadataVarIntEntry(t *testing.T, packets [][]byte, entityID int32, index uint8) (int32, int32, bool) {
	t.Helper()
	for _, packet := range packets {
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			continue
		}
		gotEntityID, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			continue
		}
		offset += size
		if gotEntityID != entityID || offset >= len(packet) || packet[offset] != index {
			continue
		}
		offset++
		metaType, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			continue
		}
		offset += size
		value, _, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			continue
		}
		return metaType, value, true
	}
	return 0, 0, false
}

// TestAxolotlPlayDeadEnterAndRecover 验证 1.21.11 Axolotl.hurtServer 的装死
// 触发、200 tick 持续时间、DATA_PLAYING_DEAD 元数据（索引 18）以及恢复后
// 变体不变。装死期间停止游荡/逃跑/寻路。
func TestAxolotlPlayDeadEnterAndRecover(t *testing.T) {
	if protocol.EntityMetadataAxolotlPlayingDeadIndex != 18 {
		t.Fatalf("Axolotl DATA_PLAYING_DEAD 索引 = %d, want 18",
			protocol.EntityMetadataAxolotlPlayingDeadIndex)
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "AxolotlPlayDead")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	axolotl := instance.addMob(world.DimensionOverworld, mobAxolotl, x, y, z)
	if axolotl == nil {
		t.Fatal("生成美西螈失败")
	}
	axolotl.AxolotlVariant = 4
	axolotl.Baby = false
	axolotl.AgeTicks = 0
	axolotl.PersistenceRequired = true
	// NoAI 让失败抽样后的逃跑/游荡不离开测试水域；装死计时仍会推进。
	axolotl.NoAI = true
	axolotlBucketTestWater(t, w, int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))

	// Axolotl.hurtServer 只在水中触发；伤害 4 < 受伤前生命 14，非致命。
	// 外层 1/3 概率用循环抽样，避免测试依赖服务器随机数状态。
	for attempt := 0; attempt < 64; attempt++ {
		instance.entityMu.Lock()
		if axolotl.AxolotlPlayingDead {
			instance.entityMu.Unlock()
			break
		}
		axolotl.Health = 10
		axolotl.PrevHealth = 14
		axolotl.HurtCooldown = 0
		axolotl.HurtByName = "AxolotlHurt"
		instance.entityMu.Unlock()
		instance.tick()
	}

	instance.entityMu.Lock()
	playingDead := axolotl.AxolotlPlayingDead
	remaining := axolotl.AxolotlPlayDeadTicks
	panicTicks := axolotl.PanicTicks
	variant := axolotl.AxolotlVariant
	metadata := mobMetadataPackets(axolotl)
	instance.entityMu.Unlock()
	if !playingDead {
		t.Fatal("美西螈受击后未进入装死状态")
	}
	if remaining != axolotlPlayDeadDurationTicks {
		t.Fatalf("装死剩余 tick = %d, want %d", remaining, axolotlPlayDeadDurationTicks)
	}
	if panicTicks != 0 {
		t.Fatalf("装死期间逃跑计时 = %d, want 0", panicTicks)
	}
	if variant != 4 {
		t.Fatalf("装死后变体 = %d, want 4", variant)
	}
	if metaType, value, ok := metadataVarIntEntry(t, metadata, axolotl.ID,
		protocol.EntityMetadataAxolotlPlayingDeadIndex); !ok || metaType != 8 || value != 1 {
		t.Fatalf("装死元数据 = type %d value %d ok=%v, want boolean 1", metaType, value, ok)
	}

	// TOTAL_PLAYDEAD_TIME=200：触发 tick 后还剩 199 个 tick 保持装死。
	for i := 0; i < axolotlPlayDeadDurationTicks-1; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	stillPlayingDead := axolotl.AxolotlPlayingDead
	remaining = axolotl.AxolotlPlayDeadTicks
	instance.entityMu.Unlock()
	if !stillPlayingDead || remaining != 1 {
		t.Fatalf("装死第 199 tick 后状态 = %v remaining=%d, want true remaining=1",
			stillPlayingDead, remaining)
	}

	instance.tick()
	instance.entityMu.Lock()
	playingDead = axolotl.AxolotlPlayingDead
	remaining = axolotl.AxolotlPlayDeadTicks
	metadata = mobMetadataPackets(axolotl)
	instance.entityMu.Unlock()
	if playingDead || remaining != 0 {
		t.Fatalf("装死结束后状态 = %v remaining=%d, want false remaining=0",
			playingDead, remaining)
	}
	if metaType, value, ok := metadataVarIntEntry(t, metadata, axolotl.ID,
		protocol.EntityMetadataAxolotlPlayingDeadIndex); ok {
		t.Fatalf("恢复后仍发送装死元数据 type %d value %d", metaType, value)
	}
	if axolotl.AxolotlVariant != 4 {
		t.Fatalf("恢复后变体 = %d, want 4", axolotl.AxolotlVariant)
	}
}

// TestFrogTongueEatsSmallMagmaCube 验证 ShootTongue 只对 minecraft:frog_food
// 中 Size==1 的岩浆怪生效：10 格索敌、1.75 格舌头命中、6 tick 捕捉后调用
// 既有吞食逻辑、DATA_TONGUE_TARGET_ID（索引 18）与 USING_TONGUE 姿态元数据。
func TestFrogTongueEatsSmallMagmaCube(t *testing.T) {
	if protocol.EntityMetadataFrogTongueTargetIndex != 18 {
		t.Fatalf("Frog DATA_TONGUE_TARGET_ID 索引 = %d, want 18",
			protocol.EntityMetadataFrogTongueTargetIndex)
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogTongue")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	magma := instance.addMob(world.DimensionOverworld, mobMagmaCube, x+6, y, z)
	if magma == nil {
		t.Fatal("生成岩浆怪失败")
	}
	targetX, targetY, targetZ := int(math.Floor(magma.X)), int(math.Floor(magma.Y)), int(math.Floor(magma.Z))

	instance.entityMu.Lock()
	magma.Size = 1
	magma.NoAI = true
	magma.PersistenceRequired = true
	instance.entityMu.Unlock()

	sawTargetMetadata := false
	sawTonguePose := false
	removed := false
	for i := 0; i < 240; i++ {
		instance.tick()
		instance.entityMu.Lock()
		targetID := frog.FrogTongueTargetID
		state := frog.FrogTongueState
		_, alive := instance.mobs[magma.ID]
		var metadata [][]byte
		if targetID == magma.ID {
			metadata = mobMetadataPackets(frog)
		}
		instance.entityMu.Unlock()

		if targetID == magma.ID {
			metaType, value, ok := metadataVarIntEntry(t, metadata, frog.ID,
				protocol.EntityMetadataFrogTongueTargetIndex)
			if !ok || metaType != 19 || value != magma.ID+1 {
				t.Fatalf("舌头目标元数据 = type %d value %d ok=%v, want optional_int %d",
					metaType, value, ok, magma.ID+1)
			}
			sawTargetMetadata = true
		}
		if state == frogTongueCatch {
			metaType, value, ok := metadataVarIntEntry(t, metadata, frog.ID,
				protocol.EntityMetadataPoseIndex)
			if !ok || metaType != protocol.EntityMetadataPoseType || value != frogTonguePoseUsing {
				t.Fatalf("舌头姿态元数据 = type %d value %d ok=%v, want pose %d",
					metaType, value, ok, frogTonguePoseUsing)
			}
			sawTonguePose = true
		}
		if !alive {
			removed = true
			break
		}
	}
	if !sawTargetMetadata {
		t.Fatal("青蛙舌头未锁定小岩浆怪（DATA_TONGUE_TARGET_ID 未出现）")
	}
	if !sawTonguePose {
		t.Fatal("青蛙舌头未进入 USING_TONGUE 姿态")
	}
	if !removed {
		t.Fatal("青蛙未吞食 6 格内的小岩浆怪")
	}
	if countMobsOfKind(instance, mobMagmaCube) != 0 {
		t.Fatal("被吞食的小岩浆怪仍在生物表中")
	}
	instance.entityMu.Lock()
	cooldown := frog.FrogEatCooldown
	instance.entityMu.Unlock()
	if cooldown <= 0 {
		t.Fatalf("吞食后冷却 = %d, want > 0", cooldown)
	}
	name, ok := registry.BlockNameByState(w.BlockAt(targetX, targetY, targetZ))
	if !ok || name != "minecraft:ochre_froglight" {
		t.Fatalf("舌头捕食后方块 = %s (ok=%v), want ochre_froglight", name, ok)
	}
}

// TestFrogTongueHonorsEatCooldown 验证冷却中的青蛙不会锁定 10 格内的
// 小型史莱姆；冷却归零后才设置 DATA_TONGUE_TARGET_ID。
func TestFrogTongueHonorsEatCooldown(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogTongueCooldown")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+5, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 1
	slime.NoAI = true
	slime.PersistenceRequired = true
	frog.FrogEatCooldown = frogTongueEatCooldown
	instance.entityMu.Unlock()

	instance.tick()
	instance.entityMu.Lock()
	targetID := frog.FrogTongueTargetID
	_, alive := instance.mobs[slime.ID]
	instance.entityMu.Unlock()
	if targetID != 0 {
		t.Fatalf("冷却中仍锁定舌头目标 %d", targetID)
	}
	if !alive {
		t.Fatal("冷却中的青蛙吞食了史莱姆")
	}

	instance.entityMu.Lock()
	frog.FrogEatCooldown = 0
	instance.entityMu.Unlock()
	instance.tick()
	instance.entityMu.Lock()
	targetID = frog.FrogTongueTargetID
	metadata := mobMetadataPackets(frog)
	instance.entityMu.Unlock()
	if targetID != slime.ID {
		t.Fatalf("冷却结束后的舌头目标 = %d, want %d", targetID, slime.ID)
	}
	if metaType, value, ok := metadataVarIntEntry(t, metadata, frog.ID,
		protocol.EntityMetadataFrogTongueTargetIndex); !ok || metaType != 19 || value != slime.ID+1 {
		t.Fatalf("冷却结束后的目标元数据 = type %d value %d ok=%v, want optional_int %d",
			metaType, value, ok, slime.ID+1)
	}
}

// TestFrogTongueIgnoresLargeSlime 验证 10 格索敌也不会把 Size!=1 的
// frog_food 当作舌头目标（Frog.canEat 的 Size==1 条件）。
func TestFrogTongueIgnoresLargeSlime(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "FrogTongueLarge")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	frog := instance.addMob(world.DimensionOverworld, mobFrog, x, y, z)
	if frog == nil {
		t.Fatal("生成青蛙失败")
	}
	slime := instance.addMob(world.DimensionOverworld, mobSlime, x+5, y, z)
	if slime == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.entityMu.Lock()
	slime.Size = 2
	slime.NoAI = true
	instance.entityMu.Unlock()

	instance.tick()
	instance.entityMu.Lock()
	targetID := frog.FrogTongueTargetID
	instance.entityMu.Unlock()
	if targetID != 0 {
		t.Fatalf("大史莱姆被选为舌头目标 %d", targetID)
	}
}
