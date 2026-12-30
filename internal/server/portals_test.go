//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"net"

	"gmcs/internal/item"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// buildPortalFrame 在 (x, y, z) 处搭建 2×3 的黑曜石框（门面在 z 平面、
// 宽度沿 x），并把内部清成空气。
func buildPortalFrame(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	w := instance.testWorld()
	set := func(bx, by, bz int, state uint16) {
		if !w.SetBlock(bx, by, bz, state) {
			t.Fatalf("SetBlock(%d,%d,%d) failed", bx, by, bz)
		}
	}
	for yy := y - 1; yy <= y+3; yy++ {
		set(x-1, yy, z, world.ObsidianBlock)
		set(x+2, yy, z, world.ObsidianBlock)
	}
	for dx := 0; dx <= 1; dx++ {
		set(x+dx, y-1, z, world.ObsidianBlock)
		set(x+dx, y+3, z, world.ObsidianBlock)
		for yy := y; yy <= y+2; yy++ {
			set(x+dx, yy, z, world.AirBlock)
		}
	}
}

// clearTestArea 把出生点附近的地面整平（floor 铺石头，上方 5 格空气）。
func clearTestArea(instance *Server, baseX, floorY, baseZ, radius int) {
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			instance.testWorld().SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			for dy := 1; dy <= 5; dy++ {
				instance.testWorld().SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
}

// TestNetherPortalLighting 验证打火石点燃下界传送门：内部 2×3 变为传送门
// 方块（axis=x），且重复点燃不报错。
func TestNetherPortalLighting(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Lighter")
	player := findSession(t, instance, "Lighter")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrame(t, instance, baseX, y, baseZ)

	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("flint and steel on a valid frame should light the portal")
	}
	state, ok := portalBlockState("x")
	if !ok {
		t.Fatal("nether_portal axis=x state missing from registry")
	}
	for dx := 0; dx <= 1; dx++ {
		for dy := 0; dy <= 2; dy++ {
			if got := instance.testWorld().BlockAt(baseX+dx, y+dy, baseZ); got != state {
				t.Fatalf("portal block (%d,%d) = %d, want %d", dx, dy, got, state)
			}
		}
	}
	// 已点亮的框架再次点燃：仍然返回 true（幂等）。
	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("re-lighting an existing portal should succeed")
	}
	// 非框架位置点燃：不点亮。
	if instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX+5, y, baseZ+5, world.ObsidianBlock) {
		t.Fatal("flint and steel on a lone obsidian block should not light a portal")
	}
}

