//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"io"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// joinServer 启动一台测试服务器并完成一名玩家的完整登录流程
// （握手 → 登录 → 配置 → 进入世界），返回服务器实例与已就绪的连接。
// 后台实体 Tick 被禁用，测试通过 instance.tick() 手动驱动以获得确定性。
// setSessionWriter 在 writeMu 下替换会话 writer，避免与 Play 阶段异步写循环竞态。
func setSessionWriter(player *session, writer io.Writer) {
	player.writeMu.Lock()
	player.writer = writer
	player.writeMu.Unlock()
}

func joinServer(t *testing.T, cfg config.Config, name string) (*Server, net.Conn) {
	t.Helper()
	return joinServerObserved(t, cfg, name)
}

// joinServerObserved 与 joinServer 相同，但把加入流程中的每个 Play 数据包
// 交给 observers（用于断言脚本外的初始数据包，如配方书）。
func joinServerObserved(t *testing.T, cfg config.Config, name string, observers ...func(id int32, payload []byte)) (*Server, net.Conn) {
	t.Helper()
	cfg.ViewDistance = 2 // 测试用小视距，减少区块生成量
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.keepAliveInterval = time.Hour // 测试期间不需要 Keep Alive
	instance.playTimeout = time.Hour       // race 下真实维度生成可能超过 30s
	instance.tickInterval = 0              // 手动驱动 Tick
	// 后台区块卸载由测试显式调用 unloadFarChunks 驱动：避免周期卸载在
	// “加载区块 → 断言数量”之间存在竞态（-race 或慢机器下必现）。
	instance.chunkUnloadInterval = time.Hour
	// 卸载宽限为 0：直接调用 unloadFarChunks 时立即卸载（与既有断言一致，
	// 宽限/维度空闲行为由专门测试覆盖）。
	instance.chunkUnloadGrace = 0
	instance.dimensionIdleGrace = time.Hour
	instance.playerAutosaveInterval = time.Hour // 玩家数据由测试显式保存/断言
	// 天气关闭：随机天气会在长时间 tick 的用例（农业/火焰/生物）里突然下雨，
	// 也会给加入流程注入 3 个 Game Event 包；天气行为由 weather_test.go 显式驱动。
	instance.weatherEnabled = false
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	// 先注册世界清理，再注册 Serve 取消：Cleanup 为 LIFO，因此先停止
	// Serve/连接，最后关闭维度并释放 region 句柄，避免 Windows 上
	// TempDir 删除仍打开的 .mca 文件。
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

	return instance, joinAt(t, cfg, listener.Addr().String(), name, observers...)
}

