//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// newSpreadPlayersCommandTest 构造一个带测试地形与目标玩家的服务器。
// 返回执行命令的管理员会话、其输出缓冲与按名字索引的目标玩家。
func newSpreadPlayersCommandTest(t *testing.T, names ...string) (*Server, *session, *lockedBytesBuffer, map[string]*session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })

	buf := &lockedBytesBuffer{}
	admin := &session{server: instance, writer: buf, name: "Admin", uuid: [16]byte{0xff}}
	admin.pose.Store(&playerPose{dim: world.DimensionOverworld})

	instance.mu.Lock()
	instance.players[admin.uuid] = admin
	targets := make(map[string]*session, len(names))
	for i, name := range names {
		player := &session{
			server:              instance,
			writer:              &lockedBytesBuffer{},
			name:                name,
			uuid:                [16]byte{byte(i + 1)},
			sentChunks:          make(map[world.ChunkPos]struct{}),
			pendingBlockUpdates: make(map[world.ChunkPos][][]byte),
		}
		player.pose.Store(&playerPose{dim: world.DimensionOverworld})
		player.setPlayerPosition(0, 70, 0, 0, 0)
		player.markJoined()
		instance.players[player.uuid] = player
		targets[name] = player
	}
	instance.mu.Unlock()
	return instance, admin, buf, targets
}

func TestSpreadPlayersCommandUsageErrors(t *testing.T) {
	instance, admin, buf, _ := newSpreadPlayersCommandTest(t, "Alice")

	instance.handleCommand(admin, "/spreadplayers 0 0 10 5 true Alice")
	if !bytes.Contains(buf.Bytes(), []byte("不能小于")) {
		t.Fatalf("maxRange < spreadDistance 输出错误：%q", buf.Bytes())
	}
	buf.Reset()

	instance.handleCommand(admin, "/spreadplayers 0 0 5 10 true")
	if !bytes.Contains(buf.Bytes(), []byte("用法")) {
		t.Fatalf("缺少参数时没有输出用法：%q", buf.Bytes())
	}
}

func TestSpreadPlayersPlacesPlayersApart(t *testing.T) {
	instance, admin, _, targets := newSpreadPlayersCommandTest(t, "Alice", "Bob")

	instance.handleCommand(admin, "/spreadplayers 0 0 5 100 false @a")

	ax, _, az, _, _ := targets["Alice"].playerPosition()
	bx, _, bz, _, _ := targets["Bob"].playerPosition()
	if math.Hypot(ax, az) > 100 || math.Hypot(bx, bz) > 100 {
		t.Fatalf("玩家超出 maxRange：Alice=(%v,%v) Bob=(%v,%v)", ax, az, bx, bz)
	}
	if math.Hypot(ax-bx, az-bz) < 5 {
		t.Fatalf("玩家距离过近：Alice=(%v,%v) Bob=(%v,%v)", ax, az, bx, bz)
	}
}

func TestSpreadPlayersRespectTeamsSharesPosition(t *testing.T) {
	instance, admin, _, targets := newSpreadPlayersCommandTest(t, "Alice", "Bob")
	team := newScoreboardTeam("red")
	team.members["Alice"] = struct{}{}
	team.members["Bob"] = struct{}{}
	instance.teams = map[string]*scoreboardTeam{"red": team}

	instance.handleCommand(admin, "/spreadplayers 0 0 5 100 true @a")

	ax, _, az, _, _ := targets["Alice"].playerPosition()
	bx, _, bz, _, _ := targets["Bob"].playerPosition()
	if ax != bx || az != bz {
		t.Fatalf("同队玩家未共享落点：Alice=(%v,%v) Bob=(%v,%v)", ax, az, bx, bz)
	}
}

func TestSpreadPlayersTargetSelector(t *testing.T) {
	instance, admin, buf, targets := newSpreadPlayersCommandTest(t, "Alice", "Bob")

	instance.handleCommand(admin, "/spreadplayers 0 0 5 100 false @a[name=Bob]")

	ax, _, az, _, _ := targets["Alice"].playerPosition()
	bx, _, bz, _, _ := targets["Bob"].playerPosition()
	if ax != 0 || az != 0 {
		t.Fatalf("Alice 不应被传送：(%v,%v)", ax, az)
	}
	if math.Hypot(bx, bz) > 100 {
		t.Fatalf("Bob 超出 maxRange：(%v,%v)", bx, bz)
	}
	if !bytes.Contains(buf.Bytes(), []byte("已将 1 个目标分散到 1 个位置")) {
		t.Fatalf("选择器只应匹配 1 个目标：%q", buf.Bytes())
	}
}

func TestSpreadPlayersNonPlayerEntitiesAndSpawnSafety(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	w := instance.testWorld()
	stone := registry.BlockStateIDs["minecraft:stone"]
	lava := registry.BlockStateIDs["minecraft:lava"]
	air := registry.BlockStateIDs["minecraft:air"]

	// 构造 9x9 平台：仅 (0,64,0) 周边安全，其余外圈铺熔岩，验证 spawn_safety 不把实体放进熔岩。
	for x := -8; x <= 8; x++ {
		for z := -8; z <= 8; z++ {
			for y := 60; y <= 75; y++ {
				w.SetBlock(x, y, z, air)
			}
			if x >= -2 && x <= 2 && z >= -2 && z <= 2 {
				w.SetBlock(x, 63, z, stone)
			} else {
				w.SetBlock(x, 63, z, lava)
			}
		}
	}

	z1 := instance.addMob(world.DimensionOverworld, mobZombie, 0, 64, 0)
	z2 := instance.addMob(world.DimensionOverworld, mobZombie, 0, 64, 0)

	instance.handleCommand(player, "/spreadplayers 0 0 1 6 false @e[type=minecraft:zombie]")

	instance.entityMu.Lock()
	x1, y1, zpos1 := z1.X, z1.Y, z1.Z
	x2, y2, zpos2 := z2.X, z2.Y, z2.Z
	instance.entityMu.Unlock()

	if math.Hypot(x1-x2, zpos1-zpos2) < 1.0 {
		t.Fatalf("两只僵尸分散后距离过近：(%.2f,%.2f) vs (%.2f,%.2f)", x1, zpos1, x2, zpos2)
	}
	for idx, pos := range [][3]float64{{x1, y1, zpos1}, {x2, y2, zpos2}} {
		if !positionClear(w, pos[0], pos[1], pos[2]) {
			t.Fatalf("僵尸 %d 落点 %v 未通过 positionClear", idx+1, pos)
		}
		if !instance.isSpreadSurfaceSafe(w, pos[0], pos[1], pos[2]) {
			t.Fatalf("僵尸 %d 落点 %v 未通过安全表面校验（可能落在熔岩上）", idx+1, pos)
		}
	}
}
