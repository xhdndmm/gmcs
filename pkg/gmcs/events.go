//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package gmcs

import (
	"strings"
	"sync"
)

// Cancellable 为可取消事件提供零分配的状态标记。
type Cancellable struct {
	cancelled bool
}

// Cancel 取消当前事件。
func (c *Cancellable) Cancel() { c.cancelled = true }

// Cancelled 返回事件是否已被监听器取消。
func (c *Cancellable) Cancelled() bool { return c.cancelled }

// PlayerJoinEvent 在玩家加入服务器时触发。
type PlayerJoinEvent struct {
	PlayerName string
	UUID       string
}

// PlayerQuitEvent 在玩家断开连接时触发。
type PlayerQuitEvent struct {
	PlayerName string
	UUID       string
}

// PlayerChatEvent 在玩家发送聊天消息时触发（可取消或改写消息）。
type PlayerChatEvent struct {
	Cancellable
	PlayerName string
	Message    string
}

// PlayerMoveEvent 在玩家移动时触发（可取消）。
type PlayerMoveEvent struct {
	Cancellable
	PlayerName    string
	Dimension     Dimension
	FromX, FromY  float64
	FromZ         float64
	ToX, ToY, ToZ float64
	Yaw, Pitch    float32
}

// BlockBreakEvent 在玩家破坏方块前触发（可取消）。
type BlockBreakEvent struct {
	Cancellable
	PlayerName string
	Dimension  Dimension
	X, Y, Z    int
	State      BlockState
}

// BlockPlaceEvent 在玩家放置方块前触发（可取消）。
type BlockPlaceEvent struct {
	Cancellable
	PlayerName string
	Dimension  Dimension
	X, Y, Z    int
	State      BlockState
}

// EntityDamageEvent 在实体受到伤害前触发（可取消或修改伤害值）。
type EntityDamageEvent struct {
	Cancellable
	EntityID   int32
	EntityType string
	Damage     float32
	Cause      string
}

// ChunkEvent 描述区块加载或卸载事件。
type ChunkEvent struct {
	Dimension Dimension
	ChunkX    int
	ChunkZ    int
}

// ChunkGenerator 是面向自定义地形生成的公开扩展接口。
type ChunkGenerator interface {
	GenerateChunk(cx, cz int, setBlock func(x, y, z int, state BlockState))
}

// EventBus 提供零反射、强类型的同步事件分发总线。
type EventBus struct {
	mu           sync.RWMutex
	playerJoin   []func(*PlayerJoinEvent)
	playerQuit   []func(*PlayerQuitEvent)
	playerChat   []func(*PlayerChatEvent)
	playerMove   []func(*PlayerMoveEvent)
	blockBreak   []func(*BlockBreakEvent)
	blockPlace   []func(*BlockPlaceEvent)
	entityDamage []func(*EntityDamageEvent)
	chunkLoad    []func(*ChunkEvent)
	chunkUnload  []func(*ChunkEvent)
}

// NewEventBus 创建一个空的强类型事件总线。
func NewEventBus() *EventBus { return &EventBus{} }