// joinAt 连接到地址 addr 上的测试服务器并完成完整进入世界流程
// （握手 → 登录 → 配置 → 初始数据包），返回就绪的连接。
// 命令树之后服务器会发送玩家物品栏窗口（窗口 0）的完整内容包，
// 新玩家与恢复存档的玩家都会收到。
// observers 会收到 Play 阶段加入流程中读到的每个数据包（含被跳过的），
// 用于在加入流程中断言特定数据包（如聊天会话分发）。
func joinAt(t *testing.T, cfg config.Config, addr, name string, observers ...func(id int32, payload []byte)) net.Conn {
	t.Helper()
	observe := func(id int32, payload []byte) {
		for _, observer := range observers {
			observer(id, payload)
		}
	}
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	// 与 playPacketTimeout 一致：race 模式下真实下界首次生成可能超过
	// 60 秒，旧的 30 秒连接 deadline 会先于 expectPlayPacket 触发超时。
	if err := conn.SetDeadline(time.Now().Add(playPacketTimeout)); err != nil {
		t.Fatal(err)
	}

	// 握手（next state = 2，登录）
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, cfg.ProtocolVersion)
	handshake = appendTestString(handshake, "localhost")
	handshake = append(handshake, 0x63, 0xDD)
	handshake = protocol.AppendVarInt(handshake, 2)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}

	// Login Start
	loginStart := protocol.AppendVarInt(nil, 0)
	loginStart = appendTestString(loginStart, name)
	uuid := protocol.OfflineUUID(name)
	loginStart = append(loginStart, uuid[:]...)
	if err := protocol.WritePacket(conn, loginStart); err != nil {
		t.Fatal(err)
	}

	// Set Compression
	setCompression, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if id, _, err := protocol.DecodeVarInt(setCompression); err != nil || id != 3 {
		t.Fatalf("expected set compression, got %#x (err=%v)", id, err)
	}
	// Login Success
	if id, _ := readCompressedPacket(t, conn); id != 2 {
		t.Fatalf("expected login success, got %#x", id)
	}
	// Login Acknowledged
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 3), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// 配置阶段：Brand → Feature Flags → Known Packs →（可选）Server Links
	configPackets := []int32{0x01, 0x0C, 0x0E}
	if len(cfg.ServerLinks) > 0 {
		configPackets = append(configPackets, protocol.ConfigPacketIDServerLinks)
	}
	for _, want := range configPackets {
		if id, _ := readCompressedPacket(t, conn); id != want {
			t.Fatalf("expected configuration packet %#x, got %#x", want, id)
		}
	}
	knownPacks := protocol.AppendVarInt(nil, 0x07)
	knownPacks = protocol.AppendVarInt(knownPacks, 1)
	knownPacks = appendTestString(knownPacks, "minecraft")
	knownPacks = appendTestString(knownPacks, "core")
	knownPacks = appendTestString(knownPacks, "1.21.11")
	if err := protocol.WritePacketWithCompression(conn, knownPacks, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	for range registry.Synchronized() {
		if id, _ := readCompressedPacket(t, conn); id != 0x07 {
			t.Fatalf("expected registry data, got %#x", id)
		}
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x0D {
		t.Fatalf("expected update tags, got %#x", id)
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x03 {
		t.Fatalf("expected finish configuration, got %#x", id)
	}
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 0x03), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// Play 阶段初始包（启用世界边界时会先收到初始化边界包）
	initial := []int32{0x30, protocol.PlayPacketIDEntityEvent, protocol.PlayPacketIDChangeDifficulty, 0x5F}
	if cfg.WorldBorderSize > 0 {
		initial = append(initial, 0x2A)
	}
	initial = append(initial, 0x26, 0x5C)
	for _, want := range initial {
		expectPlayPacketObserved(t, conn, want, observe)
	}
	// 出生点视距内的区块。
	chunkCount := (2*cfg.ViewDistance + 1) * (2*cfg.ViewDistance + 1)
	for i := 0; i < chunkCount; i++ {
		expectPlayPacketObserved(t, conn, protocol.PlayPacketIDChunkData, observe)
	}
	for _, want := range []int32{0x46, 0x44, 0x77, 0x10} {
		expectPlayPacketObserved(t, conn, want, observe)
	}
	// 玩家物品栏窗口（窗口 0）的完整内容。
	expectPlayPacketObserved(t, conn, protocol.PlayPacketIDContainerSetContent, observe)
	expectPlayPacketObserved(t, conn, protocol.PlayPacketIDUpdateHealth, observe)
	// 世界时间与经验条：下界/末地为固定时间，不发送时间更新包，因此
	// UpdateHealth 之后可能直接是经验条包。
	for {
		id, payload := readCompressedPacket(t, conn)
		observe(id, payload)
		if id == 0x2B {
			replyKeepAlive(t, conn, payload)
			continue
		}
		// 玩家基础元数据（主手/吸收/分数）可在生命值包之后到达。
		if id == protocol.PlayPacketIDEntityMetadata {
			continue
		}
		if id == protocol.PlayPacketIDUpdateTime {
			expectPlayPacketObserved(t, conn, protocol.PlayPacketIDSetExperience, observe)
			break
		}
		if id == protocol.PlayPacketIDSetExperience {
			break
		}
		t.Fatalf("expected update time or experience packet, got %#x", id)
	}
	// 确认传送
	confirm := protocol.AppendVarInt(nil, 0x00)
	confirm = protocol.AppendVarInt(confirm, 1)
	if err := protocol.WritePacketWithCompression(conn, confirm, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	return conn
}

// findSession 返回指定名字、且已完成进入世界初始化的在线会话。
//
// joinAt 读完客户端可见的初始数据包后返回，但服务端是在发送这些包之后才
// 调用 markJoined 的；在慢机器/CI 上，测试线程可能先一步执行到这里。这里
// 等待 isJoined，避免依赖调度顺序的偶发失败（TestChunkBatchOnMove 曾因此
// 在 CI 报“没有已进入世界的会话”）。
func findSession(t *testing.T, instance *Server, name string) *session {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var found *session
	for {
		instance.mu.Lock()
		for _, player := range instance.players {
			if player.name == name {
				found = player
				break
			}
		}
		joined := found != nil && found.isJoined()
		instance.mu.Unlock()
		if joined {
			return found
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if found == nil {
		t.Fatalf("session %q not found", name)
	}
	t.Fatalf("session %q 尚未完成进入世界初始化", name)
	return nil
}

// sendChatCommand 发送一条聊天栏命令。
func sendChatCommand(t *testing.T, conn net.Conn, command string) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommand)
	packet = appendTestString(packet, command)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// sendAttack 发送一次攻击实体的交互包。
func sendAttack(t *testing.T, conn net.Conn, targetID int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDInteract)
	packet = protocol.AppendVarInt(packet, targetID)
	packet = protocol.AppendVarInt(packet, protocol.InteractActionAttack)
	packet = protocol.AppendBool(packet, false)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestMobCombatFlow 验证：生成生物 → 抬手后才攻击（挥手动动画/受伤动画/伤害/
// 生命/音效）→ 玩家攻击（受击无敌帧）并击杀生物（痛动画 → 死亡事件 → 移除）。
func TestMobCombatFlow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Fighter")
	// 固定为夜晚：白天阳光下亡灵会持续被点燃（原版行为），
	// 避免日光燃烧干扰本用例的断言。
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Fighter")

	// 在玩家旁边生成僵尸（1 格距离，在攻击范围内）。
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	mob := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+1)

	spawnPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)
	_, offset, err := protocol.DecodeVarInt(spawnPacket)
	if err != nil {
		t.Fatal(err)
	}
	entityID, _, err := protocol.DecodeVarInt(spawnPacket[offset:])
	if err != nil || entityID != mob.ID {
		t.Fatalf("add entity ID = %d, want %d (err=%v)", entityID, mob.ID, err)
	}

	// 推进一帧：刚进入攻击距离只会抬手，不应立即造成伤害。
	instance.tick()
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("player was damaged during windup: %v", health)
	}

	// 抬手（0.5 秒）结束后的那一击：先挥手、再玩家受伤动画与伤害结算。
	for i := 0; i < mobAttackWindupTicks+2; i++ {
		instance.tick()
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDAnimate)
	expectPlayPacket(t, conn, protocol.PlayPacketIDHurtAnimation)
	damagePacket := expectPlayPacket(t, conn, protocol.PlayPacketIDDamageEvent)
	_, offset, err = protocol.DecodeVarInt(damagePacket)
	if err != nil {
		t.Fatal(err)
	}
	victimID, tail, err := protocol.DecodeVarInt(damagePacket[offset:])
	if err != nil || victimID != player.entityID {
		t.Fatalf("damage event victim = %d, want %d (err=%v)", victimID, player.entityID, err)
	}
	offset += tail
	damageType, tail, err := protocol.DecodeVarInt(damagePacket[offset:])
	if err != nil || damageType != instance.mobAttackDamageTypeID {
		t.Fatalf("damage type = %d, want %d (err=%v)", damageType, instance.mobAttackDamageTypeID, err)
	}
	offset += tail
	causeID, _, err := protocol.DecodeVarInt(damagePacket[offset:])
	if err != nil || causeID != mob.ID+1 {
		t.Fatalf("damage cause = %d, want %d (err=%v)", causeID, mob.ID+1, err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	health, _, _ := player.healthStatus()
	if want := float32(maxPlayerHealth - mobKinds[mobZombie].damage); health != want {
		t.Fatalf("player health = %v, want %v", health, want)
	}

	// 手持钻石剑攻击（基础 7 点）：3 次命中（21 点）击杀 20 点生命的僵尸；
	// 生物有 0.5 秒受击无敌帧，两次攻击之间推进 tick 以充满攻击冷却。
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{
		ItemID: mustItemID(t, "minecraft:diamond_sword"), Count: 1,
	})
	for hit := 0; hit < 2; hit++ {
		sendAttack(t, conn, mob.ID)
		expectPlayPacket(t, conn, protocol.PlayPacketIDHurtAnimation)
		// 推进足够 tick：受击无敌帧 10 tick、钻石剑攻击冷却 12.5 tick，
		// 少推进会让下一击的蓄力倍率不足（原版 1.9+ 行为）。
		for i := 0; i < 20; i++ {
			instance.tick()
		}
	}
	sendAttack(t, conn, mob.ID)
	expectPlayPacket(t, conn, protocol.PlayPacketIDEntityEvent)

	// 死亡动画结束后应移除实体。
	for i := 0; i < mobDeathTicks; i++ {
		instance.tick()
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDEntityDestroy)
	instance.entityMu.Lock()
	_, stillThere := instance.mobs[mob.ID]
	remaining := len(instance.mobs)
	instance.entityMu.Unlock()
	if stillThere {
		t.Fatalf("attacked zombie still alive (mobs=%d)", remaining)
	}
}

