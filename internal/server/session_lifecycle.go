//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/aes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// addExhaustion 累加疲劳度。原版 FoodData.addExhaustion 只累加；真正的
// 饥饿值/饱食度消耗在下一次 tick 的 FoodData.tick 中每 tick 至多结算一次。
func (s *session) addExhaustion(amount float32) {
	s.stateMu.Lock()
	s.exhaustion = min(s.exhaustion+amount, maxPlayerExhaustion)
	s.stateMu.Unlock()
}

// drainExhaustionLocked 按原版 FoodData.tick 结算一次疲劳度：
// exhaustion > 4 时减去 4，优先消耗 1 点饱食度；没有饱食度且不是和平难度时
// 消耗 1 点饥饿值。调用方必须持有 stateMu。
func (s *session) drainExhaustionLocked(difficulty config.Difficulty) {
	if s.exhaustion <= playerExhaustionPerFood {
		return
	}
	s.exhaustion -= playerExhaustionPerFood
	switch {
	case s.saturation > 0:
		s.saturation = max(0, s.saturation-1)
	case difficulty != config.DifficultyPeaceful:
		s.food = max(0, s.food-1)
	}
}

// playerHungerStatus 是 tickPlayerHunger 的结果。
type playerHungerStatus struct {
	health, saturation float32
	food               int32
	changed            bool
	// starvation 表示本 tick 应造成 1 点饥饿伤害；由调用方在释放 stateMu 后
	// 通过 damagePlayer 结算，以复用死亡/护甲/无敌帧流程。
	starvation bool
}

// applyHungerTick 推进一帧饥饿系统，逐条对应 1.21.11 FoodData.tick：
//   - exhaustion > 4 时每 tick 消耗 1 点饱食度或饥饿值（和平难度不掉饥饿值）；
//   - 饱食度 > 0、饥饿值满且受伤时：每 10 tick 恢复 min(saturation, 6)/6 点生命，
//     并累加同量疲劳度；
//   - 否则饥饿值 >= 18 且受伤时：每 80 tick 恢复 1 点生命并累加 6 点疲劳度；
//   - 饥饿值为 0 时：每 80 tick 按难度判定饥饿伤害（Easy 不伤害；Normal
//     在生命 > 1 时伤害；Hard 始终伤害，可以致死）；
//   - 其余情况清零计时器。
func (s *session) applyHungerTick() playerHungerStatus {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	status := playerHungerStatus{health: s.health, food: s.food, saturation: s.saturation}
	if s.dead.Load() {
		return status
	}
	if gm := s.gameMode.Load(); gm == uint32(config.GameModeCreative) || gm == uint32(config.GameModeSpectator) {
		return status
	}
	difficulty := config.Difficulty(s.server.difficultyID())
	oldHealth, oldFood, oldSaturation := s.health, s.food, s.saturation
	s.drainExhaustionLocked(difficulty)

	hurt := s.health > 0 && s.health < s.maxHealthLocked()
	naturalRegeneration := s.server.rules.naturalRegeneration.Load()
	switch {
	case naturalRegeneration && s.saturation > 0 && hurt && s.food >= maxPlayerFood:
		// 原版快速恢复：食物值满且仍有饱食度。
		s.foodTimer++
		if s.foodTimer >= playerFastRegenInterval {
			s.foodTimer = 0
			amount := min(s.saturation, playerFastRegenSaturationCap)
			s.health = min(s.maxHealthLocked(), s.health+amount/playerFastRegenSaturationCap)
			s.exhaustion = min(s.exhaustion+amount, maxPlayerExhaustion)
		}
	case naturalRegeneration && s.food >= playerRegenFoodThreshold && hurt:
		s.foodTimer++
		if s.foodTimer >= playerSlowRegenInterval {
			s.foodTimer = 0
			s.health = min(s.maxHealthLocked(), s.health+1)
			s.exhaustion = min(s.exhaustion+playerExhaustionRegen, maxPlayerExhaustion)
		}
	case s.food <= 0:
		s.foodTimer++
		if s.foodTimer >= playerStarvationInterval {
			s.foodTimer = 0
			if s.health > 10 || difficulty == config.DifficultyHard ||
				(difficulty == config.DifficultyNormal && s.health > 1) {
				status.starvation = true
			}
		}
	default:
		s.foodTimer = 0
	}

	status.health, status.food, status.saturation = s.health, s.food, s.saturation
	// exhaustion 变化本身不需要 UpdateHealth；客户端只显示生命/饥饿/饱食度。
	status.changed = s.health != oldHealth || s.food != oldFood || s.saturation != oldSaturation
	return status
}

// eatFood 应用一次进食：恢复饥饿值与饱食度。返回是否实际进食。
func (s *session) eatFood(itemID int32) bool {
	return s.eatFoodAllowFull(itemID, false)
}

// eatFoodAllowFull 与 eatFood 相同，但 allowFull 为 true 时即使饥饿值已满也
// 返回 true（金苹果等特殊食物即使满饥饿也应当可以食用并施加效果）。
func (s *session) eatFoodAllowFull(itemID int32, allowFull bool) bool {
	food, ok := registry.Food(itemID)
	if !ok {
		return false
	}
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.dead.Load() || (!allowFull && s.food >= maxPlayerFood) {
		return false
	}
	s.food = min(maxPlayerFood, s.food+food.Nutrition)
	s.saturation = min(float32(s.food), s.saturation+food.Saturation)
	return true
}