// TestNetherPortalTravel 验证玩家走入点亮的传送门后被传送到下界（坐标 1:8
// 缩放），并设置冷却防止立即回传。
func TestNetherPortalTravel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Walker"}
	instance, conn := joinServer(t, cfg, "Walker")
	player := findSession(t, instance, "Walker")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrame(t, instance, baseX, y, baseZ)
	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("lighting failed")
	}

	// 用 /tp 走到传送门中心（读循环串行处理，避免直接改会话状态）。
	sendChatCommand(t, conn, fmt.Sprintf("/tp %d %d %d", baseX, y, baseZ))
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	// 发送一个合法的微小移动包触发传送门检测。
	sendPlayerPosition(t, conn, float64(baseX)+0.6, float64(y), float64(baseZ)+0.6, true)
	// 下界传送门需要持续站立 80 tick（PortalProcessor 首 tick 开始计数，
	// 第 81 tick 满足 >=80）才传送；提前一 tick 不应传送。
	for i := 0; i < netherPortalWaitTicks; i++ {
		instance.tick()
	}
	if player.dimensionID() != world.DimensionOverworld {
		t.Fatalf("下界传送门在 %d tick 前提前传送（dim=%v）", netherPortalWaitTicks, player.dimensionID())
	}
	instance.tick()
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)

	// Respawn 包在 syncChunks 之前就已写出；下界首次生成在 -race 下可能需要
	// 数十秒。等 cooldown 被设置（teleportTo 返回后）才能确认传送完成，
	// 不能用一个与区块生成无关的短超时。
	deadline := time.Now().Add(playPacketTimeout)
	for player.dimensionID() != world.DimensionNether || player.portalCooldown.Load() <= 0 {
		if time.Now().After(deadline) {
			t.Fatalf("player did not switch to the nether with a cooldown (dim=%v cooldown=%d)",
				player.dimensionID(), player.portalCooldown.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	// 下界坐标 ≈ 主世界坐标 / 8（允许搜索/建门半径带来的偏差）。
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px*netherScale-float64(baseX)) > 200 || math.Abs(pz*netherScale-float64(baseZ)) > 200 {
		t.Fatalf("nether position (%v,%v) does not correspond to overworld (%d,%d)", px, pz, baseX, baseZ)
	}
	// 下界一侧的传送门存在（找到已有或新建）。
	netherX, netherY, netherZ := int(math.Floor(px)), int(math.Floor(py)), int(math.Floor(pz))
	if _, _, _, ok := instance.findExistingNetherPortal(instance.worldFor(world.DimensionNether), netherX, netherY, netherZ); !ok {
		t.Fatal("no portal found near the arrival position in the nether")
	}
}

// TestClearPortalsAfterFrameBreak 验证破坏框架后相连的传送门方块被清除。
func TestClearPortalsAfterFrameBreak(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Breaker")
	player := findSession(t, instance, "Breaker")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrame(t, instance, baseX, y, baseZ)
	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("lighting failed")
	}
	// 移除一根侧柱并触发清除。
	if !instance.testWorld().SetBlock(baseX-1, y, baseZ, world.AirBlock) {
		t.Fatal("removing the frame column failed")
	}
	instance.clearPortalsNear(world.DimensionOverworld, baseX-1, y, baseZ)
	for dx := 0; dx <= 1; dx++ {
		for dy := 0; dy <= 2; dy++ {
			if got := instance.testWorld().BlockAt(baseX+dx, y+dy, baseZ); got != world.AirBlock {
				t.Fatalf("portal block (%d,%d) = %d, want air after frame break", dx, dy, got)
			}
		}
	}
}

// TestEndPortalActivationAndTravel 验证末地传送门激活（12 眼齐备 → 中心
// 3×3 末地传送门）与传送（进入末地平台 (100,50,0)）。
func TestEndPortalActivationAndTravel(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Ender"}
	instance, conn := joinServer(t, cfg, "Ender")
	player := findSession(t, instance, "Ender")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 5)

	frameEye, ok := registry.BlockStateWithProps("minecraft:end_portal_frame",
		map[string]string{"eye": "true", "facing": "north"})
	if !ok {
		t.Fatal("end_portal_frame eye=true state missing")
	}
	for _, offset := range endPortalFrameOffsets {
		if !instance.testWorld().SetBlock(baseX+offset[0], y, baseZ+offset[1], frameEye) {
			t.Fatalf("placing frame at %v failed", offset)
		}
	}
	// 用末影之眼交互触发激活检查（框架已全部填充）。
	if !instance.tryPlaceEnderEye(nil, instance.testWorld(), baseX+2, y, baseZ, frameEye) {
		t.Fatal("tryPlaceEnderEye should handle end portal frame")
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if state := instance.testWorld().BlockAt(baseX+dx, y, baseZ+dz); !isEndPortalState(state) {
				t.Fatalf("end portal block (%d,%d) = %d, want end portal", dx, dz, state)
			}
		}
	}

	// 走入末地传送门 → 传送到末地平台。
	sendChatCommand(t, conn, fmt.Sprintf("/tp %d %d %d", baseX, y, baseZ))
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	sendPlayerPosition(t, conn, float64(baseX)+0.6, float64(y), float64(baseZ)+0.6, true)
	// 末地传送门原版等待时间为 0：服务器 tick 一次即结算并写出 Respawn。
	instance.tick()
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)

	deadline := time.Now().Add(5 * time.Second)
	for player.dimensionID() != world.DimensionEnd || player.portalCooldown.Load() <= 0 {
		if time.Now().After(deadline) {
			t.Fatalf("player did not switch to the end (dim=%v)", player.dimensionID())
		}
		time.Sleep(5 * time.Millisecond)
	}
	px, py, pz, _, _ := player.playerPosition()
	if math.Abs(px-100.5) > 1 || math.Abs(py-endPlatformY) > 1 || math.Abs(pz-0.5) > 1 {
		t.Fatalf("end arrival position = (%v,%v,%v), want (100.5,%d,0.5)", px, py, pz, endPlatformY)
	}
	end := instance.worldFor(world.DimensionEnd)
	if end.BlockAt(100, endPlatformY-1, 0) != world.ObsidianBlock {
		t.Fatal("end arrival platform was not built")
	}
}

