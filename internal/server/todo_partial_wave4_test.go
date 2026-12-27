//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func startWave4TestServer(t *testing.T, cfg config.Config) (*Server, string) {
	t.Helper()
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	instance.keepAliveInterval = time.Hour
	instance.tickInterval = 0
	instance.chunkUnloadInterval = time.Hour
	instance.chunkUnloadGrace = 0
	instance.dimensionIdleGrace = time.Hour
	instance.playerAutosaveInterval = time.Hour
	instance.weatherEnabled = false

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	t.Cleanup(func() { _ = instance.closeWorlds() })
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-serveResult:
			if err != nil {
				t.Errorf("Serve() after cancellation: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Error("Serve() did not stop after context cancellation")
		}
	})
	return instance, listener.Addr().String()
}

// TestNBTQueryBlockAndEntityResponse 验证 1.21.11 F3+I NBT 调试查询：
//   - 2 级及以上管理员发送 Query Block NBT（0x01）与 Query Entity NBT（0x18）
//     收到 Tag Query Response（clientbound 0x79），包含对应 transactionID 与
//     网络 NBT 复合标签；
//   - 查询不存在的方块实体或实体 ID 返回 TAG_End（空负载，解码为 nil）；
//   - 非管理员请求被静默忽略，不会收到 0x79 回包且不断线。
func TestNBTQueryBlockAndEntityResponse(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = config.StringList{"QueryOp"}
	instance, addr := startWave4TestServer(t, cfg)
	opConn := joinAt(t, cfg, addr, "QueryOp")
	opSession := findSession(t, instance, "QueryOp")
	if opSession == nil {
		t.Fatal("op session not found")
	}

	// 1. 在已加载区块中写入一个带物品的箱子方块实体
	chestTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	if !ok {
		t.Fatal("missing minecraft:chest block_entity_type")
	}
	diamondID, err := registry.ItemID("minecraft:diamond")
	if err != nil {
		t.Fatalf("missing minecraft:diamond item: %v", err)
	}
	w := instance.worldFor(world.DimensionOverworld)
	if err := w.SetBlockEntity(2, 64, 3, world.BlockEntity{
		TypeID: chestTypeID,
		Items:  []world.ContainerItem{{ItemID: diamondID, Count: 5}},
	}); err != nil {
		t.Fatalf("SetBlockEntity: %v", err)
	}

	// 发送 Query Block NBT（0x01）命中该箱子
	blockPkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryBlockNBT)
	blockPkt = protocol.AppendVarInt(blockPkt, 101)
	blockPkt = protocol.AppendInt64(blockPkt, protocol.PackPosition(2, 64, 3))
	f40C2SWrite(t, opConn, blockPkt)

	resp := expectPlayPacket(t, opConn, protocol.PlayPacketIDTagQuery)
	txID, rawNBT, err := protocol.ParseTagQueryResponse(resp)
	if err != nil {
		t.Fatalf("ParseTagQueryResponse(block): %v", err)
	}
	if txID != 101 {
		t.Fatalf("block query txID = %d, want 101", txID)
	}
	compound, err := mcnbt.DecodeNetwork(rawNBT)
	if err != nil || compound == nil {
		t.Fatalf("DecodeNetwork(block) = (%v, %v), want non-nil compound", compound, err)
	}
	if compound["id"] != "minecraft:chest" || compound["x"] != int32(2) || compound["y"] != int32(64) || compound["z"] != int32(3) {
		t.Fatalf("unexpected block NBT header: %v", compound)
	}
	items, ok := compound["Items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("expected 1 item in chest NBT, got %v", compound["Items"])
	}

	// 2. 查询无方块实体坐标返回 TAG_End（nil compound）
	emptyBlockPkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryBlockNBT)
	emptyBlockPkt = protocol.AppendVarInt(emptyBlockPkt, 102)
	emptyBlockPkt = protocol.AppendInt64(emptyBlockPkt, protocol.PackPosition(4, 65, 4))
	f40C2SWrite(t, opConn, emptyBlockPkt)

	resp = expectPlayPacket(t, opConn, protocol.PlayPacketIDTagQuery)
	txID, rawNBT, err = protocol.ParseTagQueryResponse(resp)
	if err != nil {
		t.Fatalf("ParseTagQueryResponse(empty block): %v", err)
	}
	if txID != 102 {
		t.Fatalf("empty block query txID = %d, want 102", txID)
	}
	if compound, err := mcnbt.DecodeNetwork(rawNBT); err != nil || compound != nil {
		t.Fatalf("expected nil compound for empty block, got (%v, %v)", compound, err)
	}

	// 3. 生成一个带自定义名和标签的生物，发送 Query Entity NBT（0x18）
	zombie := instance.addMobSpawnConfigured(world.DimensionOverworld, mobZombie, 3.5, 64, 3.5, 0, false, func(m *mob) {
		m.CustomName = "BossZombie"
		m.NoAI = true
	})
	if zombie == nil {
		t.Fatal("failed to spawn zombie")
	}
	instance.setEntityTags(zombie.UUID, []string{"wave4_tag"})

	f40C2SWrite(t, opConn, f40C2SQueryEntityNBTPacket(201, zombie.ID))
	resp = expectPlayPacket(t, opConn, protocol.PlayPacketIDTagQuery)
	txID, rawNBT, err = protocol.ParseTagQueryResponse(resp)
	if err != nil {
		t.Fatalf("ParseTagQueryResponse(entity): %v", err)
	}
	if txID != 201 {
		t.Fatalf("entity query txID = %d, want 201", txID)
	}
	compound, err = mcnbt.DecodeNetwork(rawNBT)
	if err != nil || compound == nil {
		t.Fatalf("DecodeNetwork(entity) = (%v, %v), want non-nil compound", compound, err)
	}
	if compound["id"] != "minecraft:zombie" || compound["CustomName"] != "BossZombie" || compound["NoAI"] != int8(1) {
		t.Fatalf("unexpected zombie NBT: %v", compound)
	}
	tags, ok := compound["Tags"].([]any)
	if !ok || len(tags) != 1 || tags[0] != "wave4_tag" {
		t.Fatalf("expected Tags=[wave4_tag], got %v", compound["Tags"])
	}

	// 4. 查询不存在的实体 ID 返回 TAG_End
	f40C2SWrite(t, opConn, f40C2SQueryEntityNBTPacket(202, 999999))
	resp = expectPlayPacket(t, opConn, protocol.PlayPacketIDTagQuery)
	txID, rawNBT, err = protocol.ParseTagQueryResponse(resp)
	if err != nil || txID != 202 {
		t.Fatalf("ParseTagQueryResponse(missing entity) = (%d, %v)", txID, err)
	}
	if compound, err := mcnbt.DecodeNetwork(rawNBT); err != nil || compound != nil {
		t.Fatalf("expected nil compound for missing entity, got (%v, %v)", compound, err)
	}

	// 5. 非管理员查询被静默忽略，不收到 TagQueryResponse
	guestConn := joinAt(t, cfg, addr, "QueryGuest")
	f40C2SWrite(t, guestConn, f40C2SQueryEntityNBTPacket(301, opSession.entityID))
	f40C2SWrite(t, guestConn, blockPkt)
	ping := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPingRequest)
	ping = protocol.AppendInt64(ping, 7777)
	f40C2SWrite(t, guestConn, ping)
	for {
		pkt, err := protocol.ReadPacketWithCompression(guestConn, compressionThreshold)
		if err != nil {
			t.Fatalf("read guest packet: %v", err)
		}
		id, _, err := protocol.DecodeVarInt(pkt)
		if err != nil {
			t.Fatalf("decode guest packet id: %v", err)
		}
		if id == protocol.PlayPacketIDTagQuery {
			t.Fatal("non-op guest should not receive TagQueryResponse")
		}
		if id == protocol.PlayPacketIDPongResponse {
			break
		}
	}
}

