//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// gmcsload 是 gmcs 的简易负载压测客户端：模拟若干离线模式客户端完成
// 握手 → 登录 → 配置 → 进入世界，随后持续移动并回复 Keep Alive /
// Chunk Batch Received，用于观测服务器在并发连接下的表现。
//
// 说明：
//   - 仅支持离线模式（不实现加密/正版验证）；
//   - 报告的是客户端侧观测值（进入世界耗时、收包量与流量），
//     服务器侧 CPU/内存请配合 `pprof_address` 与系统工具观测；
//   - 单机 loopback 压测不代表真实网络环境。
//   - 默认（-random-move=true）每个客户端按序号均匀分布出发方向，并在
//     限定半径内随机换向，因此不会所有客户端挤在 +X 一条直线上；
//     -random-move=false 可退回“沿 +X 匀速”的确定性基线。
//   - 移动包按 tick 推进并使用 Position and Rotation，视角始终对准行进方向
//     （-rotate-interval 再叠加视角抖动），跳跃走近似原版抛物线，
//     死亡期间暂停移动、重生后等待服务器同步位置再继续。
//   - 可选的输入/视角/跳跃/挥手/攻击/聊天/命令/死亡重生行为用于覆盖更多
//     真实客户端路径。
//
// 用法：
//
//	go run ./cmd/gmcsload -addr 127.0.0.1:25565 -players 50 -duration 20s
//	go run ./cmd/gmcsload -random-move -move-radius 128 -players 20
//	go run ./cmd/gmcsload -sprint -jump-interval 2s -attack-interval 1s \
//	  -chat-interval 5s -command-interval 10s -players 20 -duration 1m
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gmcs/internal/protocol"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:25565", "服务器地址")
	players := flag.Int("players", 10, "并发客户端数")
	duration := flag.Duration("duration", 20*time.Second, "压测持续时间")
	ramp := flag.Duration("ramp", 50*time.Millisecond, "客户端启动间隔")
	prefix := flag.String("prefix", "LoadBot", "客户端用户名前缀")
	protocolVersion := flag.Int("protocol", 774, "协议版本（握手用）")
	moveInterval := flag.Duration("move-interval", 50*time.Millisecond, "移动包发送间隔（0 表示静止）")
	randomMove := flag.Bool("random-move", true, "随机方向移动（每个玩家方向不同；=false 时沿 +X 匀速移动）")
	moveRadius := flag.Float64("move-radius", 64, "随机移动距出生点的最大半径（0 表示不限）")
	moveTurn := flag.Duration("random-turn", 2*time.Second, "随机移动平均换向间隔（0 表示每个移动包都换向）")
	moveSeed := flag.Int64("move-seed", 1, "随机移动种子；每个客户端使用 seed+序号")
	sprint := flag.Bool("sprint", false, "发送疾跑输入，并允许更快的移动速度")
	sneak := flag.Bool("sneak", false, "持续发送潜行输入")
	speed := flag.Float64("speed", 0, "移动速度（方块/秒；0 表示按潜行/步行/疾跑取 1.3 / 4 / 5.6）")
	jumpInterval := flag.Duration("jump-interval", 0, "跳跃间隔（0 表示不跳）")
	rotateInterval := flag.Duration("rotate-interval", 0, "随机视角更新间隔（0 表示不转视角）")
	swingInterval := flag.Duration("swing-interval", 0, "挥手间隔（0 表示不挥手）")
	attackInterval := flag.Duration("attack-interval", 0, "攻击最近实体间隔（0 表示不攻击）")
	chatInterval := flag.Duration("chat-interval", 0, "发送聊天消息间隔（0 表示不聊天）")
	chatMessage := flag.String("chat", "gmcsload", "聊天消息内容")
	commandInterval := flag.Duration("command-interval", 0, "发送命令间隔（0 表示不发送）")
	commandText := flag.String("command", "/list", "重复发送的命令（可带或不带前导 /）")
	tickEnd := flag.Bool("tick-end", true, "每 tick 发送 Client Tick End（更接近真实客户端）")
	autoRespawn := flag.Bool("auto-respawn", true, "死亡后自动发送重生请求")
	verbose := flag.Bool("verbose", false, "打印每个客户端的分阶段耗时")
	flag.Parse()

	if *players < 1 {
		fmt.Fprintln(os.Stderr, "players 必须为正数")
		os.Exit(2)
	}
	if *duration <= 0 {
		fmt.Fprintln(os.Stderr, "duration 必须为正数")
		os.Exit(2)
	}
	if *moveRadius < 0 {
		fmt.Fprintln(os.Stderr, "move-radius 不能为负数")
		os.Exit(2)
	}
	if *moveTurn < 0 {
		fmt.Fprintln(os.Stderr, "random-turn 不能为负数")
		os.Exit(2)
	}
	if *speed < 0 {
		fmt.Fprintln(os.Stderr, "speed 不能为负数")
		os.Exit(2)
	}
	if *sneak && *sprint {
		// 原版客户端潜行时不会疾跑（按住 Shift 会取消疾跑），保持与之一致。
		fmt.Fprintln(os.Stderr, "sneak 与 sprint 互斥，已忽略 sprint")
		*sprint = false
	}
	if *speed == 0 {
		switch {
		case *sneak:
			*speed = 1.3 // 原版潜行速度 ≈ 1.31 方块/秒
		case *sprint:
			*speed = 5.6
		default:
			*speed = 4.0
		}
	}
	if *jumpInterval < 0 || *rotateInterval < 0 || *swingInterval < 0 ||
		*attackInterval < 0 || *chatInterval < 0 || *commandInterval < 0 {
		fmt.Fprintln(os.Stderr, "各类 interval 不能为负数")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *duration)
	defer cancel()

	results := make([]clientResult, *players)
	done := make(chan int, *players)
	start := time.Now()

	for i := 0; i < *players; i++ {
		cfg := clientConfig{
			addr:            *addr,
			name:            *prefix + strconv.Itoa(i),
			protocolVersion: int32(*protocolVersion),
			moveInterval:    *moveInterval,
			randomMove:      *randomMove,
			moveRadius:      *moveRadius,
			randomTurn:      *moveTurn,
			moveSeed:        *moveSeed + int64(i)*7919,
			// 让每个玩家从圆周上互不相同的方向出发：即使随机数序列相近，
			// 也不会出现所有客户端同向移动、区块请求集中在一条直线上的情况。
			startAngle:      2 * math.Pi * float64(i) / float64(*players),
			sprint:          *sprint,
			sneak:           *sneak,
			speed:           *speed,
			jumpInterval:    *jumpInterval,
			rotateInterval:  *rotateInterval,
			swingInterval:   *swingInterval,
			attackInterval:  *attackInterval,
			chatInterval:    *chatInterval,
			chatMessage:     *chatMessage,
			commandInterval: *commandInterval,
			commandText:     *commandText,
			tickEnd:         *tickEnd,
			autoRespawn:     *autoRespawn,
			verbose:         *verbose,
		}
		go func(index int, cfg clientConfig) {
			results[index] = runClient(ctx, cfg)
			done <- index
		}(i, cfg)
		if *ramp > 0 && i < *players-1 {
			select {
			case <-ctx.Done():
			case <-time.After(*ramp):
			}
		}
	}
	for i := 0; i < *players; i++ {
		<-done
	}

	report(results, time.Since(start), *players)
}