func (b *EventBus) OnPlayerJoin(fn func(*PlayerJoinEvent)) {
	b.mu.Lock()
	b.playerJoin = append(b.playerJoin, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerQuit(fn func(*PlayerQuitEvent)) {
	b.mu.Lock()
	b.playerQuit = append(b.playerQuit, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerChat(fn func(*PlayerChatEvent)) {
	b.mu.Lock()
	b.playerChat = append(b.playerChat, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerMove(fn func(*PlayerMoveEvent)) {
	b.mu.Lock()
	b.playerMove = append(b.playerMove, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnBlockBreak(fn func(*BlockBreakEvent)) {
	b.mu.Lock()
	b.blockBreak = append(b.blockBreak, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnBlockPlace(fn func(*BlockPlaceEvent)) {
	b.mu.Lock()
	b.blockPlace = append(b.blockPlace, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnEntityDamage(fn func(*EntityDamageEvent)) {
	b.mu.Lock()
	b.entityDamage = append(b.entityDamage, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnChunkLoad(fn func(*ChunkEvent)) {
	b.mu.Lock()
	b.chunkLoad = append(b.chunkLoad, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnChunkUnload(fn func(*ChunkEvent)) {
	b.mu.Lock()
	b.chunkUnload = append(b.chunkUnload, fn)
	b.mu.Unlock()
}

func (b *EventBus) EmitPlayerJoin(e *PlayerJoinEvent) {
	b.mu.RLock()
	for _, fn := range b.playerJoin {
		fn(e)
	}
	b.mu.RUnlock()
}

func (b *EventBus) EmitPlayerQuit(e *PlayerQuitEvent) {
	b.mu.RLock()
	for _, fn := range b.playerQuit {
		fn(e)
	}
	b.mu.RUnlock()
}

func (b *EventBus) EmitPlayerChat(e *PlayerChatEvent) bool {
	b.mu.RLock()
	for _, fn := range b.playerChat {
		fn(e)
		if e.Cancelled() {
			break
		}
	}
	b.mu.RUnlock()
	return !e.Cancelled()
}

func (b *EventBus) EmitPlayerMove(e *PlayerMoveEvent) bool {
	b.mu.RLock()
	for _, fn := range b.playerMove {
		fn(e)
		if e.Cancelled() {
			break
		}
	}
	b.mu.RUnlock()
	return !e.Cancelled()
}

func (b *EventBus) EmitBlockBreak(e *BlockBreakEvent) bool {
	b.mu.RLock()
	for _, fn := range b.blockBreak {
		fn(e)
		if e.Cancelled() {
			break
		}
	}
	b.mu.RUnlock()
	return !e.Cancelled()
}

func (b *EventBus) EmitBlockPlace(e *BlockPlaceEvent) bool {
	b.mu.RLock()
	for _, fn := range b.blockPlace {
		fn(e)
		if e.Cancelled() {
			break
		}
	}
	b.mu.RUnlock()
	return !e.Cancelled()
}

func (b *EventBus) EmitEntityDamage(e *EntityDamageEvent) bool {
	b.mu.RLock()
	for _, fn := range b.entityDamage {
		fn(e)
		if e.Cancelled() {
			break
		}
	}
	b.mu.RUnlock()
	return !e.Cancelled()
}

func (b *EventBus) EmitChunkLoad(e *ChunkEvent) {
	b.mu.RLock()
	for _, fn := range b.chunkLoad {
		fn(e)
	}
	b.mu.RUnlock()
}

func (b *EventBus) EmitChunkUnload(e *ChunkEvent) {
	b.mu.RLock()
	for _, fn := range b.chunkUnload {
		fn(e)
	}
	b.mu.RUnlock()
}

// CommandHandler 是 SDK 自定义命令的处理签名。
type CommandHandler func(sender string, args []string) string

// CommandRegistry 管理 SDK 注册的自定义命令。
type CommandRegistry struct {
	mu       sync.RWMutex
	handlers map[string]CommandHandler
}

// NewCommandRegistry 创建一个自定义命令注册表。
func NewCommandRegistry() *CommandRegistry {
	return &CommandRegistry{handlers: make(map[string]CommandHandler)}
}

// Register 注册一个不区分大小写的自定义命令名（自动忽略前导 "/"）。
func (r *CommandRegistry) Register(name string, fn CommandHandler) {
	key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	if key == "" || fn == nil {
		return
	}
	r.mu.Lock()
	r.handlers[key] = fn
	r.mu.Unlock()
}

// Dispatch 尝试分发命令字符串，命中时返回输出文本与 true。
func (r *CommandRegistry) Dispatch(sender, line string) (string, bool) {
	fields := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "/"))
	if len(fields) == 0 {
		return "", false
	}
	key := strings.ToLower(fields[0])
	r.mu.RLock()
	fn, ok := r.handlers[key]
	r.mu.RUnlock()
	if !ok {
		return "", false
	}
	return fn(sender, fields[1:]), true
}

type scheduledTask struct {
	nextTick int64
	period   int64
	fn       func(tick int64)
}

// Scheduler 提供基于游戏刻的延时与周期任务调度器。
type Scheduler struct {
	mu    sync.Mutex
	tasks []scheduledTask
}

// NewScheduler 创建一个空的刻调度器。
func NewScheduler() *Scheduler { return &Scheduler{} }

// AfterTicks 注册在 targetTick 触发一次的延时回调。
func (s *Scheduler) AfterTicks(targetTick int64, fn func(tick int64)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.tasks = append(s.tasks, scheduledTask{nextTick: targetTick, fn: fn})
	s.mu.Unlock()
}

// EveryTicks 注册每 period 刻重复触发的周期回调。
func (s *Scheduler) EveryTicks(startTick, period int64, fn func(tick int64)) {
	if fn == nil || period <= 0 {
		return
	}
	s.mu.Lock()
	s.tasks = append(s.tasks, scheduledTask{nextTick: startTick, period: period, fn: fn})
	s.mu.Unlock()
}

// Tick 在给定游戏刻执行所有到期任务。
func (s *Scheduler) Tick(currentTick int64) {
	s.mu.Lock()
	if len(s.tasks) == 0 {
		s.mu.Unlock()
		return
	}
	var due []func(int64)
	kept := s.tasks[:0]
	for _, task := range s.tasks {
		if currentTick >= task.nextTick {
			due = append(due, task.fn)
			if task.period > 0 {
				task.nextTick = currentTick + task.period
				kept = append(kept, task)
			}
		} else {
			kept = append(kept, task)
		}
	}
	s.tasks = kept
	s.mu.Unlock()

	for _, fn := range due {
		fn(currentTick)
	}
}