// TestChunkBoundaryBlockLightAndEntityConsistency 验证区块边界（x=15 / x=16）处
// 方块更新、跨区块光照传播与实体跨边界移动不闪烁、不重复、不丢失。
func TestChunkBoundaryBlockLightAndEntityConsistency(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BoundaryTester")
	player := findSession(t, instance, "BoundaryTester")
	if player == nil {
		t.Fatal("player session not found")
	}

	w := instance.worldFor(world.DimensionOverworld)
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatalf("load chunk (0,0): %v", err)
	}
	if _, err := w.Chunk(1, 0); err != nil {
		t.Fatalf("load chunk (1,0): %v", err)
	}
	player.setPlayerPosition(15.5, 64, 8.5, 0, 0)

	// 1. 跨区块方块与光照：在 (15, 64, 8) 放置火把，验证相邻区块 (16, 64, 8) 方块光传播
	torchState, ok := registry.BlockStateIDs["minecraft:torch"]
	if !ok {
		t.Fatal("missing minecraft:torch state")
	}
	w.SetBlock(15, 64, 8, torchState)
	w.SetBlock(16, 64, 8, 0)
	for w.PendingLightUpdates() > 0 {
		w.ProcessLightUpdates(1 << 20)
	}

	if got := w.BlockAt(15, 64, 8); got != torchState {
		t.Fatalf("block at (15,64,8) = %d, want torch %d", got, torchState)
	}
	if light := w.LightAt(16, 64, 8, false); light < 12 {
		t.Fatalf("cross-boundary block light at (16,64,8) = %d, want >= 12", light)
	}

	// 破坏火把后跨区块光照回落，无残留闪烁
	w.SetBlock(15, 64, 8, 0)
	for w.PendingLightUpdates() > 0 {
		w.ProcessLightUpdates(1 << 20)
	}
	if light := w.LightAt(16, 64, 8, false); light != 0 {
		t.Fatalf("block light at (16,64,8) after torch removal = %d, want 0", light)
	}

	// 2. 实体跨区块边界移动：AddEntity 只发一次，不重复、不提前移除
	cow := instance.addMobSpawnConfigured(world.DimensionOverworld, mobCow, 15.5, 64, 8.5, 0, false, func(m *mob) {
		m.NoAI = true
	})
	if cow == nil {
		t.Fatal("failed to spawn cow")
	}
	instance.tick()

	positions := []float64{16.5, 15.5, 16.8}
	for _, x := range positions {
		instance.entityMu.Lock()
		cow.X = x
		instance.entityMu.Unlock()
		instance.tick()
	}

	ping := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPingRequest)
	ping = protocol.AppendInt64(ping, 8888)
	f40C2SWrite(t, conn, ping)

	addCount := 0
	removeCount := 0
	for {
		pkt, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
		if err != nil {
			t.Fatalf("read packet: %v", err)
		}
		id, offset, err := protocol.DecodeVarInt(pkt)
		if err != nil {
			t.Fatalf("decode packet id: %v", err)
		}
		switch id {
		case protocol.PlayPacketIDAddEntity:
			entID, _, err := protocol.DecodeVarInt(pkt[offset:])
			if err == nil && entID == cow.ID {
				addCount++
			}
		case protocol.PlayPacketIDEntityDestroy:
			count, off, err := protocol.DecodeVarInt(pkt[offset:])
			if err == nil {
				cur := offset + off
				for i := int32(0); i < count; i++ {
					remID, step, err := protocol.DecodeVarInt(pkt[cur:])
					if err != nil {
						break
					}
					cur += step
					if remID == cow.ID {
						removeCount++
					}
				}
			}
		case protocol.PlayPacketIDPongResponse:
			goto done
		}
	}