// clientConfig 是单个压测客户端的参数。
type clientConfig struct {
	addr            string
	name            string
	protocolVersion int32
	moveInterval    time.Duration
	randomMove      bool
	moveRadius      float64
	randomTurn      time.Duration
	moveSeed        int64
	startAngle      float64 // 初始行进方向（弧度）；随机漫游时作为基准角
	sprint          bool
	sneak           bool
	speed           float64
	jumpInterval    time.Duration
	rotateInterval  time.Duration
	swingInterval   time.Duration
	attackInterval  time.Duration
	chatInterval    time.Duration
	chatMessage     string
	commandInterval time.Duration
	commandText     string
	tickEnd         bool
	autoRespawn     bool
	verbose         bool
}

// fastPacketIDLimit 是使用定长数组统计包计数与字节数的 ID 上限（覆盖常见 Play 包）。
const fastPacketIDLimit = 256

// clientResult 是单个压测客户端的观测结果。
type clientResult struct {
	name          string
	joinTime      time.Duration // 从连接建立到收到首个 Play 包
	packets       int64
	bytes         int64
	packetsByID   [fastPacketIDLimit]int64
	bytesByIDFast [fastPacketIDLimit]int64
	byID          map[int32]int64
	bytesByID     map[int32]int64
	disconnect    string
	err           error
	deaths        int64
	respawns      int64
	attacks       int64
	chats         int64
	commands      int64
}

func (r *clientResult) recordPacket(id int32, size int) {
	n := int64(size)
	r.packets++
	r.bytes += n
	if uint32(id) < fastPacketIDLimit {
		r.packetsByID[id]++
		r.bytesByIDFast[id] += n
		return
	}
	if r.byID == nil {
		r.byID = make(map[int32]int64, 8)
		r.bytesByID = make(map[int32]int64, 8)
	}
	r.byID[id]++
	r.bytesByID[id] += n
}

// trackedEntity 是模拟客户端通过 Add Entity 包观察到的实体。
type trackedEntity struct {
	x, y, z float64
	typeID  int32
}

// clientRuntime 保存一次连接内需要跨数据包维护的状态。
// 只由该客户端的 goroutine 访问。
type clientRuntime struct {
	entityID       int32
	health         float32
	dead           bool
	respawned      bool
	entities       map[int32]trackedEntity
	lastInput      uint8
	haveInput      bool
	lastTick       time.Time
	lastRotate     time.Time
	lastJump       time.Time
	lastSwing      time.Time
	lastAttack     time.Time
	lastChat       time.Time
	lastCommand    time.Time
	txBuf          []byte
	removeIDs      []int32
	trimmedCommand string
	commandReady   bool
	result         *clientResult
}

// readTimeout 是单次读取的限制（每次读取前重置）。
const readTimeout = 30 * time.Second

// corePackVersion 是回复 Known Packs 时声明的原版数据包版本（对应服务器版本）。
const corePackVersion = "1.21.11"

