//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 不祥物品生成器（minecraft:ominous_item_spawner，原版 OminousItemSpawner）。
//
// 运行时由不祥模式的试炼刷怪笼与不祥宝库在结算奖励时生成（见
// trial_spawner.go / vault.go）；倒计时结束后在原位把携带的物品作为掉落物
// 弹出并移除自身，与原版 OminousItemSpawner.tick 的 spawnItem + discard
// 一致。
//
// 近似说明（未与 jar / 客户端逐字段对照，以下边界为明确的已知差异）：
//   - 物品由调用方传入（等价于原版 setItem），不内置战利品表，也不应用
//     item_modifier。
//   - 原版该实体没有同步元数据（客户端自行渲染携带的物品），因此这里只发送
//     Add Entity 与 Remove Entities，不发送任何元数据；客户端可见的物品悬浮
//     表现未验证。
//   - 原版保存 item 与 spawn_item_after_ticks；gmcs 的生成器只是短命运行时
//     状态，不写 entities.json，重启/重载后未到期的生成器直接消失。生成器
//     只在所在区块加载时倒计时（与原版实体只在已加载区块 tick 一致）；区块
//     卸载时暂停而不是提前掉落。
//   - 生成时向附近玩家广播，但不写入实体跟踪集合（与唤魔者尖牙一致），因此
//     中途进入范围的玩家看不到它。
const (
	// ominousItemSpawnerTypeName 是静态注册表 minecraft:entity_type 的条目名。
	ominousItemSpawnerTypeName = "minecraft:ominous_item_spawner"
	// ominousItemSpawnerDelayMin/Max 是“生成后到掉落物品”的 tick 区间。
	// 原版 OminousItemSpawner 在 60–120 tick（3–6 秒）之间取随机值，此处沿用
	// 该区间；区间本身尚未与 jar 常量逐字段核对。
	ominousItemSpawnerDelayMin   = 60
	ominousItemSpawnerDelayMax   = 120
	ominousItemSpawnerMaxDelay   = 600
	maxActiveOminousItemSpawners = 128
)

// ominousItemSpawner 是一台不祥物品生成器；字段由 Server.entityMu 保护。
type ominousItemSpawner struct {
	ID   int32
	UUID [16]byte
	// Dim 是生成器所在维度（生成后不变）。
	Dim world.Dimension

	X, Y, Z float64

	// Item 是到期后掉落的物品堆栈（对应原版 item 字段）：空堆栈只移除实体。
	Item item.Stack
	// TicksLeft 是距离掉落物品的剩余 tick（对应原版 spawn_item_after_ticks）。
	TicksLeft int
}

// ominousItemSpawnerDrop 是一台到期生成器的结算数据：掉落物需要在 entityMu
// 之外生成（spawnItem 会再次加锁），因此锁内只排队。
type ominousItemSpawnerDrop struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	item    item.Stack
}

// resolveOminousItemSpawnerID 解析生成器需要的实体类型 ID；缺项时保持 0，
// 生成请求被忽略（与其它可选实体一致：宁可不生成也不发送错误的注册表 ID）。
func (s *Server) resolveOminousItemSpawnerID() {
	if s == nil {
		return
	}
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", ominousItemSpawnerTypeName)
	if !ok {
		slog.Warn("缺少不祥物品生成器实体类型，不祥物品生成器已禁用")
		return
	}
	s.ominousItemSpawnerTypeID = typeID
}