done:
	if addCount != 1 {
		t.Fatalf("cow AddEntity count across chunk boundary = %d, want 1", addCount)
	}
	if removeCount != 0 {
		t.Fatalf("cow was unexpectedly removed %d times while inside view distance", removeCount)
	}
}

// TestHighConcurrencyLoginTeleportExplosionStress 验证高并发登录/传送/爆炸
// 压力场景下无 panic、无死锁、会话与实体清理完整。
func TestHighConcurrencyLoginTeleportExplosionStress(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.MaxPlayers = 32
	cfg.ViewDistance = 2
	cfg.Ops = config.StringList{"StressOp"}

	instance, addr := startWave4TestServer(t, cfg)

	const clientCount = 8
	var wg sync.WaitGroup
	errCh := make(chan error, clientCount)

	// 后台并发推进服务端 tick 与爆炸
	stopTick := make(chan struct{})
	tickDone := make(chan struct{})
	go func() {
		defer close(tickDone)
		for i := 0; ; i++ {
			select {
			case <-stopTick:
				return
			default:
			}
			instance.tick()
			if i%3 == 0 {
				bx := float64((i%4)*8) + 0.5
				instance.explode(world.DimensionOverworld, bx, 65, 0.5, 3.0, 3.0, "", false)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	for i := 0; i < clientCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			name := fmt.Sprintf("Stress_%02d", idx)
			conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
			if err != nil {
				errCh <- fmt.Errorf("%s dial: %w", name, err)
				return
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
			if err := performLoginToPlay(conn, cfg.ProtocolVersion, name); err != nil {
				errCh <- fmt.Errorf("%s login: %w", name, err)
				return
			}
			// 并发跨区块传送
			if s := findSessionNoFail(instance, name); s != nil {
				for step := 0; step < 4; step++ {
					tx := float64((idx*17+step*19)%48) + 0.5
					tz := float64((idx*13+step*11)%48) + 0.5
					_ = s.teleportTo(world.DimensionOverworld, tx, 66, tz, 0, 0)
					time.Sleep(5 * time.Millisecond)
				}
			}
		}(i)
	}

	wg.Wait()
	close(stopTick)
	<-tickDone
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}

	// 等待全部连接断开并确认在线玩家表归零
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap := instance.playersSnap.Load()
		if snap == nil || len(*snap) == 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	snap := instance.playersSnap.Load()
	count := 0
	if snap != nil {
		count = len(*snap)
	}
	t.Fatalf("expected 0 active sessions after stress test, got %d", count)
}

func findSessionNoFail(instance *Server, name string) *session {
	if snap := instance.playersSnap.Load(); snap != nil {
		for _, s := range *snap {
			if s != nil && s.name == name && s.isJoined() {
				return s
			}
		}
	}
	return nil
}

func performLoginToPlay(conn net.Conn, protocolVersion int32, name string) error {
	hs := protocol.AppendVarInt(nil, 0x00)
	hs = protocol.AppendVarInt(hs, protocolVersion)
	hs = appendTestString(hs, "127.0.0.1")
	hs = append(hs, 0x63, 0xDD)
	hs = protocol.AppendVarInt(hs, 2)
	if err := protocol.WritePacket(conn, hs); err != nil {
		return err
	}
	ls := protocol.AppendVarInt(nil, 0x00)
	ls = appendTestString(ls, name)
	uuid := protocol.OfflineUUID(name)
	ls = append(ls, uuid[:]...)
	if err := protocol.WritePacket(conn, ls); err != nil {
		return err
	}
	var threshold int32 = -1
	for {
		var pkt []byte
		var err error
		if threshold < 0 {
			pkt, err = protocol.ReadPacket(conn)
		} else {
			pkt, err = protocol.ReadPacketWithCompression(conn, threshold)
		}
		if err != nil {
			return err
		}
		id, off, err := protocol.DecodeVarInt(pkt)
		if err != nil {
			return err
		}
		switch id {
		case 0x03: // Set Compression
			tVal, _, err := protocol.DecodeVarInt(pkt[off:])
			if err != nil {
				return err
			}
			threshold = tVal
		case 0x02: // Login Success
			ack := protocol.AppendVarInt(nil, 0x03)
			if err := protocol.WritePacketWithCompression(conn, ack, threshold); err != nil {
				return err
			}
			goto configStage
		}
	}
configStage:
	for {
		pkt, err := protocol.ReadPacketWithCompression(conn, threshold)
		if err != nil {
			return err
		}
		id, _, err := protocol.DecodeVarInt(pkt)
		if err != nil {
			return err
		}
		if id == 0x0E { // Select Known Packs
			packs := protocol.AppendVarInt(nil, 0x07)
			packs = protocol.AppendVarInt(packs, 1)
			packs = appendTestString(packs, "minecraft")
			packs = appendTestString(packs, "core")
			packs = appendTestString(packs, "1.21.11")
			if err := protocol.WritePacketWithCompression(conn, packs, threshold); err != nil {
				return err
			}
			continue
		}
		if id == 0x03 { // Finish Configuration
			fin := protocol.AppendVarInt(nil, 0x03)
			if err := protocol.WritePacketWithCompression(conn, fin, threshold); err != nil {
				return err
			}
			break
		}
	}
	for {
		pkt, err := protocol.ReadPacketWithCompression(conn, threshold)
		if err != nil {
			return err
		}
		id, _, err := protocol.DecodeVarInt(pkt)
		if err != nil {
			return err
		}
		if id == protocol.PlayPacketIDLogin {
			return nil
		}
	}
}