// runClient 完整运行一个模拟客户端直到 ctx 结束（或被服务器断开）。
func runClient(ctx context.Context, cfg clientConfig) clientResult {
	result := clientResult{
		name: cfg.name,
	}
	connectStart := time.Now()
	phase := "连接"
	if cfg.verbose {
		defer func() {
			fmt.Fprintf(os.Stderr, "[%s] 结束：阶段=%s 耗时=%s err=%v\n",
				cfg.name, phase, time.Since(connectStart).Round(time.Millisecond), result.err)
		}()
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", cfg.addr)
	if err != nil {
		result.err = err
		return result
	}
	defer conn.Close()

	txBuf := make([]byte, 0, 128)

	// 握手（next state = 2 登录）。
	handshake := protocol.AppendVarInt(txBuf[:0], 0)
	handshake = protocol.AppendVarInt(handshake, cfg.protocolVersion)
	handshake = appendString(handshake, "gmcsload")
	handshake = append(handshake, 0x63, 0xDD)
	handshake = protocol.AppendVarInt(handshake, 2)
	txBuf = handshake
	if err := protocol.WritePacket(conn, handshake); err != nil {
		result.err = err
		return result
	}

	// Login Start（离线模式：UUID 由用户名推导）。
	login := protocol.AppendVarInt(txBuf[:0], 0)
	login = appendString(login, cfg.name)
	uuid := protocol.OfflineUUID(cfg.name)
	login = append(login, uuid[:]...)
	txBuf = login
	if err := protocol.WritePacket(conn, login); err != nil {
		result.err = err
		return result
	}

	// Set Compression（未压缩）→ 之后的包都是压缩格式。
	phase = "读取 Set Compression"
	packet, err := readPacket(conn)
	if err != nil {
		result.err = err
		return result
	}
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != 0x03 {
		result.err = fmt.Errorf("期望 Set Compression（0x03），收到 %#x (err=%v)", packetID, err)
		return result
	}
	threshold, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		result.err = err
		return result
	}

	// Login Success → Login Acknowledged。
	phase = "读取 Login Success"
	if _, err := readPacketWithCompression(conn, threshold); err != nil {
		result.err = err
		return result
	}
	txBuf = protocol.AppendVarInt(txBuf[:0], 0x03)
	if err := protocol.WritePacketWithCompression(conn, txBuf, threshold); err != nil {
		result.err = err
		return result
	}

	// 配置阶段：回复 Known Packs，收到 Finish Configuration（0x03）后确认。
	phase = "配置阶段"
	configured := false
	for !configured {
		packet, err := readPacketWithCompression(conn, threshold)
		if err != nil {
			result.err = err
			return result
		}
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			result.err = err
			return result
		}
		switch packetID {
		case protocol.ConfigPacketIDKnownPacks:
			// 服务器询问客户端已有的数据包：回复原版 core 包（与真实客户端一致，
			// 否则服务器不会下发注册表数据）。
			known := protocol.AppendVarInt(txBuf[:0], protocol.ConfigServerboundPacketIDKnownPacks)
			known = protocol.AppendVarInt(known, 1)
			known = appendString(known, "minecraft")
			known = appendString(known, "core")
			known = appendString(known, corePackVersion)
			txBuf = known
			if err := protocol.WritePacketWithCompression(conn, known, threshold); err != nil {
				result.err = err
				return result
			}
		case protocol.ConfigPacketIDFinishConfiguration:
			phase = "确认配置完成"
			txBuf = protocol.AppendVarInt(txBuf[:0], protocol.ConfigPacketIDFinishConfiguration)
			if err := protocol.WritePacketWithCompression(conn, txBuf, threshold); err != nil {
				result.err = err
				return result
			}
			configured = true
		}
	}

	// Play 阶段：读包并做最小响应。
	phase = "Play 阶段"
	move := newMovementState(cfg.randomMove, cfg.moveRadius, cfg.randomTurn, cfg.moveSeed)
	move.seedDirection(cfg.startAngle)
	sim := &clientRuntime{
		entities:       make(map[int32]trackedEntity, 32),
		txBuf:          txBuf,
		trimmedCommand: strings.TrimPrefix(strings.TrimSpace(cfg.commandText), "/"),
		commandReady:   true,
		result:         &result,
	}
	for {
		if ctx.Err() != nil {
			return result
		}
		// 持续收到实体/区块包时读循环不会超时；在每个循环开头也检查一次
		// 移动周期，确保高频广播下仍按 moveInterval 发送位置包。
		if err := sim.tick(conn, threshold, cfg, move); err != nil {
			result.err = err
			return result
		}
		if err := sim.stepMovement(conn, threshold, cfg, move); err != nil {
			result.err = err
			return result
		}
		// 短读超时以便定期检查 ctx 并发送移动包。
		if err := conn.SetReadDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
			result.err = err
			return result
		}
		packet, err := readPacketWithCompression(conn, threshold)
		if err != nil {
			var netErr net.Error
			isTimeout := false
			if ne, ok := err.(net.Error); ok {
				isTimeout = ne.Timeout()
			} else if errors.As(err, &netErr) {
				isTimeout = netErr.Timeout()
			}
			if isTimeout {
				if err := sim.tick(conn, threshold, cfg, move); err != nil {
					result.err = err
					return result
				}
				if err := sim.stepMovement(conn, threshold, cfg, move); err != nil {
					result.err = err
					return result
				}
				continue
			}
			if ctx.Err() != nil {
				return result
			}
			result.err = err
			return result
		}
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			result.err = err
			return result
		}
		result.recordPacket(packetID, len(packet))
		switch packetID {
		case protocol.PlayPacketIDKeepAlive:
			// 原样回复 Keep Alive。
			reply := protocol.AppendVarInt(sim.txBuf[:0], protocol.PlayServerboundPacketIDKeepAlive)
			reply = append(reply, packet[offset:]...)
			sim.txBuf = reply
			if err := protocol.WritePacketWithCompression(conn, reply, threshold); err != nil {
				result.err = err
				return result
			}
		case protocol.PlayPacketIDSynchronizePlayerPos:
			// 确认传送并更新本地位置。
			teleportID, size, err := protocol.DecodeVarInt(packet[offset:])
			if err != nil {
				continue
			}
			offset += size
			var x, y, z float64
			if value, next, err := protocol.DecodeFloat64(packet, offset); err == nil {
				x = value
				offset = next
				if value, next, err := protocol.DecodeFloat64(packet, offset); err == nil {
					y = value
					offset = next
					if value, next, err := protocol.DecodeFloat64(packet, offset); err == nil {
						z = value
						offset = next
						move.setPosition(x, y, z, true)
					}
				}
			}
			if yaw, next, err := protocol.DecodeFloat32(packet, offset); err == nil {
				if pitch, _, err := protocol.DecodeFloat32(packet, next); err == nil {
					move.yaw, move.pitch = yaw, pitch
				}
			}
			confirm := protocol.AppendVarInt(sim.txBuf[:0], protocol.PlayServerboundPacketIDConfirmTeleportation)
			confirm = protocol.AppendVarInt(confirm, teleportID)
			sim.txBuf = confirm
			if err := protocol.WritePacketWithCompression(conn, confirm, threshold); err != nil {
				result.err = err
				return result
			}
		case protocol.PlayPacketIDChunkBatchFinished:
			// 回报期望的每 tick 区块数（原版客户端在每批结束后发送）。
			received := protocol.AppendVarInt(sim.txBuf[:0], protocol.PlayServerboundPacketIDChunkBatchReceived)
			received = protocol.AppendFloat32(received, 20)
			sim.txBuf = received
			if err := protocol.WritePacketWithCompression(conn, received, threshold); err != nil {
				result.err = err
				return result
			}
		case protocol.PlayPacketIDLogin:
			if entityID, _, err := protocol.DecodeInt32(packet, offset); err == nil {
				sim.entityID = entityID
			}
			if result.joinTime == 0 {
				result.joinTime = time.Since(connectStart)
			}
		case protocol.PlayPacketIDUpdateHealth:
			if health, _, err := protocol.DecodeFloat32(packet, offset); err == nil {
				sim.health = health
				if health <= 0 && !sim.dead {
					sim.dead = true
					result.deaths++
					sim.respawned = false
				}
			}
		case protocol.PlayPacketIDPlayerCombatKill:
			if !sim.dead {
				sim.dead = true
				result.deaths++
				sim.respawned = false
			}
		case protocol.PlayPacketIDRespawn:
			sim.dead = false
			sim.respawned = false
			sim.health = 20
			clear(sim.entities)
			// 重生后的位置由服务器随后下发的 Synchronize Player Pos 决定：
			// 先暂停移动，避免用死亡地点坐标继续游走。
			move.resetAfterRespawn()
		case protocol.PlayPacketIDAddEntity:
			if id, x, y, z, typeID, ok := parseAddEntity(packet, offset); ok {
				sim.entities[id] = trackedEntity{x: x, y: y, z: z, typeID: typeID}
			}
		case protocol.PlayPacketIDEntityPositionSync:
			if id, x, y, z, ok := parseEntityPosition(packet, offset); ok {
				if entity, exists := sim.entities[id]; exists {
					entity.x, entity.y, entity.z = x, y, z
					sim.entities[id] = entity
				}
			}
		case protocol.PlayPacketIDRemoveEntities:
			sim.removeIDs = parseRemoveEntitiesInto(sim.removeIDs[:0], packet, offset)
			for _, id := range sim.removeIDs {
				delete(sim.entities, id)
			}
		case protocol.PlayPacketIDDisconnect:
			if message, _, err := readStringAt(packet, offset); err == nil {
				result.disconnect = message
			}
			return result
		}
		if err := sim.tick(conn, threshold, cfg, move); err != nil {
			result.err = err
			return result
		}
		if err := sim.stepMovement(conn, threshold, cfg, move); err != nil {
			result.err = err
			return result
		}
	}
}