// spawnOminousItemSpawner 在 (x, y, z) 生成一台不祥物品生成器，并向附近玩家
// 广播 Add Entity。delay 是距离掉落物品的 tick 数；<= 0 时按原版区间取随机值。
// 返回 nil 表示注册表缺少实体类型或坐标无效（调用方无需处理错误）。
func (s *Server) spawnOminousItemSpawner(dim world.Dimension, stack item.Stack, x, y, z float64, delay int) *ominousItemSpawner {
	if s == nil || s.ominousItemSpawnerTypeID == 0 || !finitePosition(x, y, z) {
		return nil
	}
	if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
		return nil
	}
	if delay <= 0 {
		delay = ominousItemSpawnerDelayMin +
			s.nextInt(ominousItemSpawnerDelayMax-ominousItemSpawnerDelayMin+1)
	} else if delay > ominousItemSpawnerMaxDelay {
		delay = ominousItemSpawnerMaxDelay
	}
	if stack.Count <= 0 {
		stack = item.Empty()
	} else if stack.Count > 64 {
		stack.Count = 64
	}
	spawner := &ominousItemSpawner{
		ID:        s.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       dim,
		X:         x,
		Y:         y,
		Z:         z,
		Item:      stack,
		TicksLeft: delay,
	}
	packet := protocol.EncodeAddEntity(spawner.ID, spawner.UUID, s.ominousItemSpawnerTypeID,
		x, y, z, 0, 0, 0, 0, 0)
	s.entityMu.Lock()
	if s.ominousItemSpawners == nil {
		s.ominousItemSpawners = make(map[int32]*ominousItemSpawner)
	}
	if len(s.ominousItemSpawners) >= maxActiveOminousItemSpawners {
		s.entityMu.Unlock()
		return nil
	}
	s.ominousItemSpawners[spawner.ID] = spawner
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return spawner
}

// ominousItemSpawnerChunkLoaded 报告生成器所在区块当前是否已加载。直接读
// 已创建世界的映射（不触发维度创建/实体加载）；世界未注册时返回 true
// （保持旧行为，避免生成器永久悬挂）。
func (s *Server) ominousItemSpawnerChunkLoaded(spawner *ominousItemSpawner) bool {
	if s == nil || spawner == nil || !finitePosition(spawner.X, spawner.Y, spawner.Z) {
		return false
	}
	s.worldMu.RLock()
	defer s.worldMu.RUnlock()
	w := s.worlds[spawner.Dim]
	if w == nil {
		return true
	}
	return w.ChunkLoaded(int(math.Floor(spawner.X)), int(math.Floor(spawner.Z)))
}

// tickOminousItemSpawners 推进全部不祥物品生成器：倒计时归零时在原位把物品
// 作为掉落物生成，并移除实体（原版 spawnItem + discard；掉落物沿用默认拾取
// 延迟）。生成器不参与生物 AI、环境伤害与反弃用，因此只在这里推进。
//
// 原版该实体与其他实体一样只在所在区块加载时 tick；未加载时这里暂停倒计时，
// 避免玩家离开后奖励在不可见的区块里提前消失。
func (s *Server) tickOminousItemSpawners(players []*session) {
	if s == nil {
		return
	}
	var dropBuf [16]ominousItemSpawnerDrop
	drops := dropBuf[:0]
	s.entityMu.Lock()
	if len(s.ominousItemSpawners) == 0 {
		s.entityMu.Unlock()
		return
	}
	s.worldMu.RLock()
	for id, spawner := range s.ominousItemSpawners {
		if spawner == nil || !finitePosition(spawner.X, spawner.Y, spawner.Z) {
			delete(s.ominousItemSpawners, id)
			continue
		}
		if w := s.worlds[spawner.Dim]; w != nil && !w.ChunkLoaded(int(math.Floor(spawner.X)), int(math.Floor(spawner.Z))) {
			continue
		}
		spawner.TicksLeft--
		if spawner.TicksLeft > 0 {
			continue
		}
		delete(s.ominousItemSpawners, id)
		drops = append(drops, ominousItemSpawnerDrop{
			id:   spawner.ID,
			dim:  spawner.Dim,
			x:    spawner.X,
			y:    spawner.Y,
			z:    spawner.Z,
			item: spawner.Item,
		})
	}
	s.worldMu.RUnlock()
	s.entityMu.Unlock()
	var idBuf [1]int32
	for _, drop := range drops {
		// 先让物品出现、再移除生成器，客户端不会看到“生成器消失而物品未到”。
		if !drop.item.IsEmpty() {
			s.spawnItem(drop.dim, drop.item, drop.x, drop.y, drop.z, 0, 0, 0, itemPickupDelayMining)
		}
		idBuf[0] = drop.id
		s.broadcastToNearby(drop.dim, protocol.EncodeRemoveEntities(idBuf[:]),
			drop.x, drop.z, players)
	}
}
