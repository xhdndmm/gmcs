//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// trackedEntityIDs 返回会话当前跟踪（已下发给客户端）的实体 ID 集合。
func trackedEntityIDs(t *testing.T, instance *Server, player *session) map[int32]struct{} {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	out := make(map[int32]struct{})
	if tr := instance.entityTrack[player]; tr != nil {
		for _, id := range tr.ids.list {
			out[id] = struct{}{}
		}
	}
	return out
}

// parseAddEntityID 解析 Add Entity 负载开头的实体 ID（负载含包 ID 前缀）。
func parseAddEntityID(t *testing.T, payload []byte) int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("parse AddEntity packet id: %v", err)
	}
	id, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("parse AddEntity id: %v", err)
	}
	return id
}

// parseRemovedEntityIDs 解析 Remove Entities 负载中的实体 ID 集合
// （负载含包 ID 前缀；DecodeVarInt 的偏移相对子切片，必须累计）。
func parseRemovedEntityIDs(t *testing.T, payload []byte) map[int32]struct{} {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("parse RemoveEntities packet id: %v", err)
	}
	count, n, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("parse RemoveEntities count: %v", err)
	}
	offset += n
	out := make(map[int32]struct{}, count)
	for i := int32(0); i < count; i++ {
		id, n, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("parse RemoveEntities id %d: %v", i, err)
		}
		out[id] = struct{}{}
		offset += n
	}
	return out
}

// sendClientRespawn 发送 Client Status（action 0 = 请求重生）。
func sendClientRespawn(t *testing.T, conn net.Conn) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	packet = protocol.AppendVarInt(packet, 0)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestItemSentWhenPlayerApproaches 验证：实体在玩家 64 格外生成时不下发，
// 玩家靠近后由实体跟踪补发 Add Entity（单一玩家用掉落物驱动：
// 掉落物不会按距离反弃用）。
func TestItemSentWhenPlayerApproaches(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Approacher")
	player := findSession(t, instance, "Approacher")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	stack, err := item.FromName("minecraft:dirt", 1)
	if err != nil {
		t.Fatal(err)
	}
	dropped := instance.spawnItem(world.DimensionOverworld, stack, x+100, y, z, 0, 0, 0, 200)
	if dropped == nil {
		t.Fatal("spawnItem returned nil")
	}
	// 生成点在 64 格外：不应进入跟踪集。
	if _, ok := trackedEntityIDs(t, instance, player)[dropped.ID]; ok {
		t.Fatal("far item was tracked at spawn")
	}

	// 玩家靠近到 3 格：下一帧应补发 Add Entity。
	player.setPlayerPosition(x+97, y, z, 0, 0)
	runTicks(instance, 1)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != dropped.ID {
		t.Fatalf("AddEntity id = %d, want item %d", got, dropped.ID)
	}
	if _, ok := trackedEntityIDs(t, instance, player)[dropped.ID]; !ok {
		t.Fatal("item not tracked after approach")
	}
}

// TestEntityRemovedWhenPlayerLeavesRange 验证：实体离开移除范围（64+16 格滞回）
// 后，服务端向玩家下发 Remove Entities 并清理跟踪集。
func TestEntityRemovedWhenPlayerLeavesRange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Leaver")
	player := findSession(t, instance, "Leaver")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	stack, err := item.FromName("minecraft:dirt", 1)
	if err != nil {
		t.Fatal(err)
	}
	dropped := instance.spawnItem(world.DimensionOverworld, stack, x+10, y, z, 0, 0, 0, 200)
	if dropped == nil {
		t.Fatal("spawnItem returned nil")
	}
	// 10 格内生成：立即下发（消费 Add Entity 与本帧的其他包）。
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != dropped.ID {
		t.Fatalf("AddEntity id = %d, want item %d", got, dropped.ID)
	}

	// 移动到 110 格外：超过移除范围（80 格）。
	player.setPlayerPosition(x+120, y, z, 0, 0)
	runTicks(instance, 1)
	removePayload := expectPlayPacket(t, conn, protocol.PlayPacketIDRemoveEntities)
	if _, ok := parseRemovedEntityIDs(t, removePayload)[dropped.ID]; !ok {
		t.Fatalf("RemoveEntities does not contain item %d", dropped.ID)
	}
	if _, ok := trackedEntityIDs(t, instance, player)[dropped.ID]; ok {
		t.Fatal("item still tracked after leaving range")
	}
}

