//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package gmcs

import (
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
)

// Cancellable 为可取消事件提供零分配的状态标记。
type Cancellable struct {
	cancelled bool
}

// Cancel 取消当前事件。
func (c *Cancellable) Cancel() {
	if c != nil {
		c.cancelled = true
	}
}

// Cancelled 返回事件是否已被监听器取消。
func (c *Cancellable) Cancelled() bool { return c != nil && c.cancelled }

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

func appendListenerCOW[T any](ptr *atomic.Pointer[[]func(*T)], fn func(*T)) {
	var next []func(*T)
	if cur := ptr.Load(); cur != nil {
		old := *cur
		next = make([]func(*T), len(old)+1)
		copy(next, old)
		next[len(old)] = fn
	} else {
		next = []func(*T){fn}
	}
	ptr.Store(&next)
}

// EventBus 提供零反射、强类型的同步事件分发总线。
// 监听器列表使用写时复制（atomic.Pointer 快照），分发路径无锁且零分配。
type EventBus struct {
	mu           sync.Mutex
	playerJoin   atomic.Pointer[[]func(*PlayerJoinEvent)]
	playerQuit   atomic.Pointer[[]func(*PlayerQuitEvent)]
	playerChat   atomic.Pointer[[]func(*PlayerChatEvent)]
	playerMove   atomic.Pointer[[]func(*PlayerMoveEvent)]
	blockBreak   atomic.Pointer[[]func(*BlockBreakEvent)]
	blockPlace   atomic.Pointer[[]func(*BlockPlaceEvent)]
	entityDamage atomic.Pointer[[]func(*EntityDamageEvent)]
	chunkLoad    atomic.Pointer[[]func(*ChunkEvent)]
	chunkUnload  atomic.Pointer[[]func(*ChunkEvent)]
}

// NewEventBus 创建一个空的强类型事件总线。
func NewEventBus() *EventBus { return &EventBus{} }

func (b *EventBus) OnPlayerJoin(fn func(*PlayerJoinEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.playerJoin, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerQuit(fn func(*PlayerQuitEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.playerQuit, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerChat(fn func(*PlayerChatEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.playerChat, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnPlayerMove(fn func(*PlayerMoveEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.playerMove, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnBlockBreak(fn func(*BlockBreakEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.blockBreak, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnBlockPlace(fn func(*BlockPlaceEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.blockPlace, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnEntityDamage(fn func(*EntityDamageEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.entityDamage, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnChunkLoad(fn func(*ChunkEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.chunkLoad, fn)
	b.mu.Unlock()
}

func (b *EventBus) OnChunkUnload(fn func(*ChunkEvent)) {
	if b == nil || fn == nil {
		return
	}
	b.mu.Lock()
	appendListenerCOW(&b.chunkUnload, fn)
	b.mu.Unlock()
}

func (b *EventBus) EmitPlayerJoin(e *PlayerJoinEvent) {
	if b == nil || e == nil {
		return
	}
	if ptr := b.playerJoin.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
		}
	}
}

func (b *EventBus) EmitPlayerQuit(e *PlayerQuitEvent) {
	if b == nil || e == nil {
		return
	}
	if ptr := b.playerQuit.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
		}
	}
}

func (b *EventBus) EmitPlayerChat(e *PlayerChatEvent) bool {
	if b == nil || e == nil {
		return false
	}
	if ptr := b.playerChat.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
			if e.Cancelled() {
				break
			}
		}
	}
	return !e.Cancelled()
}

func (b *EventBus) EmitPlayerMove(e *PlayerMoveEvent) bool {
	if b == nil || e == nil {
		return false
	}
	if ptr := b.playerMove.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
			if e.Cancelled() {
				break
			}
		}
	}
	return !e.Cancelled()
}

func (b *EventBus) EmitBlockBreak(e *BlockBreakEvent) bool {
	if b == nil || e == nil {
		return false
	}
	if ptr := b.blockBreak.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
			if e.Cancelled() {
				break
			}
		}
	}
	return !e.Cancelled()
}

func (b *EventBus) EmitBlockPlace(e *BlockPlaceEvent) bool {
	if b == nil || e == nil {
		return false
	}
	if ptr := b.blockPlace.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
			if e.Cancelled() {
				break
			}
		}
	}
	return !e.Cancelled()
}

func (b *EventBus) EmitEntityDamage(e *EntityDamageEvent) bool {
	if b == nil || e == nil {
		return false
	}
	if ptr := b.entityDamage.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
			if e.Cancelled() {
				break
			}
		}
	}
	return !e.Cancelled()
}

func (b *EventBus) EmitChunkLoad(e *ChunkEvent) {
	if b == nil || e == nil {
		return
	}
	if ptr := b.chunkLoad.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
		}
	}
}

func (b *EventBus) EmitChunkUnload(e *ChunkEvent) {
	if b == nil || e == nil {
		return
	}
	if ptr := b.chunkUnload.Load(); ptr != nil {
		for _, fn := range *ptr {
			fn(e)
		}
	}
}