func TestEnderEyePointsToStronghold(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WorldSeed = 4321
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	player := &session{server: instance, writer: &bytes.Buffer{}}
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	eye, err := item.FromName("minecraft:ender_eye", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, eye)
	instance.useEnderEye(player)
	if out := sessionOutputText(t, player.writer.(*bytes.Buffer).Bytes()); !strings.Contains(out, "要塞") {
		t.Fatalf("ender eye output = %q", out)
	}
}

// buildPortalFrameWithAxis 在 (x,y,z) 搭建 2×3 黑曜石框；axis=z 时门面沿 Z。
func buildPortalFrameWithAxis(t *testing.T, instance *Server, x, y, z int, axis string) {
	t.Helper()
	w := instance.testWorld()
	set := func(bx, by, bz int, state uint16) {
		if !w.SetBlock(bx, by, bz, state) {
			t.Fatalf("SetBlock(%d,%d,%d) failed", bx, by, bz)
		}
	}
	ux, uz := 1, 0
	if axis == "z" {
		ux, uz = 0, 1
	}
	for yy := y - 1; yy <= y+3; yy++ {
		for _, du := range []int{-1, 2} {
			set(x+ux*du, yy, z+uz*du, world.ObsidianBlock)
		}
	}
	for du := 0; du <= 1; du++ {
		set(x+ux*du, y-1, z+uz*du, world.ObsidianBlock)
		set(x+ux*du, y+3, z+uz*du, world.ObsidianBlock)
		for yy := y; yy <= y+2; yy++ {
			set(x+ux*du, yy, z+uz*du, world.AirBlock)
		}
	}
}

// TestNetherPortalStandingWaitAndDecay 验证玩家站立不动时由服务器 tick
// 推进传送门计时（80 tick 不提前、第 81 tick 传送），离开后每 tick 衰减 4
// 且累计进度会被清空。
func TestNetherPortalStandingWaitAndDecay(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Waiter"}
	instance, conn := joinServer(t, cfg, "Waiter")
	player := findSession(t, instance, "Waiter")
	f35ProtoSendClientInformation(t, conn, 0)
	processBarrier(t, conn)

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrame(t, instance, baseX, y, baseZ)
	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("lighting failed")
	}
	sendChatCommand(t, conn, fmt.Sprintf("/tp %d %d %d", baseX, y, baseZ))
	expectResyncPosition(t, conn)
	sendPlayerPosition(t, conn, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5, true)
	waitForPosition(t, player, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5)

	for i := 0; i < netherPortalWaitTicks-10; i++ {
		instance.tick()
	}
	if player.dimensionID() != world.DimensionOverworld {
		t.Fatal("站立 70 tick 不应提前传送")
	}
	// 离开传送门：每 tick 衰减 4（70 → 30 → 0）；重新进入需重新等待 80 tick。
	sendPlayerPosition(t, conn, float64(baseX)+4.5, float64(y), float64(baseZ)+0.5, true)
	waitForPosition(t, player, float64(baseX)+4.5, float64(y), float64(baseZ)+0.5)
	for i := 0; i < 10; i++ {
		instance.tick()
	}
	if ticks := player.portalTicks.Load(); ticks != 30 {
		t.Fatalf("离开传送门 10 tick 后 portalTicks = %d, want 30（每 tick -4）", ticks)
	}
	for i := 0; i < 10; i++ {
		instance.tick()
	}
	if ticks := player.portalTicks.Load(); ticks != 0 {
		t.Fatalf("离开传送门 20 tick 后 portalTicks = %d, want 0", ticks)
	}
	sendPlayerPosition(t, conn, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5, true)
	waitForPosition(t, player, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5)
	drain := startPortalPacketDrain(conn)
	defer drain.stop(conn)
	for i := 0; i < netherPortalWaitTicks; i++ {
		instance.tick()
	}
	if player.dimensionID() != world.DimensionOverworld {
		t.Fatal("重新进入后未满 80 tick 不应传送")
	}
	stopKeepAlive := startPortalKeepAlive(conn)
	instance.tick()
	stopKeepAlive()
	deadline := time.Now().Add(5 * time.Second)
	for player.dimensionID() != world.DimensionNether || player.portalCooldown.Load() <= 0 {
		if time.Now().After(deadline) {
			t.Fatalf("站立不动未触发下界传送（dim=%v cooldown=%d ticks=%d）",
				player.dimensionID(), player.portalCooldown.Load(), player.portalTicks.Load())
		}
		instance.tick()
		time.Sleep(5 * time.Millisecond)
	}
}