const maxSafeExperienceLevel int64 = 21862

// addExperience 增加经验值并返回新的经验条状态（原版等级公式）。
func (s *session) addExperience(points int32) (bar float32, level, total int32) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	next := int64(s.experience) + int64(points)
	if next < 0 {
		next = 0
	} else if next > math.MaxInt32 {
		next = math.MaxInt32
	}
	s.experience = int32(next)
	level, progress := experienceLevel(s.experience)
	s.experienceBar = progress
	return s.experienceBar, level, s.experience
}

// giveExperienceLevels 增减经验等级（对应原版 Player.giveExperienceLevels）：
// 等级按 amount 调整、经验条进度保留；等级降为负数时清零（进度与总量一并归零）。
// gmcs 用总经验单字段模型，这里按“保留进度”重建总量（原版保持总经验不变，
// 仅显示字段略有差异；等级与进度条行为一致）。
func (s *session) giveExperienceLevels(amount int32) (bar float32, level, total int32) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	currentLevel, progress := experienceLevel(s.experience)
	newLevel := int64(currentLevel) + int64(amount)
	if newLevel < 0 {
		s.experience = 0
		s.experienceBar = 0
		return 0, 0, 0
	}
	if newLevel > maxSafeExperienceLevel {
		newLevel = maxSafeExperienceLevel
	}
	cost := experienceCost(int32(newLevel))
	extra := int64(float64(progress)*float64(cost) + 0.5)
	if cost > 0 && extra >= int64(cost) {
		extra = int64(cost) - 1
	}
	nextTotal := int64(experienceForLevel(int32(newLevel))) + extra
	if nextTotal < 0 {
		nextTotal = 0
	} else if nextTotal > math.MaxInt32 {
		nextTotal = math.MaxInt32
	}
	s.experience = int32(nextTotal)
	finalLevel, finalProgress := experienceLevel(s.experience)
	s.experienceBar = finalProgress
	return finalProgress, finalLevel, s.experience
}

// setExperience 直接设置总经验（/xp set），返回经验条、等级与总量。
func (s *session) setExperience(points int32) (bar float32, level, total int32) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if points < 0 {
		points = 0
	}
	s.experience = points
	level, progress := experienceLevel(s.experience)
	s.experienceBar = progress
	return progress, level, s.experience
}

// experienceStatus 返回当前经验条状态。
func (s *session) experienceStatus() (bar float32, level, total int32) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	level, progress := experienceLevel(s.experience)
	return progress, level, s.experience
}

// setSprinting 记录疾跑状态。
func (s *session) setSprinting(sprinting bool) {
	s.stateMu.Lock()
	s.sprinting = sprinting
	s.stateMu.Unlock()
}

// sprintingStatus 返回疾跑状态。
func (s *session) sprintingStatus() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.sprinting
}

// experienceLevel 按原版公式把总经验换算为等级与经验条进度（0–1）。
func experienceLevel(total int32) (level int32, progress float32) {
	if total <= 0 {
		cost := experienceCost(0)
		if cost <= 0 {
			return 0, 0
		}
		return 0, float32(total) / float32(cost)
	}
	t := float64(total)
	switch {
	case total < 352:
		level = int32(math.Sqrt(t+9) - 3)
	case total < 1507:
		level = int32((81 + math.Sqrt(40*t-7839)) / 10)
	default:
		level = int32((325 + math.Sqrt(72*t-54215)) / 18)
	}
	if level < 0 {
		level = 0
	} else if level > int32(maxSafeExperienceLevel) {
		level = int32(maxSafeExperienceLevel)
	}
	for level > 0 && experienceForLevel(level) > total {
		level--
	}
	remaining := total - experienceForLevel(level)
	for remaining >= experienceCost(level) {
		remaining -= experienceCost(level)
		level++
	}
	cost := experienceCost(level)
	if cost <= 0 {
		return level, 0
	}
	return level, float32(remaining) / float32(cost)
}

// experienceCost 返回从该等级升到下一级需要的经验（原版公式）。
func experienceCost(level int32) int32 {
	switch {
	case level >= 31:
		return 9*level - 158
	case level >= 16:
		return 5*level - 38
	default:
		return 2*level + 7
	}
}

// experienceForLevel 返回升到指定等级所需的总经验（experienceLevel 的逆函数）。
func experienceForLevel(level int32) int32 {
	switch {
	case level <= 0:
		return 0
	case level <= 16:
		// Σ_{i<16}(2i+7) = level² + 6·level。
		return level*level + 6*level
	case level <= 31:
		// 前 16 级 352，加上 Σ_{i=16}^{level-1}(5i-38)。
		n := int64(level)
		sum := 352 + 5*(n+15)*(n-16)/2 - 38*(n-16)
		return int32(sum)
	default:
		// 前 31 级 1507，加上 Σ_{i=31}^{level-1}(9i-158)。
		n := int64(level)
		sum := 1507 + 9*(n+30)*(n-31)/2 - 158*(n-31)
		return int32(sum)
	}
}