// TestMobAttackBlockedByWall 验证隔墙（视线被方块遮挡）时生物无法攻击玩家，
// 移除遮挡后抬手结束即可攻击。
func TestMobAttackBlockedByWall(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Walled")
	// 固定为夜晚：白天阳光下亡灵会持续被点燃（原版行为），
	// 避免日光燃烧干扰本用例的断言。
	instance.worldAge.Store(worldNightStart)
	player := findSession(t, instance, "Walled")

	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	// 铺平玩家与生物之间的通道（新地形可能起伏/有植被），保证视线判定确定性。
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	floorY := int(math.Floor(spawnY)) - 1
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 4; dz++ {
			instance.testWorld().SetBlock(baseX+dx, floorY, baseZ+dz, world.StoneBlock)
			// 清空到远高于地表：出生点可能紧邻山坡/树冠。
			for dy := 1; dy <= 12; dy++ {
				instance.testWorld().SetBlock(baseX+dx, floorY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, spawnX, spawnY, spawnZ+2.4)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	// 固定成年并模拟“玩家先攻击僵尸”，让 HurtByTargetGoal 在隔墙时仍
	// 保持玩家目标；本用例验证的是 attackPathClear 的隔墙攻击拦截，
	// 不是 NearestAttackableTargetGoal 的视线索敌。
	instance.entityMu.Lock()
	zombie.Baby = false
	zombie.HurtByName = player.name
	zombie.HurtByTicks = 10000
	instance.entityMu.Unlock()
	expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)

	// 在生物与玩家之间（z=1 列）的眼睛高度放置石头。
	eyeY := int(math.Floor(spawnY + mobEyeHeight))
	if !instance.testWorld().SetBlock(baseX, eyeY, baseZ+1, world.StoneBlock) {
		t.Fatal("无法放置遮挡方块")
	}
	// 20 tick 后玩家仍不应受伤。
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth {
		t.Fatalf("player was hit through a wall: %v", health)
	}

	// 移除遮挡后，把僵尸放到近距离并清零抬手计时，验证攻击路径恢复。
	// 不依赖僵尸自己的走位（不同随机地形/幼年判定会让固定 tick 预算抖动）。
	instance.testWorld().SetBlock(baseX, eyeY, baseZ+1, world.AirBlock)
	instance.entityMu.Lock()
	zombie.X, zombie.Y, zombie.Z = spawnX, spawnY, spawnZ+1.2
	zombie.AttackCooldown = 0
	zombie.WasInRange = false
	instance.entityMu.Unlock()
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDAnimate)
	if health, _, _ := player.healthStatus(); health != maxPlayerHealth-mobKinds[mobZombie].damage {
		t.Fatalf("player health = %v after removing the wall", health)
	}
}