// CommandHandler 是 SDK 自定义命令的处理签名。
type CommandHandler func(sender string, args []string) string

// CommandRegistry 管理 SDK 注册的自定义命令。
type CommandRegistry struct {
	mu       sync.Mutex
	handlers atomic.Pointer[map[string]CommandHandler]
}

// NewCommandRegistry 创建一个自定义命令注册表。
func NewCommandRegistry() *CommandRegistry {
	r := &CommandRegistry{}
	empty := make(map[string]CommandHandler)
	r.handlers.Store(&empty)
	return r
}

func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' {
			return strings.ToLower(s)
		}
	}
	return s
}

func splitFirstCommandToken(s string) (token, rest string) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= utf8.RuneSelf {
			idx := strings.IndexFunc(s[i:], unicode.IsSpace)
			if idx < 0 {
				return s, ""
			}
			split := i + idx
			return s[:split], strings.TrimSpace(s[split:])
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			return s[:i], strings.TrimSpace(s[i+1:])
		}
	}
	return s, ""
}

// Register 注册一个不区分大小写的自定义命令名（自动忽略前导 "/"）。
func (r *CommandRegistry) Register(name string, fn CommandHandler) {
	if r == nil {
		return
	}
	key := asciiLower(strings.TrimPrefix(strings.TrimSpace(name), "/"))
	if key == "" || fn == nil {
		return
	}
	r.mu.Lock()
	var next map[string]CommandHandler
	if cur := r.handlers.Load(); cur != nil {
		next = make(map[string]CommandHandler, len(*cur)+1)
		for k, v := range *cur {
			next[k] = v
		}
	} else {
		next = make(map[string]CommandHandler, 1)
	}
	next[key] = fn
	r.handlers.Store(&next)
	r.mu.Unlock()
}

// Dispatch 尝试分发命令字符串，命中时返回输出文本与 true。
func (r *CommandRegistry) Dispatch(sender, line string) (string, bool) {
	if r == nil {
		return "", false
	}
	ptr := r.handlers.Load()
	if ptr == nil || len(*ptr) == 0 {
		return "", false
	}
	trimmed := strings.TrimPrefix(strings.TrimSpace(line), "/")
	if trimmed == "" {
		return "", false
	}
	cmd, rest := splitFirstCommandToken(trimmed)
	fn, ok := (*ptr)[asciiLower(cmd)]
	if !ok {
		return "", false
	}
	if rest == "" {
		return fn(sender, nil), true
	}
	return fn(sender, strings.Fields(rest)), true
}

type scheduledTask struct {
	nextTick int64
	period   int64
	fn       func(tick int64)
}

// Scheduler 提供基于游戏刻的延时与周期任务调度器。
type Scheduler struct {
	hasTasks atomic.Bool
	mu       sync.Mutex
	tasks    []scheduledTask
}

// NewScheduler 创建一个空的刻调度器。
func NewScheduler() *Scheduler { return &Scheduler{} }

// AfterTicks 注册在 targetTick 触发一次的延时回调。
func (s *Scheduler) AfterTicks(targetTick int64, fn func(tick int64)) {
	if s == nil || fn == nil {
		return
	}
	s.mu.Lock()
	s.tasks = append(s.tasks, scheduledTask{nextTick: targetTick, fn: fn})
	s.hasTasks.Store(true)
	s.mu.Unlock()
}

// EveryTicks 注册每 period 刻重复触发的周期回调。
func (s *Scheduler) EveryTicks(startTick, period int64, fn func(tick int64)) {
	if s == nil || fn == nil || period <= 0 {
		return
	}
	s.mu.Lock()
	s.tasks = append(s.tasks, scheduledTask{nextTick: startTick, period: period, fn: fn})
	s.hasTasks.Store(true)
	s.mu.Unlock()
}

// Tick 在给定游戏刻执行所有到期任务。
func (s *Scheduler) Tick(currentTick int64) {
	if s == nil || !s.hasTasks.Load() {
		return
	}
	s.mu.Lock()
	if len(s.tasks) == 0 {
		s.hasTasks.Store(false)
		s.mu.Unlock()
		return
	}
	var first func(int64)
	var due []func(int64)
	kept := s.tasks[:0]
	for _, task := range s.tasks {
		if currentTick >= task.nextTick {
			if first == nil {
				first = task.fn
			} else {
				if due == nil {
					due = []func(int64){first, task.fn}
				} else {
					due = append(due, task.fn)
				}
			}
			if task.period > 0 {
				task.nextTick = currentTick + task.period
				kept = append(kept, task)
			}
		} else {
			kept = append(kept, task)
		}
	}
	s.tasks = kept
	if len(kept) == 0 {
		s.hasTasks.Store(false)
	}
	s.mu.Unlock()

	if due != nil {
		for _, fn := range due {
			fn(currentTick)
		}
		return
	}
	if first != nil {
		first(currentTick)
	}
}