// markRespawned 把死亡状态重置为满生命与满饥饿。返回 false 表示玩家未死亡。
func (s *session) markRespawned() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.dead.Load() {
		return false
	}
	s.dead.Store(false)
	s.health = maxPlayerHealth
	s.food = maxPlayerFood
	s.saturation = playerSaturation
	s.exhaustion = 0
	s.foodTimer = 0
	s.lastHurt = time.Time{}
	// 与原版一致：死亡会清空经验（不掉落经验球）。
	s.experience = 0
	s.experienceBar = 0
	return true
}

func (s *session) signalDone() {
	s.doneOnce.Do(func() {
		if s.done != nil {
			close(s.done)
		}
	})
}

// waitDone 等待会话 goroutine 完成；超时返回 false。旧会话替换用它
// 保证旧会话保存/清理完成后，新会话才恢复玩家数据。
func (s *session) waitDone(timeout time.Duration) bool {
	if s.done == nil {
		return true
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-s.done:
		return true
	case <-timer.C:
		return false
	}
}

func (s *session) run() {
	defer s.signalDone()
	if !s.runLogin() {
		return
	}
	if !s.runConfiguration() {
		return
	}
	if s.preAuth != nil {
		s.preAuth.release()
	}
	s.runPlay()
}

// sessionWriteBufferSize 是会话写缓冲大小：区块帧（压缩后约 0.5–2 KiB）
// 与实体广播小包共用同一缓冲，8 KiB 能把一次 Tick 的广播与批量区块
// 聚合成少量系统调用。
const sessionWriteBufferSize = 32 * 1024

// writeRawPacket 发送未压缩数据包，仅用于 Set Compression 之前的阶段。
func (s *session) writeRawPacket(packet []byte) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.setWriteDeadline()
	if err := protocol.WritePacket(s.writer, packet); err != nil {
		return err
	}
	return s.flushLocked()
}

// writeFrame 写出已构造好的完整帧字节（CompressPacketFrame 的结果）；
// 共享的广播包（区块数据/注册表）用它免去逐连接压缩。
// Play 阶段进入有界异步队列；登录/配置阶段保持同步写。
func (s *session) writeFrame(frame []byte) error {
	return s.writeFrameMode(frame, false)
}

// writePooledFrame 写出零拷贝池化帧；始终消费调用方传入的 1 次引用
// （异步队列模式下由 writer goroutine Flush 后释放，同步模式下写出后立即释放）。
func (s *session) writePooledFrame(pf *protocol.PooledFrame) error {
	return s.writePooledFrameMode(pf, false)
}

// writePooledFrameCoalesced 与 writePooledFrame 相同，但标记为可聚合广播帧。
func (s *session) writePooledFrameCoalesced(pf *protocol.PooledFrame) error {
	return s.writePooledFrameMode(pf, true)
}

func (s *session) writePooledFrameMode(pf *protocol.PooledFrame, coalesce bool) error {
	if pf == nil {
		return nil
	}
	if s.output != nil {
		if coalesce {
			return s.output.enqueuePooledCoalesced(pf)
		}
		return s.output.enqueuePooled(pf)
	}
	defer pf.Release()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.setWriteDeadline()
	if err := protocol.WriteFrameBytes(s.writer, pf.Bytes()); err != nil {
		return err
	}
	s.writePending.Store(true)
	return nil
}

// tryWritePooled 尽力写出零拷贝池化帧（消费调用方 1 次引用），用于非关键广播。
func (s *session) tryWritePooled(pf *protocol.PooledFrame) {
	if pf == nil {
		return
	}
	if s.reconfiguring.Load() {
		pf.Release()
		return
	}
	_ = s.writePooledFrame(pf)
}