// TestMobSentToApproachingPlayer 验证多人场景：生物在距玩家 B 较远处生成
// （B 未收到 Add Entity），B 靠近后由实体跟踪补发；B 再次离开后收到移除。
func TestMobSentToApproachingPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（第二个玩家的 joinAt 依赖同一值）
	instance, connA := joinServer(t, cfg, "Alpha")
	playerA := findSession(t, instance, "Alpha")
	processBarrier(t, connA)

	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "Beta")
	playerB := findSession(t, instance, "Beta")
	processBarrier(t, connB)

	ax, ay, az, _, _ := playerA.playerPosition()
	bx, by, bz, _, _ := playerB.playerPosition()
	_ = bx
	_ = by

	// B 远离出生点：A 的玩家实体被移除。
	playerB.setPlayerPosition(bx+300, by, bz, 0, 0)
	runTicks(instance, 1)
	removePayload := expectPlayPacket(t, connB, protocol.PlayPacketIDRemoveEntities)
	if _, ok := parseRemovedEntityIDs(t, removePayload)[playerA.entityID]; !ok {
		t.Fatalf("RemoveEntities does not contain player entity %d", playerA.entityID)
	}

	// 生物在 A 附近生成：B 距离过远，不进入 B 的跟踪集。
	mob := instance.addMob(world.DimensionOverworld, mobZombie, ax+8, ay, az)
	if mob == nil {
		t.Fatal("addMob returned nil")
	}
	if _, ok := trackedEntityIDs(t, instance, playerB)[mob.ID]; ok {
		t.Fatal("far mob was tracked for Beta")
	}

	// B 靠近生物：下一帧补发 Add Entity（先于 A 的玩家实体）。
	playerB.setPlayerPosition(ax+5, ay, az, 0, 0)
	runTicks(instance, 1)
	payload := expectPlayPacket(t, connB, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != mob.ID {
		t.Fatalf("AddEntity id = %d, want mob %d", got, mob.ID)
	}
	tracked := trackedEntityIDs(t, instance, playerB)
	if _, ok := tracked[mob.ID]; !ok {
		t.Fatal("mob not tracked after approach")
	}

	// B 再次离开：生物与 A 的玩家实体都应被移除。
	playerB.setPlayerPosition(ax+300, ay, az, 0, 0)
	runTicks(instance, 1)
	removePayload = expectPlayPacket(t, connB, protocol.PlayPacketIDRemoveEntities)
	removed := parseRemovedEntityIDs(t, removePayload)
	if _, ok := removed[mob.ID]; !ok {
		t.Fatalf("RemoveEntities does not contain mob %d", mob.ID)
	}
	if _, ok := removed[playerA.entityID]; !ok {
		t.Fatalf("RemoveEntities does not contain player entity %d", playerA.entityID)
	}
}

// TestFrameTrackingSendsAllMetadata 回归 late-track 时 item frame 的 Add +
// item/direction/rotation 四个包都必须下发；trackAddOp 的固定槽位溢出不能
// 静默丢掉旋转元数据。
func TestFrameTrackingSendsAllMetadata(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FrameLate")
	player := findSession(t, instance, "FrameLate")
	processBarrier(t, conn)
	x, y, z, _, _ := player.playerPosition()
	frame := &frameEntity{
		ID:        instance.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       world.DimensionOverworld,
		X:         x + 100,
		Y:         y,
		Z:         z,
		Direction: 2,
	}
	instance.entityMu.Lock()
	if instance.frames == nil {
		instance.frames = make(map[int32]*frameEntity)
	}
	instance.frames[frame.ID] = frame
	instance.entityMu.Unlock()

	player.setPlayerPosition(x+97, y, z, 0, 0)
	runTicks(instance, 1)
	if got := parseAddEntityID(t, expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)); got != frame.ID {
		t.Fatalf("AddEntity id = %d, want frame %d", got, frame.ID)
	}
	for i := 0; i < 3; i++ {
		expectPlayPacket(t, conn, protocol.PlayPacketIDEntityMetadata)
	}
}