// tick 发送真实客户端会周期性发送的输入、视角、挥手、聊天、命令与重生包。
// 每轮读循环/超时各调用一次，内部按各自间隔限频。
func (r *clientRuntime) tick(conn net.Conn, threshold int32, cfg clientConfig, move *movementState) error {
	now := time.Now()
	if cfg.tickEnd && (r.lastTick.IsZero() || now.Sub(r.lastTick) >= 50*time.Millisecond) {
		r.lastTick = now
		r.txBuf = protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDClientTickEnd)
		if err := protocol.WritePacketWithCompression(conn, r.txBuf, threshold); err != nil {
			return err
		}
	}
	if r.dead {
		// 死亡期间释放全部按键（原版客户端死亡后不再上报输入）。
		if err := r.sendInput(conn, threshold, 0); err != nil {
			return err
		}
		if cfg.autoRespawn && !r.respawned {
			packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDClientCommand)
			packet = protocol.AppendVarInt(packet, 0) // 0 = 重生请求
			r.txBuf = packet
			if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
				return err
			}
			r.respawned = true
			r.result.respawns++
		}
		return nil
	}
	if !move.havePos {
		return nil
	}
	if cfg.jumpInterval > 0 && (r.lastJump.IsZero() || now.Sub(r.lastJump) >= cfg.jumpInterval) {
		r.lastJump = now
		move.startJump()
	}
	if cfg.rotateInterval > 0 && (r.lastRotate.IsZero() || now.Sub(r.lastRotate) >= cfg.rotateInterval) {
		r.lastRotate = now
		// 在 ±25° 内随机改变视角偏移并重新对准行进方向，避免所有客户端
		// 保持完全相同朝向；偏移量限制在 ±80° 内，保证仍在向前看。
		move.yawOffset = wrapYaw(move.yawOffset + float32((move.rng.Float64()-0.5)*50))
		if move.yawOffset > 80 {
			move.yawOffset = 80
		} else if move.yawOffset < -80 {
			move.yawOffset = -80
		}
		move.pitch = float32(math.Max(-80, math.Min(80, float64(move.pitch)+(move.rng.Float64()-0.5)*20)))
		move.refreshLook()
		packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDPlayerRotation)
		packet = protocol.AppendFloat32(packet, move.yaw)
		packet = protocol.AppendFloat32(packet, move.pitch)
		r.txBuf = packet
		if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
			return err
		}
		move.sentYaw, move.sentPitch = move.yaw, move.pitch
		move.haveSentLook = true
	}
	if err := r.sendInput(conn, threshold, inputFlags(cfg, move)); err != nil {
		return err
	}
	if cfg.swingInterval > 0 && (r.lastSwing.IsZero() || now.Sub(r.lastSwing) >= cfg.swingInterval) {
		r.lastSwing = now
		packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDSwingArm)
		packet = protocol.AppendVarInt(packet, 0) // main hand
		r.txBuf = packet
		if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
			return err
		}
	}
	if cfg.attackInterval > 0 && (r.lastAttack.IsZero() || now.Sub(r.lastAttack) >= cfg.attackInterval) {
		r.lastAttack = now
		if target, ok := r.nearestEntity(move.x, move.y, move.z, 4.5); ok {
			// 原版客户端攻击时先挥手再发送 Interact（PacketOrder 一致）。
			swing := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDSwingArm)
			swing = protocol.AppendVarInt(swing, 0) // main hand
			r.txBuf = swing
			if err := protocol.WritePacketWithCompression(conn, swing, threshold); err != nil {
				return err
			}
			packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDInteract)
			packet = protocol.AppendVarInt(packet, target)
			packet = protocol.AppendVarInt(packet, protocol.InteractActionAttack)
			r.txBuf = packet
			if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
				return err
			}
			r.result.attacks++
		}
	}
	if cfg.chatInterval > 0 && (r.lastChat.IsZero() || now.Sub(r.lastChat) >= cfg.chatInterval) {
		r.lastChat = now
		packet := appendUnsignedChat(r.txBuf[:0], cfg.chatMessage, now)
		r.txBuf = packet
		if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
			return err
		}
		r.result.chats++
	}
	if cfg.commandInterval > 0 && (r.lastCommand.IsZero() || now.Sub(r.lastCommand) >= cfg.commandInterval) {
		r.lastCommand = now
		command := r.trimmedCommand
		if !r.commandReady {
			command = strings.TrimPrefix(strings.TrimSpace(cfg.commandText), "/")
			r.trimmedCommand = command
			r.commandReady = true
		}
		packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDChatCommand)
		packet = appendString(packet, command)
		r.txBuf = packet
		if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
			return err
		}
		r.result.commands++
	}
	return nil
}