func (s *session) writeFrameMode(frame []byte, coalesce bool) error {
	if s.output != nil {
		if coalesce {
			return s.output.enqueueCoalesced(frame)
		}
		return s.output.enqueue(frame)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.setWriteDeadline()
	if err := protocol.WriteFrameBytes(s.writer, frame); err != nil {
		return err
	}
	s.writePending.Store(true)
	return nil
}

// writePacket 以启用的压缩发送单个数据包并立即 Flush；可被多个 goroutine
// 并发调用。Play 阶段只入队，由 writer goroutine 负责网络写。
func (s *session) writePacket(packet []byte) error {
	if s.output != nil {
		pf, err := protocol.CompressPacketFramePooled(packet, compressionThreshold)
		if err != nil {
			return err
		}
		return s.output.enqueuePooled(pf)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.setWriteDeadline()
	if err := protocol.WritePacketWithCompression(s.writer, packet, compressionThreshold); err != nil {
		return err
	}
	return s.flushLocked()
}

// writePackets 批量发送多个数据包：一次取锁、一次 Flush。
// Play 阶段把一帧内的多个压缩帧拼接到一个缓冲后只入队一次：玩家列表、
// 实体、配方书等进入世界的突发包可达上千帧，逐帧入队会占满 1024 项写队列
// （300 人同点登录实测会在 write-join-packets 被断开）。拼接后 writer 也
// 只需一次 Write/Flush。
func (s *session) writePackets(packets ...[]byte) error {
	if s.output != nil {
		if len(packets) == 0 {
			return nil
		}
		if len(packets) == 1 {
			pf, err := protocol.CompressPacketFramePooled(packets[0], compressionThreshold)
			if err != nil {
				return err
			}
			return s.output.enqueuePooled(pf)
		}
		capHint := 0
		for _, packet := range packets {
			capHint += len(packet) + 6
		}
		batch := make([]byte, 0, capHint)
		for _, packet := range packets {
			if compressionThreshold >= 0 && len(packet) < int(compressionThreshold) && len(packet) <= protocol.MaxPacketSize {
				payloadLength := 1 + len(packet)
				batch = protocol.AppendVarInt(batch, int32(payloadLength))
				batch = protocol.AppendVarInt(batch, 0)
				batch = append(batch, packet...)
				continue
			}
			pf, err := protocol.CompressPacketFramePooled(packet, compressionThreshold)
			if err != nil {
				return err
			}
			batch = append(batch, pf.Bytes()...)
			pf.Release()
		}
		return s.output.enqueue(batch)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = s.setWriteDeadline()
	for _, packet := range packets {
		if err := protocol.WritePacketWithCompression(s.writer, packet, compressionThreshold); err != nil {
			return err
		}
	}
	return s.flushLocked()
}

// flushLocked 立即把写缓冲刷到底层连接；调用方必须持有 writeMu。
func (s *session) flushLocked() error {
	s.writePending.Store(false)
	if s.buffered == nil {
		return nil
	}
	_ = s.setWriteDeadline()
	return s.buffered.Flush()
}

// flushWrites 在缓冲有待写数据时刷出。异步 Play 写由 writer goroutine
// 自行 Flush，这里只处理登录/配置或轻量测试会话。
func (s *session) flushWrites() {
	if s.output != nil || !s.writePending.Load() {
		return
	}
	s.writeMu.Lock()
	err := s.flushLocked()
	s.writeMu.Unlock()
	if err != nil {
		_ = s.conn.Close()
	}
}

// tryWriteShared 入队一个已经压缩好的帧。帧内容只读，可由多个会话共享
// （广播路径压缩一次）；调用方必须保证 output 已启动。
func (s *session) tryWriteShared(frame []byte) {
	if s.output == nil || s.reconfiguring.Load() {
		return
	}
	if err := s.output.enqueue(frame); err != nil {
		_ = s.conn.Close()
	}
}

// tryWrite 尽力发送一个数据包；Play 阶段只入队，失败时关闭连接。
func (s *session) tryWrite(packet []byte) {
	if s.reconfiguring.Load() {
		return
	}
	if s.output != nil {
		pf, err := protocol.CompressPacketFramePooled(packet, compressionThreshold)
		if err != nil {
			_ = s.conn.Close()
			return
		}
		if err := s.output.enqueuePooled(pf); err != nil {
			_ = s.conn.Close()
		}
		return
	}
	s.writeMu.Lock()
	_ = s.setWriteDeadline()
	err := protocol.WritePacketWithCompression(s.writer, packet, compressionThreshold)
	if err == nil {
		s.writePending.Store(true)
	}
	s.writeMu.Unlock()
	if err != nil {
		_ = s.conn.Close()
	}
}

// readRawPacket 读取未压缩数据包（仅登录起始包使用）。
func (s *session) readRawPacket(timeout time.Duration) ([]byte, error) {
	if err := s.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	return protocol.ReadPacket(s.reader)
}

// readConfigurationPacket 读取配置阶段数据包：单次读超时同时受 30 秒空闲
// 超时与整阶段绝对截止时间约束；达到绝对截止时间后立即断开。
func (s *session) readConfigurationPacket() ([]byte, error) {
	if s.configurationDeadline.IsZero() {
		return nil, errors.New("configuration stage deadline not set")
	}
	remaining := time.Until(s.configurationDeadline)
	if remaining <= 0 {
		return nil, errors.New("configuration stage timed out")
	}
	s.configurationPackets++
	if s.configurationPackets > configurationMaxPackets {
		return nil, errors.New("too many configuration packets")
	}
	timeout := configurationTimeout
	if remaining < timeout {
		timeout = remaining
	}
	return s.readPacket(timeout)
}

// readPacket 重设读超时并读取一个压缩格式的数据包。
func (s *session) readPacket(timeout time.Duration) ([]byte, error) {
	now := time.Now()
	if timeout < 2*time.Second || timeout != s.lastReadTimeout || s.readDeadlineAt.IsZero() || now.After(s.readDeadlineAt) {
		if err := s.conn.SetReadDeadline(now.Add(timeout)); err != nil {
			return nil, err
		}
		s.lastReadTimeout = timeout
		if timeout >= 2*time.Second {
			s.readDeadlineAt = now.Add(time.Second)
		} else {
			s.readDeadlineAt = time.Time{}
		}
	}
	return protocol.ReadPacketWithCompression(s.reader, compressionThreshold)
}

// runLogin 执行登录阶段：Login Start → Set Compression → Login Success → Login Acknowledged。
func (s *session) runLogin() bool {
	if s.protocolVersion != supportedProtocolVersion {
		slog.Info("rejecting client with unsupported protocol version",
			"remote", s.conn.RemoteAddr(), "protocol", s.protocolVersion, "supported", supportedProtocolVersion)
		return false
	}
	packet, err := s.readRawPacket(loginTimeout)
	if err != nil {
		return false
	}
	loginStart, err := protocol.ParseLoginStart(packet)
	if err != nil {
		slog.Debug("rejecting malformed login start", "remote", s.conn.RemoteAddr(), "error", err)
		return false
	}
	if !validUsername(loginStart.Name) {
		slog.Debug("rejecting invalid username", "remote", s.conn.RemoteAddr(), "name", loginStart.Name)
		return false
	}
	s.name = loginStart.Name
	// 离线模式：忽略客户端上报的 UUID，按原版规则从用户名推导。
	s.uuid = protocol.OfflineUUID(s.name)
	if s.server.config.VelocityForwardingEnabled {
		if !s.runVelocityForwarding() {
			return false
		}
	} else if s.server.config.OnlineMode {
		if !s.runOnlineAuthentication() {
			return false
		}
	}
	clientAddr := s.clientIP()
	if s.server.config.VelocityForwardingEnabled && !s.server.rateLimiter.AllowLogin(clientAddr, time.Now()) {
		slog.Info("player rejected by forwarded IP rate limit", "name", s.name, "clientIP", clientAddr)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("Connection throttled! Please wait before reconnecting."))
		return false
	}
	if s.server.isIPBanned(clientAddr) {
		reason := s.server.ipBanReason(clientAddr)
		message := "Your IP is banned from this server!"
		if reason != "" {
			message += " Reason: " + reason
		}
		slog.Info("player rejected by IP ban", "name", s.name, "remote", s.conn.RemoteAddr(), "reason", reason)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect(message))
		return false
	}
	if s.server.isBannedPlayer(s.uuid, s.name) {
		reason := s.server.banReasonPlayer(s.uuid, s.name)
		message := "You are banned from this server!"
		if reason != "" {
			message += " Reason: " + reason
		}
		slog.Info("player rejected by ban", "name", s.name, "remote", s.conn.RemoteAddr(), "reason", reason)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect(message))
		return false
	}
	if !s.server.isWhitelistedPlayer(s.uuid, s.name) {
		slog.Info("player rejected by whitelist", "name", s.name, "remote", s.conn.RemoteAddr())
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("You are not white-listed on this server!"))
		return false
	}
	// 仅在通过身份认证、IP/玩家封禁与白名单检查后才唤醒休眠服务器，防止未认证连接反复唤醒。
	if _, _, wakeErr := s.server.Wake(); wakeErr != nil {
		slog.Error("登录唤醒休眠服务器失败", "error", wakeErr)
	}
	s.entityID = s.server.entityIDs.Add(1)

	if err := s.writeRawPacket(protocol.EncodeSetCompression(compressionThreshold)); err != nil {
		return false
	}
	if err := s.writePacket(protocol.EncodeLoginSuccessWithProperties(s.uuid, s.name, s.profileProperties)); err != nil {
		return false
	}

	packet, err = s.readPacket(loginTimeout)
	if err != nil {
		return false
	}
	if err := protocol.ParseLoginAcknowledged(packet); err != nil {
		slog.Debug("expected login acknowledged", "name", s.name, "error", err)
		return false
	}
	slog.Info("player logged in", "name", s.name, "remote", s.conn.RemoteAddr())
	return true
}