// TestPlayerEntitySentWhenOtherApproaches 验证玩家实体也走同一套跟踪：
// 远处玩家的实体在加入时不下发，靠近后补发（含皮肤与装备）。
func TestPlayerEntitySentWhenOtherApproaches(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // 与 joinServer 内部设置一致（第二个玩家的 joinAt 依赖同一值）
	instance, connA := joinServer(t, cfg, "FarAway")
	playerA := findSession(t, instance, "FarAway")
	processBarrier(t, connA)

	// A 远离出生点（同维度传送，不下发实体）。
	ax, ay, az, _, _ := playerA.playerPosition()
	playerA.setPlayerPosition(ax+500, ay, az, 0, 0)
	runTicks(instance, 1)

	// B 在出生点加入：A 不在视野内，B 不应跟踪 A 的实体。
	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "Newcomer")
	playerB := findSession(t, instance, "Newcomer")
	processBarrier(t, connB)
	if _, ok := trackedEntityIDs(t, instance, playerB)[playerA.entityID]; ok {
		t.Fatal("distant player was tracked at join")
	}

	// A 靠近 B：下一帧补发 A 的玩家实体（Add Entity 后跟皮肤元数据与装备）。
	bx, by, bz, _, _ := playerB.playerPosition()
	playerA.setPlayerPosition(bx+5, by, bz, 0, 0)
	runTicks(instance, 1)
	payload := expectPlayPacket(t, connB, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != playerA.entityID {
		t.Fatalf("AddEntity id = %d, want player %d", got, playerA.entityID)
	}
	// 随后应收到 Set Equipment（0x64，全部 6 槽）。
	expectPlayPacket(t, connB, protocol.PlayPacketIDSetEquipment)
	if _, ok := trackedEntityIDs(t, instance, playerB)[playerA.entityID]; !ok {
		t.Fatal("player entity not tracked after approach")
	}
}

// TestRespawnResendsNearbyEntities 验证死亡重生后：客户端清空世界，
// 服务端在 resume 后重新补发范围内实体。
func TestRespawnResendsNearbyEntities(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Reborn")
	player := findSession(t, instance, "Reborn")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	mob := instance.addMob(world.DimensionOverworld, mobZombie, x+8, y, z)
	if mob == nil {
		t.Fatal("addMob returned nil")
	}
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != mob.ID {
		t.Fatalf("initial AddEntity id = %d, want mob %d", got, mob.ID)
	}

	// 击杀玩家并请求重生。
	if !instance.damagePlayer(player, 1000, "test", 0, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("damagePlayer did not apply")
	}
	// 死亡伤害与生命值更新（0），作为死亡流程的屏障。
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	sendClientRespawn(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	// UpdateHealth 在 resume 之后发送：收到它说明重生流程已离开暂停窗口。
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)

	runTicks(instance, 1)
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
	if got := parseAddEntityID(t, payload); got != mob.ID {
		t.Fatalf("AddEntity after respawn = %d, want mob %d", got, mob.ID)
	}
	if _, ok := trackedEntityIDs(t, instance, player)[mob.ID]; !ok {
		t.Fatal("mob not tracked after respawn")
	}
}

// TestDimensionChangeResyncsEntities 验证跨维度传送后：新维度范围内的实体
// 会在 resume 后补发（旧实现只在玩家加入时下发一次实体）。
func TestDimensionChangeResyncsEntities(t *testing.T) {
	if raceInstrumentation {
		// 该用例依赖真实 TCP 的 Keep Alive/区块流时序；-race 下同步生成区块
		// 会超过 Keep Alive 窗口，属于测试环境限制而非实体重同步逻辑回归。
		// 非 race CI 与本地/Mi 全量仍执行本用例。
		t.Skip("dimension chunk streaming timing is not reliable under -race")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Traveler"}
	// 该用例使用假客户端，跨维度时不会完整消费区块流；缩小视距避免
	// -race/慢速 CI 下发送队列积压导致会话被关闭，使 AddEntity 永远等不到。
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, "Traveler")
	processBarrier(t, conn)
	player := findSession(t, instance, "Traveler")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionNether)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	floorY := int(math.Floor(spawnY)) - 1
	nether := instance.worldFor(world.DimensionNether)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			nether.SetBlock(baseX+dx, floorY, baseZ+dz, world.NetherrackBlock)
			for dy := 1; dy <= 3; dy++ {
				nether.SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	// 预生成下界出生点 5×5 区块：-race/慢速 CI 下同步生成 25 个区块可能
	// 超过 Keep Alive 窗口，导致 /dimension 的 chunk 流尚未结束就断线。
	centerCX, centerCZ := int(math.Floor(spawnX))>>4, int(math.Floor(spawnZ))>>4
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if _, err := nether.Chunk(centerCX+dx, centerCZ+dz); err != nil {
				t.Fatalf("preload nether chunk (%d,%d): %v", centerCX+dx, centerCZ+dz, err)
			}
		}
	}
	mob := instance.addMob(world.DimensionNether, mobZombie, spawnX, spawnY, spawnZ+2)
	if mob == nil {
		t.Fatal("addMob(nether) returned nil")
	}
	if _, ok := trackedEntityIDs(t, instance, player)[mob.ID]; ok {
		t.Fatal("nether mob was tracked while player is in overworld")
	}

	// 跨维度时 syncChunks 在会话读循环内同步生成/发送全部视距区块。
	// -race 下 25 个冷区块可能超过 Keep Alive 窗口（读循环无法处理客户端
	// keepalive 回复）；该用例验证实体重同步，不验证视距，临时缩到 1。
	instance.config.ViewDistance = 1
	sendChatCommand(t, conn, "/dimension the_nether")
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	// UpdateHealth 在 resume 之后发送：作为“已离开暂停窗口”的屏障。
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)

	// 跨维度后服务端会持续发送区块/实体包；用一个后台读取器边 drain 边等待
	// AddEntity，避免假客户端在 -race/慢速 CI 下不读包导致发送队列撑满、
	// 会话在 30 秒超时关闭（之后 AddEntity 永远不会到达）。
	added := make(chan int32, 1)
	readErr := make(chan error, 1)
	go func() {
		deadline := time.Now().Add(playPacketTimeout)
		for time.Now().Before(deadline) {
			_ = conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
			packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
			if err != nil {
				// SetReadDeadline 到期后 ReadPacket 可能返回包装过的超时错误；
				// 只要还没到总 deadline 就继续轮询，避免把 250ms 空闲误判为失败。
				if time.Now().Before(deadline) {
					continue
				}
				readErr <- err
				return
			}
			packetID, offset, err := protocol.DecodeVarInt(packet)
			if err != nil {
				readErr <- err
				return
			}
			if packetID == 0x2B && len(packet) >= offset+8 {
				reply := protocol.AppendVarInt(nil, 0x1B)
				reply = protocol.AppendInt64(reply, int64(binary.BigEndian.Uint64(packet[offset:])))
				_ = protocol.WritePacketWithCompression(conn, reply, compressionThreshold)
				continue
			}
			if packetID == protocol.PlayPacketIDAddEntity {
				id, _, err := protocol.DecodeVarInt(packet[offset:])
				if err != nil {
					readErr <- err
					return
				}
				added <- id
				return
			}
		}
		readErr <- fmt.Errorf("timed out waiting for AddEntity")
	}()
	runTicks(instance, 1)
	select {
	case got := <-added:
		if got != mob.ID {
			t.Fatalf("AddEntity in nether = %d, want mob %d", got, mob.ID)
		}
	case err := <-readErr:
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout))
	if id := player.dimensionID(); id != world.DimensionNether {
		t.Fatalf("player dimension = %v, want nether", id)
	}
}