func TestPlayerEntityInteractionRangeMatchesVanillaAttribute(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(px, py, pz, 0, 0)
	baseX, baseZ := int(math.Floor(px)), int(math.Floor(pz))
	clearCorridor(instance, baseX, int(math.Floor(py))-1, baseZ, 4, 2)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, px+4, py, pz)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}

	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health := zombie.Health
	instance.entityMu.Unlock()
	if health != mobKinds[mobZombie].health {
		t.Fatalf("survival attack at four blocks changed health to %v", health)
	}
	if !attackPathClear(instance.worldFor(world.DimensionOverworld), px, py+mobEyeHeight, pz,
		px+4, py+mobEyeHeight, pz) {
		t.Fatal("test attack path is blocked")
	}

	player.setGameMode(uint8(config.GameModeCreative))
	instance.handleAttack(player, zombie.ID)
	instance.entityMu.Lock()
	health = zombie.Health
	instance.entityMu.Unlock()
	if health >= mobKinds[mobZombie].health {
		t.Fatalf("creative attack at four blocks did not damage zombie: health=%v", health)
	}
}

// TestWorldBorderLimitsMobSpawn 验证启用世界边界后生物只会生成在边界内。
func TestWorldBorderLimitsMobSpawn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	// 边界半边长 256 格：出生点搜索会在边界内找陆地（默认 128 的边界内
	// 可能全是海洋，导致玩家出生在海上、周围没有可刷怪的地面）。
	cfg.WorldBorderSize = 512
	cfg.SpawnMonsters = true
	cfg.MaxMobs = 8
	instance, conn := joinServer(t, cfg, "Borderer")
	_ = conn
	// 怪物只在夜间生成。
	instance.worldAge.Store(worldNightStart)
	players := instance.playerSnapshot()

	spawned := 0
	for attempt := 0; attempt < 200 && spawned == 0; attempt++ {
		instance.trySpawnMob(players)
		instance.entityMu.Lock()
		spawned = len(instance.mobs)
		instance.entityMu.Unlock()
	}
	if spawned == 0 {
		t.Fatal("expected at least one mob to spawn inside the border")
	}
	half := float64(cfg.WorldBorderSize) / 2
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, m := range instance.mobs {
		if math.Abs(m.X) > half+1 || math.Abs(m.Z) > half+1 {
			t.Fatalf("mob spawned outside the world border: (%v, %v)", m.X, m.Z)
		}
	}
}