// TestNetherPortalCreativeInstantAndAxisPreserved 验证创造模式进入等待 0
// tick（下一 tick 立即传送），且目标门保持源门 axis=z 朝向。
func TestNetherPortalCreativeInstantAndAxisPreserved(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"CreativeZ"}
	instance, conn := joinServer(t, cfg, "CreativeZ")
	player := findSession(t, instance, "CreativeZ")
	f35ProtoSendClientInformation(t, conn, 0)
	processBarrier(t, conn)

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	y := int(math.Floor(spawnY))
	clearTestArea(instance, baseX, y-1, baseZ, 4)
	buildPortalFrameWithAxis(t, instance, baseX, y, baseZ, "z")
	if !instance.tryUseFlintAndSteel(player, instance.testWorld(), baseX, y-1, baseZ, world.ObsidianBlock) {
		t.Fatal("lighting axis=z portal failed")
	}
	instance.handleCommand(player, "/gamemode creative")
	deadline := time.Now().Add(2 * time.Second)
	for player.gameModeID() != uint8(config.GameModeCreative) {
		if time.Now().After(deadline) {
			t.Fatal("切换创造模式失败")
		}
		time.Sleep(5 * time.Millisecond)
	}
	sendChatCommand(t, conn, fmt.Sprintf("/tp %d %d %d", baseX, y, baseZ))
	expectResyncPosition(t, conn)
	sendPlayerPosition(t, conn, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5, true)
	waitForPosition(t, player, float64(baseX)+0.5, float64(y), float64(baseZ)+0.5)
	drain := startPortalPacketDrain(conn)
	stopKeepAlive := startPortalKeepAlive(conn)
	instance.tick()
	stopKeepAlive()
	deadline = time.Now().Add(5 * time.Second)
	for player.dimensionID() != world.DimensionNether || player.portalCooldown.Load() <= 0 {
		if time.Now().After(deadline) {
			drain.stop(conn)
			t.Fatalf("创造模式未在下一 tick 传送（dim=%v）", player.dimensionID())
		}
		time.Sleep(5 * time.Millisecond)
	}
	respawnDeadline := time.Now().Add(5 * time.Second)
	for !drain.seen(protocol.PlayPacketIDRespawn) {
		if time.Now().After(respawnDeadline) {
			drain.stop(conn)
			t.Fatal("创造模式传送未发送 Respawn 包")
		}
		time.Sleep(5 * time.Millisecond)
	}
	drain.stop(conn)
	px, py, pz, _, _ := player.playerPosition()
	nether := instance.worldFor(world.DimensionNether)
	if got := netherPortalAxisAt(nether, px, py, pz); got != "z" {
		t.Fatalf("目标传送门轴 = %q, want z（应保持源门朝向）", got)
	}
	for dy := 0; dy <= 2; dy++ {
		state := nether.BlockAtNoLoad(int(math.Floor(px)), int(math.Floor(py))+dy, int(math.Floor(pz)))
		_, props, ok := registry.StateProps(state)
		if !ok || props["axis"] != "z" {
			t.Fatalf("目标传送门方块 y+%d 轴 = %q, want z", dy, props["axis"])
		}
	}
}

// startPortalKeepAlive 在 race/首次维度生成阻塞测试线程期间周期性发送
// Client Tick End，保持服务端读循环活跃（默认 playTimeout=30s）。
func startPortalKeepAlive(conn net.Conn) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				_ = protocol.WritePacketWithCompression(conn,
					protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientTickEnd),
					compressionThreshold)
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

// portalPacketDrain 在测试不读取连接期间持续消费数据包，避免大区块流
// 填满套接字后触发服务端写超时断开（race/首次生成下界区块可能较慢）。
type portalPacketDrain struct {
	mu   sync.Mutex
	ids  []int32
	done chan struct{}
}