// sendInput 在输入位标志发生变化时发送 Player Input（原版客户端仅在变化时
// 发送），首次调用也发送一次以声明初始输入状态。
func (r *clientRuntime) sendInput(conn net.Conn, threshold int32, flags uint8) error {
	if r.haveInput && flags == r.lastInput {
		return nil
	}
	r.haveInput = true
	r.lastInput = flags
	packet := protocol.AppendVarInt(r.txBuf[:0], protocol.PlayServerboundPacketIDPlayerInput)
	packet = append(packet, flags)
	r.txBuf = packet
	if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
		return err
	}
	return nil
}

// inputFlags 计算当前应上报的输入位标志：移动时按前进 + 可选疾跑/潜行，
// 跳跃期间额外置起跳位（与真实客户端的按键状态一致）。
func inputFlags(cfg clientConfig, move *movementState) uint8 {
	var flags uint8
	if cfg.moveInterval > 0 {
		flags |= playerInputForward
	}
	if cfg.sneak {
		// 原版按住潜行键会取消疾跑，两者不会同时为真。
		flags |= protocol.PlayerInputShift
	} else if cfg.sprint && cfg.moveInterval > 0 {
		flags |= protocol.PlayerInputSprint
	}
	if move != nil && move.jumping {
		flags |= protocol.PlayerInputJump
	}
	return flags
}