// TestTrackedIDSetMaintainsIndex 验证跟踪集切片与下标的同步：
// 新增去重、删除交换、清空复用。遍历结果必须与成员判定一致。
func TestTrackedIDSetMaintainsIndex(t *testing.T) {
	set := newTrackedIDSet()
	for _, id := range []int32{7, 3, 9, 3, 11} {
		set.add(id)
	}
	if set.size() != 4 {
		t.Fatalf("去重后大小 = %d，want 4", set.size())
	}
	seen := make(map[int32]bool, len(set.list))
	for _, id := range set.list {
		if seen[id] {
			t.Fatalf("遍历出现重复 ID %d", id)
		}
		seen[id] = true
		if !set.has(id) || int(set.index[id]) < 0 || int(set.index[id]) >= len(set.list) || set.list[set.index[id]] != id {
			t.Fatalf("ID %d 的下标不一致", id)
		}
	}
	// 删除中间元素触发末尾交换。
	set.remove(3)
	if set.has(3) || set.size() != 3 {
		t.Fatalf("删除 3 后状态错误：size=%d has=%v", set.size(), set.has(3))
	}
	for i, id := range set.list {
		if int(set.index[id]) != i {
			t.Fatalf("删除后 ID %d 下标 = %d，want %d", id, set.index[id], i)
		}
	}
	// 删除不存在的 ID 不应改变状态。
	before := set.size()
	set.remove(42)
	if set.size() != before {
		t.Fatalf("删除不存在的 ID 改变了大小：%d → %d", before, set.size())
	}
	set.clear()
	if set.size() != 0 || len(set.index) != 0 {
		t.Fatalf("清空后仍有残留：size=%d index=%d", set.size(), len(set.index))
	}
	set.add(1)
	if !set.has(1) || set.size() != 1 {
		t.Fatal("清空后无法继续复用")
	}
	// 高 ID 回退到 map 路径；删除后位图/has 必须一致。
	const highID = trackedIDBitsetSize + 123
	set.add(highID)
	if !set.has(highID) {
		t.Fatal("高 ID 未被跟踪")
	}
	set.remove(highID)
	if set.has(highID) {
		t.Fatal("高 ID 删除后仍可见")
	}
	set.clear()
	if set.has(1) || set.has(highID) {
		t.Fatal("清空后位图仍有残留")
	}
}