// clientIP 返回玩家真实 IP：启用 Velocity 现代转发时优先使用代理透传地址。
func (s *session) clientIP() string {
	if s.forwardedIP != "" {
		return s.forwardedIP
	}
	return remoteIP(s.conn)
}

// runVelocityForwarding 在登录阶段执行 Velocity Modern Forwarding（velocity:player_info）：
// 发送 Login Plugin Request（0x04），校验 Login Plugin Response（0x02）中的 HMAC-SHA256
// 签名与协议版本（v1–v4），并写入代理透传的真实 IP、UUID、用户名与皮肤属性。
func (s *session) runVelocityForwarding() bool {
	var msgIDBuf [4]byte
	if _, err := rand.Read(msgIDBuf[:]); err != nil {
		slog.Error("failed to generate velocity message id", "error", err)
		return false
	}
	messageID := int32(binary.BigEndian.Uint32(msgIDBuf[:]) & 0x7FFFFFFF)
	req := protocol.EncodeLoginPluginRequest(
		messageID,
		protocol.VelocityForwardingChannel,
		[]byte{protocol.VelocityForwardingMaxVersion},
	)
	if err := s.writeRawPacket(req); err != nil {
		return false
	}
	packet, err := s.readRawPacket(loginTimeout)
	if err != nil {
		slog.Debug("failed to read velocity login plugin response", "remote", s.conn.RemoteAddr(), "error", err)
		return false
	}
	resp, err := protocol.ParseLoginPluginResponse(packet)
	if err != nil || resp.MessageID != messageID || !resp.Successful {
		slog.Warn("rejecting direct or invalid velocity forwarding connection",
			"remote", s.conn.RemoteAddr(), "error", err, "successful", resp.Successful)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("This server requires you to connect with Velocity."))
		return false
	}
	info, err := protocol.ParseVelocityPlayerInfo(resp.Data, s.server.config.VelocityForwardingSecret)
	if err != nil {
		slog.Warn("rejecting invalid velocity forwarding payload", "remote", s.conn.RemoteAddr(), "error", err)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("Unable to verify Velocity forwarding signature."))
		return false
	}
	if !validUsername(info.Name) {
		slog.Warn("rejecting invalid velocity forwarded username", "remote", s.conn.RemoteAddr(), "name", info.Name)
		_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("Invalid forwarded username."))
		return false
	}
	s.forwardedIP = info.Address
	s.uuid = info.UUID
	s.name = info.Name
	s.profileProperties = info.Properties
	return true
}