// playerInputForward 是 Player Input 位标志中的前进位。
const playerInputForward = 0x01

// appendUnsignedChat 将离线/未签名聊天消息追加到 dst（无签名 + 空确认窗口）。
func appendUnsignedChat(dst []byte, message string, now time.Time) []byte {
	packet := protocol.AppendVarInt(dst, protocol.PlayServerboundPacketIDChatMessage)
	packet = appendString(packet, message)
	packet = protocol.AppendInt64(packet, now.UnixMilli())
	packet = protocol.AppendInt64(packet, 0)  // salt
	packet = append(packet, 0)                // 无签名
	packet = protocol.AppendVarInt(packet, 0) // acknowledged offset
	packet = append(packet, 0, 0, 0)          // acknowledged bitset（空）
	packet = append(packet, 0)                // checksum
	return packet
}

// encodeUnsignedChat 构造离线/未签名聊天消息（无签名 + 空确认窗口）。
// 服务端在未建立聊天密钥链时按原版 Decoder.unsigned 分支接受该消息；
// 空确认窗口的位图全 0、校验和为 0（服务端校验器允许 0）。
func encodeUnsignedChat(message string, now time.Time) []byte {
	buf := make([]byte, 0, 28+len(message))
	return appendUnsignedChat(buf, message, now)
}

// nearestEntity 返回距离玩家最近且在 maxDistance 内的已追踪实体。
// 实体 ID 0 是合法值，因此用显式 found 标志而不是 0 作为哨兵。
func (r *clientRuntime) nearestEntity(x, y, z, maxDistance float64) (int32, bool) {
	bestID := int32(0)
	best := maxDistance * maxDistance
	found := false
	for id, entity := range r.entities {
		dx, dy, dz := entity.x-x, entity.y-y, entity.z-z
		distance := dx*dx + dy*dy + dz*dz
		if distance <= best {
			best = distance
			bestID = id
			found = true
		}
	}
	return bestID, found
}

// parseAddEntity 解析 Add Entity 的实体 ID、坐标与类型，忽略 UUID 与速度。
func parseAddEntity(packet []byte, offset int) (id int32, x, y, z float64, typeID int32, ok bool) {
	if offset < 0 || offset >= len(packet) {
		return 0, 0, 0, 0, 0, false
	}
	var size int
	id, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, 0, 0, 0, 0, false
	}
	offset += size
	if offset < 0 || offset+16 > len(packet) {
		return 0, 0, 0, 0, 0, false
	}
	offset += 16 // UUID
	typeID, size, err = protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, 0, 0, 0, 0, false
	}
	offset += size
	x, offset, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, 0, false
	}
	y, offset, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, 0, false
	}
	z, _, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, 0, false
	}
	return id, x, y, z, typeID, true
}

// parseEntityPosition 解析 Entity Position Sync 的实体 ID 与绝对坐标。
func parseEntityPosition(packet []byte, offset int) (id int32, x, y, z float64, ok bool) {
	if offset < 0 || offset >= len(packet) {
		return 0, 0, 0, 0, false
	}
	var size int
	id, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, 0, 0, 0, false
	}
	offset += size
	x, offset, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	y, offset, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	z, _, err = protocol.DecodeFloat64(packet, offset)
	if err != nil {
		return 0, 0, 0, 0, false
	}
	return id, x, y, z, true
}

// parseRemoveEntitiesInto 解析 Remove Entities 的实体 ID 列表到 dst 中以复用底层数组。
func parseRemoveEntitiesInto(dst []int32, packet []byte, offset int) []int32 {
	if offset < 0 || offset >= len(packet) {
		return nil
	}
	count, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || count < 0 || count > 4096 {
		return dst[:0]
	}
	offset += size
	if cap(dst) < int(count) {
		dst = make([]int32, 0, count)
	} else {
		dst = dst[:0]
	}
	for i := int32(0); i < count; i++ {
		id, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil || offset < 0 || offset > len(packet) {
			return nil
		}
		offset += size
		dst = append(dst, id)
	}
	return dst
}

// parseRemoveEntities 解析 Remove Entities 的实体 ID 列表。
func parseRemoveEntities(packet []byte, offset int) []int32 {
	return parseRemoveEntitiesInto(nil, packet, offset)
}

// movementState 维护模拟客户端的本地位置、视线与随机漫游方向。
// 每个客户端独立持有，不跨 goroutine 共享。
type movementState struct {
	x, y, z  float64
	baseY    float64
	yaw      float32
	pitch    float32
	havePos  bool
	lastMove time.Time

	// yawOffset 是视线相对行进方向的偏移（由 -rotate-interval 抖动产生）；
	// yaw 总是“行进方向 + 偏移”，模拟边走边看向前方而不是斜着平移。
	yawOffset float32

	// 上一次发送的朝向，用于选择 Position 还是 Position and Rotation。
	sentYaw      float32
	sentPitch    float32
	haveSentLook bool

	verticalVelocity float64
	jumping          bool
	onGround         bool

	random       bool
	radius       float64
	turnInterval time.Duration
	rng          *rand.Rand

	dirX, dirZ float64
	nextTurn   time.Time
	originX    float64
	originZ    float64
	originSet  bool
	txBuf      [40]byte
}