// TestPlayerDeathAndRespawn 验证玩家死亡（生命归零、死亡消息、免疫后续伤害）
// 与重生（Respawn → 区块重发 → 位置 → 满生命）。
func TestPlayerDeathAndRespawn(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Victim")
	player := findSession(t, instance, "Victim")

	if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage should apply")
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDDamageEvent)
	healthPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	_, offset, err := protocol.DecodeVarInt(healthPacket)
	if err != nil {
		t.Fatal(err)
	}
	health, _, err := protocol.DecodeFloat32(healthPacket, offset)
	if err != nil || health != 0 {
		t.Fatalf("health after death = %v (err=%v)", health, err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	expectSystemChat(t, conn, "was slain by Zombie")
	if !player.isDead() {
		t.Fatal("player should be dead")
	}
	if instance.damagePlayer(player, 5, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("damage while dead must not apply")
	}

	// 客户端发送重生请求。
	respawn := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	respawn = protocol.AppendVarInt(respawn, 0)
	if err := protocol.WritePacketWithCompression(conn, respawn, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDRespawn)
	// 重生后必须重发“开始等待区块”（Game Event 13），否则客户端会卡在加载地形界面。
	event := expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent)
	_, offset, err = protocol.DecodeVarInt(event)
	if err != nil {
		t.Fatal(err)
	}
	if reason := event[offset]; reason != 13 {
		t.Fatalf("respawn game event = %d, want 13", reason)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetCenterChunk)
	expectPlayPacket(t, conn, protocol.PlayPacketIDChunkData)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)

	health, _, _ = player.healthStatus()
	if health != maxPlayerHealth || player.isDead() {
		t.Fatalf("after respawn: health=%v dead=%v", health, player.isDead())
	}
}

// TestGameModeCommand 验证 /gamemode 命令切换模式、发送 Game Event
// 以及创造模式的伤害免疫。
func TestGameModeCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, conn := joinServer(t, cfg, "Builder")
	player := findSession(t, instance, "Builder")
	if player.gameModeID() != uint8(config.GameModeSurvival) {
		t.Fatalf("default game mode = %d, want survival", player.gameModeID())
	}

	sendChatCommand(t, conn, "/gamemode creative")
	modePacket := expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent)
	_, offset, err := protocol.DecodeVarInt(modePacket)
	if err != nil {
		t.Fatal(err)
	}
	reason := modePacket[offset]
	value, _, err := protocol.DecodeFloat32(modePacket, offset+1)
	if err != nil || reason != 3 || value != float32(config.GameModeCreative) {
		t.Fatalf("game event = reason %d value %v (err=%v)", reason, value, err)
	}
	expectSystemChat(t, conn, "已将你的游戏模式设为 creative")
	if player.gameModeID() != uint8(config.GameModeCreative) {
		t.Fatalf("game mode = %d, want creative", player.gameModeID())
	}
	if instance.damagePlayer(player, 5, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("creative players must be immune to damage")
	}

	// 未知模式被拒绝。
	sendChatCommand(t, conn, "/gamemode hardcore")
	expectSystemChat(t, conn, "未知游戏模式")

	// 切回生存后可以受伤。
	sendChatCommand(t, conn, "/gamemode survival")
	expectPlayPacket(t, conn, protocol.PlayPacketIDGameEvent)
	expectSystemChat(t, conn, "已将你的游戏模式设为 survival")
	if !instance.damagePlayer(player, 5, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("damage should apply after switching back to survival")
	}
}

// TestMobSpawnAndCap 验证夜间自动生成（尝试多次后必定生成）与数量上限。
func TestMobSpawnAndCap(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = true
	cfg.MaxMobs = 1
	instance, conn := joinServer(t, cfg, "Spawner")
	// 怪物只在夜间生成。
	instance.worldAge.Store(worldNightStart)
	players := instance.playerSnapshot()

	spawned := false
	for attempt := 0; attempt < 50 && !spawned; attempt++ {
		instance.trySpawnMob(players)
		instance.entityMu.Lock()
		spawned = len(instance.mobs) > 0
		instance.entityMu.Unlock()
	}
	if !spawned {
		t.Fatal("expected a mob to spawn within 50 attempts")
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity)

	// 达到上限后不再生成。
	instance.trySpawnMob(players)
	instance.entityMu.Lock()
	count := len(instance.mobs)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("mob cap not respected: %d mobs", count)
	}
}