// runOnlineAuthentication 执行正版登录：发起加密请求、接收并解密响应，
// 然后通过会话服务器验证玩家身份。成功后用会话服务器的权威数据
// 覆盖 s.uuid、s.name 与 s.profileProperties。
func (s *session) runOnlineAuthentication() bool {
	var verifyTokenBuf [4]byte
	verifyToken := verifyTokenBuf[:]
	if _, err := rand.Read(verifyToken); err != nil {
		slog.Error("failed to generate verify token", "error", err)
		return false
	}
	publicKey, err := s.server.r1605RSAPublicKeyDER()
	if err != nil {
		slog.Error("failed to marshal public key", "error", err)
		return false
	}
	if err := s.writeRawPacket(protocol.EncodeEncryptionRequest("", publicKey, verifyToken, true)); err != nil {
		return false
	}

	packet, err := s.readRawPacket(loginTimeout)
	if err != nil {
		return false
	}
	encryptedSecret, encryptedToken, err := protocol.ParseEncryptionResponse(packet)
	if err != nil {
		slog.Debug("rejecting malformed encryption response", "remote", s.conn.RemoteAddr(), "error", err)
		return false
	}
	// Minecraft 协议规定 Encryption Response 使用 RSA/PKCS#1 v1.5（不能用 OAEP）。
	// 标准库出于 Bleichenbacher 攻击风险将该 API 标记为弃用，但协议兼容性
	// 要求此处保留 PKCS#1 v1.5；不能替换为 rsa.DecryptOAEP。
	sharedSecret, err := rsa.DecryptPKCS1v15(rand.Reader, s.server.rsaKey, encryptedSecret)
	if err != nil || len(sharedSecret) != 16 {
		slog.Debug("failed to decrypt shared secret", "remote", s.conn.RemoteAddr(), "error", err)
		return false
	}
	token, err := rsa.DecryptPKCS1v15(rand.Reader, s.server.rsaKey, encryptedToken)
	if err != nil || subtle.ConstantTimeCompare(token, verifyToken) != 1 {
		slog.Debug("encryption verify token mismatch", "remote", s.conn.RemoteAddr())
		return false
	}

	block, err := aes.NewCipher(sharedSecret)
	if err != nil {
		slog.Debug("failed to create cipher", "remote", s.conn.RemoteAddr(), "error", err)
		return false
	}
	// 加密从此生效：后续读写都经 AES/CFB8（IV 即共享密钥）。
	s.reader = protocol.NewStreamReader(s.conn, protocol.NewCFB8Decrypter(block, sharedSecret))
	s.writer = protocol.NewStreamWriter(s.buffered, protocol.NewCFB8Encrypter(block, sharedSecret))

	profile, err := s.server.verifySession(s.name, protocol.ServerHash("", sharedSecret, publicKey))
	if err != nil {
		if errors.Is(err, errSessionRejected) {
			slog.Info("player failed session verification", "name", s.name, "remote", s.conn.RemoteAddr())
			// 尽力在已加密的通道上告知客户端，失败不影响断开。
			_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("Failed to verify username!"))
		} else {
			slog.Error("session verification failed", "name", s.name, "remote", s.conn.RemoteAddr(), "error", err)
			// 会话服务器不可用：给出与"账号验证失败"不同的提示，便于排查。
			_ = s.writeRawPacket(protocol.EncodeLoginDisconnect("无法连接会话服务器，请稍后重试"))
		}
		return false
	}
	s.uuid = profile.UUID
	s.name = profile.Name
	s.profileProperties = profile.Properties
	return true
}