func startPortalPacketDrain(conn net.Conn) *portalPacketDrain {
	_ = conn.SetDeadline(time.Time{}) // 清除 joinAt 的 30 秒总超时；慢速 race 生成区块可能超过该值
	d := &portalPacketDrain{done: make(chan struct{})}
	go func() {
		defer close(d.done)
		for {
			packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
			if err != nil {
				return
			}
			id, _, err := protocol.DecodeVarInt(packet)
			if err != nil {
				continue
			}
			d.mu.Lock()
			d.ids = append(d.ids, id)
			d.mu.Unlock()
		}
	}()
	return d
}

func (d *portalPacketDrain) seen(id int32) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, got := range d.ids {
		if got == id {
			return true
		}
	}
	return false
}

func (d *portalPacketDrain) stop(conn net.Conn) {
	_ = conn.SetReadDeadline(time.Now())
	select {
	case <-d.done:
	case <-time.After(time.Second):
	}
	_ = conn.SetReadDeadline(time.Time{})
}

// waitForPosition 等待服务端读循环把会话位置更新到目标坐标（浮点容差 1e-6）。
func waitForPosition(t *testing.T, player *session, x, y, z float64) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		px, py, pz, _, _ := player.playerPosition()
		if math.Abs(px-x) < 1e-6 && math.Abs(py-y) < 1e-6 && math.Abs(pz-z) < 1e-6 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("位置未更新到 (%v,%v,%v)，当前 (%v,%v,%v)", x, y, z, px, py, pz)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestPortalSearchLowestYTieBreakSafeExitAndEndPlatformRegen(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	w := instance.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}

	portalX, ok := registry.BlockStateIDs["minecraft:nether_portal"]
	if !ok {
		t.Fatal("missing nether_portal state")
	}
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("missing stone state")
	}

	// 1. 等距下界传送门优先选最低 Y（PortalForcer thenComparingInt(getY)）。
	for y := 60; y <= 85; y++ {
		w.SetBlock(5, y, 5, world.AirBlock)
	}
	w.SetBlock(5, 65, 5, portalX) // dy = -5 -> distSq = 25
	w.SetBlock(5, 75, 5, portalX) // dy = +5 -> distSq = 25
	_, py, _, found := instance.findExistingNetherPortal(w, 5, 70, 5)
	if !found || py != 65 {
		t.Fatalf("findExistingNetherPortal tie-break y = %v (found=%v), want 65", py, found)
	}

	// 2. 出口落点优先选择头脚 2 格畅通且脚下有安全支撑方块的一侧。
	for dz := -1; dz <= 1; dz++ {
		for y := 64; y <= 67; y++ {
			w.SetBlock(5, y, 5+dz, world.AirBlock)
		}
	}
	w.SetBlock(5, 65, 5, portalX)
	// +Z 侧脚下悬空，-Z 侧脚下有石头支撑 -> 应选 -Z 侧（z=4.5）。
	w.SetBlock(5, 64, 4, stone)
	_, _, ez := netherPortalExitPosition(w, 5.5, 65.0, 5.5)
	if ez != 4.5 {
		t.Fatalf("netherPortalExitPosition z = %v, want 4.5 (solid footing side)", ez)
	}

	// 3. 末地出口平台每次进入均修复残缺黑曜石并清空上方 3 格障碍方块。
	end := instance.worldFor(world.DimensionEnd)
	if _, err := end.Chunk(100>>4, 0); err != nil {
		t.Fatal(err)
	}
	instance.ensureEndPlatform(end, 100, 0)
	// 故意挖掉一块边缘黑曜石并在中心上方放石头。
	end.SetBlock(102, endPlatformY-1, 2, world.AirBlock)
	end.SetBlock(100, endPlatformY+1, 0, stone)
	instance.ensureEndPlatform(end, 100, 0)
	if end.BlockAtNoLoad(102, endPlatformY-1, 2) != world.ObsidianBlock {
		t.Fatal("ensureEndPlatform did not restore missing corner obsidian")
	}
	if end.BlockAtNoLoad(100, endPlatformY+1, 0) != world.AirBlock {
		t.Fatal("ensureEndPlatform did not clear obstruction above platform")
	}
}