// tickDuration 是原版客户端的 tick 间隔（20 tick/秒）。
const tickDuration = 50 * time.Millisecond

// maxCatchUpTicks 限制单个位置包最多补算的 tick 数：读循环被高频广播阻塞后
// 一次性跳跃过远会被服务器当超速拉回，限制后速度误差与拉回风险都变低。
const maxCatchUpTicks = 4

func newMovementState(random bool, radius float64, turnInterval time.Duration, seed int64) *movementState {
	m := &movementState{
		random:       random,
		radius:       radius,
		turnInterval: turnInterval,
		rng:          rand.New(rand.NewSource(seed)),
	}
	if random {
		m.dirX, m.dirZ = m.randomDirection()
	} else {
		// 非随机模式沿 +X 直线前进（保持历史基线）。
		m.dirX, m.dirZ = 1, 0
	}
	m.refreshLook()
	return m
}

// seedDirection 用给定基准角确定初始行进方向。压测器按客户端序号把出发
// 方向均匀铺在圆周上，叠加小幅抖动，保证每个玩家朝不同方向出发。
// 非随机模式忽略该参数，仍沿 +X 前进。
func (m *movementState) seedDirection(baseAngle float64) {
	if !m.random {
		m.dirX, m.dirZ = 1, 0
	} else {
		angle := baseAngle + (m.rng.Float64()-0.5)*(math.Pi/8)
		m.dirX, m.dirZ = math.Cos(angle), math.Sin(angle)
	}
	m.yawOffset = 0
	m.refreshLook()
}

// refreshLook 根据行进方向与视角偏移重算 yaw。
func (m *movementState) refreshLook() {
	heading := m.headingYaw()
	if m.yawOffset == 0 {
		m.yaw = heading
		return
	}
	m.yaw = wrapYaw(heading + m.yawOffset)
}

// headingYaw 返回当前行进方向对应的原版 yaw（度）。原版 yaw 0 朝 +Z、
// 90 朝 -X，因此水平位移与 yaw 的关系是 dx = -sin(yaw)、dz = cos(yaw)。
func (m *movementState) headingYaw() float32 {
	return wrapYaw(float32(math.Atan2(-m.dirX, m.dirZ) * 180 / math.Pi))
}

// wrapYaw 把 yaw 归一化到 [-180, 180)，与原版 Entity.setYRot 的值域一致。
func wrapYaw(yaw float32) float32 {
	if math.IsNaN(float64(yaw)) || math.IsInf(float64(yaw), 0) {
		return 0
	}
	if yaw >= 180 || yaw < -180 {
		wrapped := float32(math.Mod(float64(yaw)+180, 360))
		if wrapped < 0 {
			wrapped += 360
		}
		yaw = wrapped - 180
	}
	return yaw
}

// setPosition 更新服务端确认的位置。corrected 表示这是服务器回拉/传送；
// 此时立即换向，避免客户端继续朝刚被拒绝的方向撞墙。
func (m *movementState) setPosition(x, y, z float64, corrected bool) {
	m.x, m.y, m.z = x, y, z
	m.baseY = y
	m.verticalVelocity = 0
	m.jumping = false
	m.onGround = true
	m.havePos = true
	if !m.originSet {
		m.originX, m.originZ = x, z
		m.originSet = true
	}
	if corrected {
		m.nextTurn = time.Time{}
	}
}

// resetAfterRespawn 清除位置状态：重生后的落点由服务器随后下发的
// Synchronize Player Pos 决定，在此之前不发移动包，避免沿用死亡坐标。
func (m *movementState) resetAfterRespawn() {
	m.havePos = false
	m.haveSentLook = false
	m.jumping = false
	m.onGround = false
	m.verticalVelocity = 0
	m.lastMove = time.Time{}
	m.nextTurn = time.Time{}
	m.originSet = false
}

func (m *movementState) randomDirection() (float64, float64) {
	angle := m.rng.Float64() * 2 * math.Pi
	return math.Cos(angle), math.Sin(angle)
}

// turn 选择新的随机方向。接近活动半径时偏向出生点，避免长期卡在边界。
func (m *movementState) turn(now time.Time) {
	m.dirX, m.dirZ = m.randomDirection()
	if m.radius > 0 && m.originSet {
		ox, oz := m.x-m.originX, m.z-m.originZ
		limit := m.radius * 0.8
		if ox*ox+oz*oz > limit*limit {
			toOrigin := math.Atan2(m.originZ-m.z, m.originX-m.x)
			angle := toOrigin + (m.rng.Float64()-0.5)*math.Pi/2
			m.dirX, m.dirZ = math.Cos(angle), math.Sin(angle)
		}
	}
	m.scheduleTurn(now)
}

func (m *movementState) scheduleTurn(now time.Time) {
	if m.turnInterval <= 0 {
		m.nextTurn = now
		return
	}
	delay := m.turnInterval/2 + time.Duration(m.rng.Int63n(int64(m.turnInterval)))
	m.nextTurn = now.Add(delay)
}