// runConfiguration 执行配置阶段：发送 Brand、功能开关与 Known Packs，
// 协商成功后同步注册表条目并等待客户端确认。
func (s *session) runConfiguration() bool {
	s.configurationDeadline = time.Now().Add(configurationStageTimeout)
	s.configurationPackets = 0
	var initialBuf [4][]byte
	initial := initialBuf[:3]
	initial[0] = protocol.EncodeBrand(s.server.config.VersionName)
	initial[1] = protocol.EncodeFeatureFlags(r1605VanillaFeatureFlags)
	var knownPackBuf [1]protocol.KnownPack
	knownPackBuf[0] = corePack
	initial[2] = protocol.EncodeKnownPacks(knownPackBuf[:])
	if len(s.server.serverLinks) > 0 {
		initial = initialBuf[:4]
		initial[3] = protocol.EncodeConfigurationServerLinks(s.server.serverLinks)
	}
	if err := s.writePackets(initial...); err != nil {
		return false
	}

	// pendingPack 非 nil 表示已推送资源包、正等待客户端终态。原版把
	// resource pack 作为独立配置任务，任务完成后才发送 Finish Configuration。
	var pendingPack *resourcePackPending
	finishConfiguration := func() bool {
		if err := s.writePacket(protocol.EncodeFinishConfiguration()); err != nil {
			return false
		}
		return s.awaitConfigurationFinished()
	}

	for {
		packet, err := s.readConfigurationPacket()
		if err != nil {
			return false
		}
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			return false
		}
		switch packetID {
		case protocol.ConfigServerboundPacketIDKnownPacks:
			if pendingPack != nil {
				// Known Packs 已协商且注册表已发送，忽略重复包以防带宽放大。
				continue
			}
			packs, err := protocol.ParseKnownPacksResponse(packet)
			if err != nil {
				slog.Debug("malformed known packs response", "name", s.name, "error", err)
				return false
			}
			if !containsCorePack(packs) {
				slog.Info("client is missing the vanilla 1.21.11 data pack; cannot complete configuration", "name", s.name)
				return false
			}
			if err := s.sendRegistries(); err != nil {
				return false
			}
			if push := s.server.resourcePack.Load(); push != nil {
				if err := s.writePacket(push.packet); err != nil {
					return false
				}
				pendingPack = &resourcePackPending{uuid: push.uuid, required: push.required}
				continue
			}
			return finishConfiguration()
		case configServerboundPacketIDResourcePackResponse:
			if pendingPack == nil {
				// 未推送资源包时收到响应（客户端重发或旧资源包），忽略。
				continue
			}
			response, err := parseResourcePackResponse(packet)
			if err != nil {
				slog.Debug("malformed resource pack response", "name", s.name, "error", err)
				return false
			}
			switch pendingPack.handle(response) {
			case resourcePackDisconnect:
				slog.Info("client declined required resource pack", "name", s.name)
				_ = s.writePacket(encodeConfigurationDisconnectTranslatable(requiredResourcePackDisconnectKey))
				return false
			case resourcePackContinue:
				return finishConfiguration()
			default:
				// ACCEPTED/DOWNLOADED 或 UUID 不匹配：继续等待终态。
				continue
			}
		case protocol.ConfigServerboundPacketIDCookieResponse:
			s.handleCookieResponse(packet)
		case protocol.ConfigPacketIDClientInformation:
			if info, err := protocol.ParseClientInformation(packet); err == nil {
				s.setClientInfo(info)
			}
		case protocol.ConfigServerboundPacketIDPluginMessage:
			// 配置阶段的 minecraft:brand（原版 Custom Payload 空处理，只保存品牌）。
			s.handleCustomPayload(packet)
		default:
			// 忽略其余配置阶段数据包（Keep Alive、Pong 等）。
		}
	}
}

// sendRegistries 发送全部同步注册表的完整条目列表与标签。
// 客户端在配置阶段重建同步注册表：未发送的注册表会变为空（而不是回退内置数据），
// 因此即使 Known Packs 已提供条目定义，也必须逐个完整发送。
// 包内容对所有玩家一致，使用 New 时预编码的共享字节（只读），
// 多玩家加入不再重复分配/编码。
func (s *session) sendRegistries() error {
	for _, frame := range s.server.registryPackets {
		if err := s.writeFrame(frame); err != nil {
			return err
		}
	}
	return s.writeFrame(s.server.tagsPacket)
}

// buildRegistryPackets 预编码配置阶段的注册表与标签数据包（内容与会话无关）。
// 返回压缩后的完整帧：所有玩家共享同一份只读字节，加入风暴免去重复编码/压缩。
func buildRegistryPackets() (registryPackets [][]byte, tagsPacket []byte, err error) {
	synced := registry.Synchronized()
	registryPackets = make([][]byte, 0, len(synced))
	for _, reg := range synced {
		entries := make([]protocol.RegistryEntry, 0, len(reg.Entries))
		for _, name := range reg.Entries {
			entries = append(entries, protocol.RegistryEntry{Name: name})
		}
		frame, err := protocol.CompressPacketFrame(protocol.EncodeRegistryData(reg.Name, entries), compressionThreshold)
		if err != nil {
			return nil, nil, err
		}
		registryPackets = append(registryPackets, frame)
	}
	tagsPacket, err = protocol.CompressPacketFrame(protocol.EncodeUpdateTags(registryTags()), compressionThreshold)
	if err != nil {
		return nil, nil, err
	}
	return registryPackets, tagsPacket, nil
}

// registryTags 把全部需要发送的注册表标签转换为 Update Tags 包数据。
// 同步注册表与静态注册表（block、item 等）的标签都必须由服务器完整发送：
// 标签无法通过 Known Packs 获取，缺失会导致客户端解析本地数据失败。
func registryTags() []protocol.TagRegistry {
	synced := registry.AllTags()
	tags := make([]protocol.TagRegistry, 0, len(synced))
	for _, reg := range synced {
		entries := make([]protocol.TagEntry, 0, len(reg.Tags))
		for _, tag := range reg.Tags {
			entries = append(entries, protocol.TagEntry{Name: tag.Name, Entries: tag.Entries})
		}
		tags = append(tags, protocol.TagRegistry{Registry: reg.Name, Tags: entries})
	}
	return tags
}

// awaitConfigurationFinished 等待客户端的 Acknowledge Finish Configuration。
func (s *session) awaitConfigurationFinished() bool {
	for {
		packet, err := s.readConfigurationPacket()
		if err != nil {
			return false
		}
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			return false
		}
		switch packetID {
		case protocol.ConfigPacketIDFinishConfiguration:
			if err := protocol.ParseFinishConfigurationAck(packet); err != nil {
				return false
			}
			return true
		case protocol.ConfigServerboundPacketIDCookieResponse:
			s.handleCookieResponse(packet)
		case protocol.ConfigPacketIDClientInformation:
			if info, err := protocol.ParseClientInformation(packet); err == nil {
				s.setClientInfo(info)
			}
		case protocol.ConfigServerboundPacketIDPluginMessage:
			// Finish Configuration 之后仍可能收到 brand（如客户端重发），同样保存。
			s.handleCustomPayload(packet)
		default:
			// 忽略其他数据包。
		}
	}
}

var (
	r1605VanillaFeatureFlags = []string{"minecraft:vanilla"}
	r1605DimensionNames      = []string{
		world.DimensionOverworld.Name(),
		world.DimensionNether.Name(),
		world.DimensionEnd.Name(),
	}
)

// dimensionNames 返回 Login Play 声明的维度名列表（全部可用维度）。
func dimensionNames() []string {
	return r1605DimensionNames
}

// teleportTo 把玩家传送到目标维度的指定位置（/tp、/dimension、传送门共用）。
// 同维度：仅发送同步位置；跨维度：发送 Respawn + 等待区块 + 区块数据 + 位置，
// 并在新旧维度间同步玩家实体的可见性。传送后重置区块记录与下落状态。
// 仅由会话读循环调用（与读循环共享 teleportID 与区块流状态）。
func (s *session) teleportTo(dim world.Dimension, x, y, z float64, yaw, pitch float32) error {
	previous := s.dimensionID()
	teleportID := s.teleportID.Add(1)
	s.setPlayerPosition(x, y, z, yaw, pitch)
	s.resetFallState()

	if previous != dim {
		// 世界重建窗口：客户端在收到 Respawn 后会清空实体列表，
		// 期间暂停实体跟踪，完成全部重置包后 resume 并统一补发。
		s.server.suspendEntityTracking(s)
		// 旧维度的玩家实体隐藏，并从全部跟踪集中移除（与 Remove 广播
		// 同语义：观察者如重新接近会得到全新的 Add Entity）。
		s.server.broadcastPlayerRemoveFrom(s, previous)
		s.server.untrackEntityEverywhere(s.entityID)
		s.setDimension(dim)
	}

	centerX := int(math.Floor(x)) >> 4
	centerZ := int(math.Floor(z)) >> 4
	// 只有跨维度才清空已发送记录：Respawn 会让客户端丢弃整个客户端世界，
	// 必须重发新维度窗口；同维度 /tp 保留已发送集合（与原版 ChunkMap
	// 一致），只补发新进入视距的区块，并把视距外的旧区块 Forget 掉，
	// 避免重复发送客户端已有的 ChunkData。中心变化由 syncChunks 递增
	// generation 并重排流队列。
	if previous != dim {
		s.resetChunkTracking()
	}

	if previous != dim {
		packets := [7][]byte{
			protocol.EncodeRespawn(s.server.spawnInfo(dim, s.gameModeID()), 0),
			// Respawn 会重建客户端玩家实体并清空 permissionLevel；跨维度后重发
			// op 权限事件，保持 F3+F4 等管理员能力。
			protocol.EncodeEntityEvent(s.entityID, playerPermissionLevelEvent(s.server.opLevel(s.name))),
			s.server.difficultyPacket(),
			// 1.20.2+ 协议：Respawn 后必须重发“开始等待区块”。
			protocol.EncodeGameEvent(13, 0),
			// 客户端在 Respawn 后重建玩家实体并清空物品栏，必须重新同步
			// 选中槽位与物品栏内容，否则跨维度切换后客户端物品会显示为空。
			protocol.EncodeSetHeldSlot(int32(s.selectedHotbarSlot())),
			s.inventoryContentPacket(),
			protocol.EncodeSetCenterChunk(int32(centerX), int32(centerZ)),
		}
		if err := s.writePackets(packets[:]...); err != nil {
			return err
		}
	} else {
		if err := s.writePacket(protocol.EncodeSetCenterChunk(int32(centerX), int32(centerZ))); err != nil {
			return err
		}
	}
	if err := s.syncChunks(centerX, centerZ); err != nil {
		return err
	}
	s.noteTeleport(teleportID)
	if err := s.writePacket(protocol.EncodeSynchronizePlayerPosition(teleportID, x, y, z, 0, 0, 0, yaw, pitch)); err != nil {
		return err
	}
	if previous != dim {
		// 下界/末地为固定时间；进入主世界时同步时间与当前天气。
		if dim == world.DimensionOverworld {
			s.tryWrite(s.server.updateTimePacket())
			for _, packet := range s.server.weatherJoinPackets() {
				s.tryWrite(packet)
			}
		}
		// 跟踪集切换到新维度并恢复；随后一帧统一补发范围内的实体。
		s.server.resumeEntityTracking(s, dim)
		// 新维度的玩家实体注册给附近玩家（含主手/姿态/flags 等动态元数据，
		// 见 playerEntityMetadataPackets）。
		s.server.sendPlayerEntityAdd(s, dim, x, z)
	}
	s.server.broadcastPlayerMove(s)
	health, food, saturation := s.healthStatus()
	s.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	slog.Info("player teleported", "name", s.name, "dimension", dim, "x", x, "y", y, "z", z)
	return nil
}