// step 计算下一个水平位移；不修改位置，便于测试边界行为。
func (m *movementState) step(now time.Time, delta float64) (float64, float64) {
	if !m.random {
		m.refreshLook()
		return delta, 0
	}
	if m.nextTurn.IsZero() || !now.Before(m.nextTurn) {
		m.turn(now)
	}
	dx, dz := m.dirX*delta, m.dirZ*delta
	if m.radius > 0 && m.originSet {
		ox, oz := m.x+dx-m.originX, m.z+dz-m.originZ
		if ox*ox+oz*oz > m.radius*m.radius {
			// 越过边界：直接朝出生点走，并重新安排换向。
			toOrigin := math.Atan2(m.originZ-m.z, m.originX-m.x)
			m.dirX, m.dirZ = math.Cos(toOrigin), math.Sin(toOrigin)
			m.scheduleTurn(now)
			dx, dz = m.dirX*delta, m.dirZ*delta
		}
	}
	// 换向/回撤后立即把视线对准新的行进方向。
	m.refreshLook()
	return dx, dz
}

// maybeMove 按 moveInterval 周期推进移动并发送位置包。
// perTick 是单个 tick 的位移（速度 / 20）；实际推进的 tick 数按距离上次发包的
// 真实时间折算，因此读循环被高频广播拖慢时移动速度仍然接近 -speed。
func (m *movementState) maybeMove(conn net.Conn, threshold int32, moveInterval time.Duration, perTick float64) error {
	if moveInterval <= 0 || !m.havePos {
		return nil
	}
	now := time.Now()
	if !m.lastMove.IsZero() && now.Sub(m.lastMove) < moveInterval {
		return nil
	}
	ticks := 1
	if !m.lastMove.IsZero() {
		ticks = int(now.Sub(m.lastMove) / tickDuration)
		if ticks < 1 {
			ticks = 1
		} else if ticks > maxCatchUpTicks {
			ticks = maxCatchUpTicks
		}
	}
	m.lastMove = now
	for i := 0; i < ticks; i++ {
		dx, dz := m.step(now, perTick)
		m.x += dx
		m.z += dz
		m.advanceVertical()
	}
	return m.sendPosition(conn, threshold)
}

// sendPosition 发送位置包：朝向变化时使用 Position and Rotation（真实客户端
// 边走边看时会发这个包），否则只发更小的 Position 包。
func (m *movementState) sendPosition(conn net.Conn, threshold int32) error {
	looked := m.haveSentLook && m.sentYaw == m.yaw && m.sentPitch == m.pitch
	packetID := int32(protocol.PlayServerboundPacketIDPlayerPosition)
	if !looked {
		packetID = protocol.PlayServerboundPacketIDPlayerPositionRotation
	}
	packet := protocol.AppendVarInt(m.txBuf[:0], packetID)
	packet = protocol.AppendFloat64(packet, m.x)
	packet = protocol.AppendFloat64(packet, m.y)
	packet = protocol.AppendFloat64(packet, m.z)
	if !looked {
		packet = protocol.AppendFloat32(packet, m.yaw)
		packet = protocol.AppendFloat32(packet, m.pitch)
	}
	if m.onGround && !m.jumping {
		packet = append(packet, 0x01)
	} else {
		packet = append(packet, 0x00)
	}
	if err := protocol.WritePacketWithCompression(conn, packet, threshold); err != nil {
		return err
	}
	m.sentYaw, m.sentPitch, m.haveSentLook = m.yaw, m.pitch, true
	return nil
}

// stepMovement 按配置推进并发送移动；死亡后暂停，避免“尸体”继续游走。
func (r *clientRuntime) stepMovement(conn net.Conn, threshold int32, cfg clientConfig, move *movementState) error {
	if r.dead {
		return nil
	}
	return move.maybeMove(conn, threshold, cfg.moveInterval, cfg.speed/20)
}

// startJump 开始一次近似原版跳跃弧线（初速度 0.42、重力 0.08、阻力 0.98）。
// 只在当前着地且未跳跃时生效。
func (m *movementState) startJump() {
	if !m.havePos || m.jumping || !m.onGround {
		return
	}
	m.jumping = true
	m.onGround = false
	m.verticalVelocity = 0.42
}

// advanceVertical 推进跳跃弧线；落地时对齐到 baseY。
func (m *movementState) advanceVertical() {
	if !m.jumping {
		return
	}
	m.y += m.verticalVelocity
	m.verticalVelocity = (m.verticalVelocity - 0.08) * 0.98
	if m.y <= m.baseY {
		m.y = m.baseY
		m.verticalVelocity = 0
		m.jumping = false
		m.onGround = true
	}
}

// readPacket 读取一个未压缩包（每次读取重置读超时）。
func readPacket(conn net.Conn) ([]byte, error) {
	if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return nil, err
	}
	return protocol.ReadPacket(conn)
}

// readPacketWithCompression 读取一个压缩格式的包（每次读取重置读超时；
// 配置阶段的大包与 50ms 轮询不允许沿用旧超时）。
func readPacketWithCompression(conn net.Conn, threshold int32) ([]byte, error) {
	if err := conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return nil, err
	}
	return protocol.ReadPacketWithCompression(conn, threshold)
}

// appendString 写入 length-prefixed 字符串。
func appendString(dst []byte, value string) []byte {
	dst = protocol.AppendVarInt(dst, int32(len(value)))
	return append(dst, value...)
}
