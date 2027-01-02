//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"sync"
	"unicode/utf8"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// commandBlockEntityTypeID 缓存命令方块实体类型 ID；命令方块即使尚未设置
// 命令也必须在区块中保留方块实体，不能被 Empty 剪枝。
var commandBlockEntityTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block")
	return id
})

const (
	maxBlockEntityBees  = 64
	maxBlockEntityItems = 256
)

// 方块实体（block entity）：目前仅支持容器类方块（箱子/陷阱箱/木桶等）的
// 槽位内容。数据随区块负载持久化，并在 Chunk Data 包中发送给客户端。
//
// 说明：原版方块实体是带类型的 NBT 结构，且带箱子 GUI 动画（Block Event
// 「open」）。本实现只保存槽位内容（类型由方块本身决定），不保存自定义名称、
// 锁定标记等原版字段。

// ContainerItem 是容器槽位中的物品（物品注册表 ID + 数量 + 组件覆盖）。
type ContainerItem struct {
	ItemID int32
	Count  int32
	// PotionID 是药水内容覆盖（0 = 无；N > 0 表示药水注册表 ID N-1）。
	PotionID int32
	// Damage 是耐久损耗（minecraft:damage；0 = 未损耗）。
	Damage int32
	// RepairCost 是铁砧累积惩罚（minecraft:repair_cost；0 = 无）。
	RepairCost int32
	// CustomName 是自定义名称（minecraft:custom_name；空 = 无）。
	CustomName string
	// Enchantments 是附魔（minecraft:enchantments）；按附魔 ID 升序。
	Enchantments []EnchantedItem
	// TrimPattern / TrimMaterial 是纹饰（minecraft:trim 的图案与材质名；空 = 无）。
	TrimPattern  string
	TrimMaterial string
	// Components 是其余数据组件的原始网络负载（按组件 ID 升序）。
	Components []StoredComponent
}

// StoredComponent 是一个数据组件的原始网络负载（不含组件 ID）。
type StoredComponent struct {
	ID   int32
	Data []byte
}

// EnchantedItem 是一个附魔条目（附魔注册表 ID 与等级）。
type EnchantedItem struct {
	ID    int32
	Level int32
}

// IsEmpty 报告槽位是否为空。
func (c ContainerItem) IsEmpty() bool {
	return c.Count <= 0 || c.ItemID <= 0
}

// BlockEntityProfileProperty 是玩家头方块实体 profile 的一个皮肤属性。
type BlockEntityProfileProperty struct {
	Name      string
	Value     string
	Signature string
}

// BlockEntity 是一个方块实体的数据。
type BlockEntity struct {
	// TypeID 是方块实体类型 ID（静态注册表 minecraft:block_entity_type）。
	TypeID int32
	// Items 是容器槽位（顺序即槽位顺序）；nil 表示空容器。
	Items []ContainerItem
	// LootTable 是结构战利品表（由生成器/转换工具保留；服务器打开容器时
	// 尚未按原版延迟求值）。
	LootTable string
	// BurnRemaining / BurnTotal 是熔炉类方块的燃料剩余/总时长（tick）。
	BurnRemaining int32
	BurnTotal     int32
	// CookProgress / CookTotal 是熔炉类方块的烹饪进度/总时长（tick）。
	CookProgress int32
	CookTotal    int32
	// BrewTime / BrewFuel 是酿造台方块的酿造进度（tick，400 → 0）
	// 与剩余酿造次数（1 个烈焰粉 = 20 次）。
	BrewTime int32
	BrewFuel int32
	// TransferCooldown 是漏斗的剩余传送冷却（tick；原版 TransferCooldown）。
	// 非漏斗方块为 0。
	TransferCooldown int32
	// GatewayExit / GatewayExact 是末地折跃门的 ExitPortal 目标与 exact 标记。
	GatewayExit  [3]int
	GatewayExact bool
	// 刷怪笼数据（结构模板生成与 /data 读写，由 tickSpawners 驱动刷怪）。
	SpawnerEntity   string
	SpawnerDelay    int32
	SpawnerMinDelay int32
	SpawnerMaxDelay int32
	// 告示牌四行文本（front/back），由结构模板 NBT 转换。
	FrontText [4]string
	BackText  [4]string
	// 告示牌过滤后文本（front_text/back_text 的 filtered_messages）。
	SignFrontFiltered [4]string
	SignBackFiltered  [4]string
	// 告示牌文本样式（原版 SignText.color / hasGlowingText 与 is_waxed）。
	// HasSignStyle=false 时颜色按默认黑色(15)、不发光、未蜡封处理。
	HasSignStyle     bool
	SignFrontColor   uint8
	SignFrontGlowing bool
	SignBackColor    uint8
	SignBackGlowing  bool
	SignWaxed        bool
	// LecternPage 是讲台当前页码（0 起；无书时为 0）。
	LecternPage int32
	// Bees 是蜂箱/蜂巢中的蜜蜂（BeehiveBlockEntity 的 bees 列表）。
	Bees []BeeEntry
	// PotDecorations 是装饰罐四个面的图案物品 ID（back/left/right/front）；
	// 0 表示使用默认砖面。
	PotDecorations [4]int32
	// CampfireCookProgress / CampfireCookTotal 是营火 4 个食物槽各自的
	// 烹饪进度与总时长（tick；对应原版 CampfireBlockEntity 的 CookingTimes /
	// CookingTotalTimes），下标与 Items[0..3] 槽位一一对应。
	CampfireCookProgress [4]int32
	CampfireCookTotal    [4]int32
	// ChiseledBookshelfLastSlot 是雕纹书架最后交互槽位的 1 基编号
	// （原版 ChiseledBookShelfBlockEntity.lastInteractedSlot + 1）：0 表示从未
	// 交互（零值即该语义），1–6 对应槽位 0–5，比较器输出直接取该值。
	ChiseledBookshelfLastSlot int32
	// 试炼刷怪笼运行时状态（gmcs 自有持久化表示）。原版 TrialSpawner 的 NBT
	// 字段（cooldown_ends_at / next_mob_spawns_at 等）尚未逐字段核对，这里
	// 直接保存运行时相位与剩余 tick，保证区块重载后行为可恢复。
	TrialSpawnerStarting      bool
	TrialSpawnerActive        bool
	TrialSpawnerOminous       bool
	TrialSpawnerOminousReward bool
	TrialSpawnerCooldown      int32
	TrialSpawnerRewardTicks   int32
	TrialSpawnerEjectTicks    int32
	TrialSpawnerMobIDs        []int32
	// 宝库运行时状态（gmcs 自有持久化表示）。VaultPlayerUUID 是当前开启者，
	// VaultRewarded 是已经领取过奖励的玩家集合；原版 Vault 的 NBT 字段
	// （rewarded_players / shared_data 等）尚未逐字段核对。
	VaultOminous     bool
	VaultUnlockTicks int32
	VaultPlayerUUID  [16]byte
	VaultRewarded    [][16]byte
	// 玩家头方块实体的 ResolvableProfile（player_head/player_wall_head）。
	ProfileName       string
	ProfileUUID       [16]byte
	ProfileProperties []BlockEntityProfileProperty
	// 命令方块数据（command_block / repeating_command_block / chain_command_block）。
	Command             string
	SuccessCount        int32
	TrackOutput         bool
	CommandBlockPowered bool
	CommandBlockAuto    bool
}

// BeeEntry 是蜂箱/蜂巢中的一只蜜蜂（原版 BeehiveBlockEntity.BeeData）。
// 只保存生成/持久化需要的两个 tick 字段；entity_data 固定为 minecraft:bee。
type BeeEntry struct {
	TicksInHive    int32
	MinTicksInHive int32
}

// Empty 报告方块实体是否没有任何内容（槽位全空且无处理进度）。
func (b BlockEntity) Empty() bool {
	if b.TypeID != 0 && b.TypeID == commandBlockEntityTypeID() {
		return false
	}
	if b.ProfileName != "" || b.ProfileUUID != ([16]byte{}) || len(b.ProfileProperties) > 0 || b.LootTable != "" || b.GatewayExact || b.GatewayExit != [3]int{} || b.SpawnerEntity != "" || b.SpawnerDelay > 0 || b.SpawnerMinDelay > 0 || b.SpawnerMaxDelay > 0 || b.FrontText != [4]string{} || b.BackText != [4]string{} || b.SignFrontFiltered != [4]string{} || b.SignBackFiltered != [4]string{} || b.HasSignStyle || b.SignWaxed || b.SignFrontGlowing || b.SignBackGlowing || b.BurnRemaining > 0 || b.CookProgress > 0 || b.BrewTime > 0 || b.BrewFuel > 0 || b.TransferCooldown > 0 || b.LecternPage > 0 || len(b.Bees) > 0 || b.PotDecorations != [4]int32{} || b.CampfireCookProgress != [4]int32{} || b.CampfireCookTotal != [4]int32{} || b.ChiseledBookshelfLastSlot > 0 || b.TrialSpawnerStarting || b.TrialSpawnerActive || b.TrialSpawnerOminous || b.TrialSpawnerOminousReward || b.TrialSpawnerCooldown > 0 || b.TrialSpawnerRewardTicks > 0 || b.TrialSpawnerEjectTicks > 0 || len(b.TrialSpawnerMobIDs) > 0 || b.VaultOminous || b.VaultUnlockTicks > 0 || b.VaultPlayerUUID != [16]byte{} || len(b.VaultRewarded) > 0 || b.Command != "" || b.SuccessCount > 0 || b.TrackOutput || b.CommandBlockPowered || b.CommandBlockAuto {
		return false
	}
	for _, slot := range b.Items {
		if !slot.IsEmpty() {
			return false
		}
	}
	return true
}

// blockEntityIndex 把区块内局部坐标（x, z 为 0–15）映射为方块实体表键。
func blockEntityIndex(x, y, z int) int {
	return ((y - WorldMinY) << 8) | (z << 4) | x
}

// BlockEntityAt 返回区块内坐标 (x, y, z) 处的方块实体数据（槽位切片独立拷贝，
// 避免与 SetBlockEntityItems 的就地更新并发竞态）。
func (c *Chunk) BlockEntityAt(x, y, z int) (BlockEntity, bool) {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return BlockEntity{}, false
	}
	if _, ok := SectionIndex(y); !ok {
		return BlockEntity{}, false
	}
	if c.blockEntityCount.Load() == 0 {
		return BlockEntity{}, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	entity, ok := c.blockEntities[blockEntityIndex(x, y, z)]
	if ok && len(entity.Items) > 0 {
		items := make([]ContainerItem, len(entity.Items))
		copy(items, entity.Items)
		entity.Items = items
	}
	return entity, ok
}

// ReadBlockEntityItems 在持有区块读锁时把方块实体槽位拷贝到调用方提供的 dst
// 切片中（零分配、无并发竞态）。返回实际拷贝的槽位数与方块实体是否存在。
func (c *Chunk) ReadBlockEntityItems(x, y, z int, dst []ContainerItem) (int, bool) {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return 0, false
	}
	if _, ok := SectionIndex(y); !ok {
		return 0, false
	}
	if c.blockEntityCount.Load() == 0 {
		return 0, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	entity, ok := c.blockEntities[blockEntityIndex(x, y, z)]
	if !ok {
		return 0, false
	}
	n := copy(dst, entity.Items)
	return n, true
}

// SetBlockEntity 设置区块内坐标 (x, y, z) 处的方块实体数据。
func (c *Chunk) SetBlockEntity(x, y, z int, entity BlockEntity) {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return
	}
	if _, ok := SectionIndex(y); !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	index := blockEntityIndex(x, y, z)
	if entity.Empty() {
		delete(c.blockEntities, index)
		if len(c.blockEntities) == 0 {
			c.blockEntities = nil
		}
		c.blockEntityCount.Store(int32(len(c.blockEntities)))
		c.revision++
		return
	}
	if c.blockEntities == nil {
		c.blockEntities = make(map[int]BlockEntity)
	}
	c.blockEntities[index] = entity
	c.blockEntityCount.Store(int32(len(c.blockEntities)))
	c.revision++
}

// SetBlockEntityItems 就地更新区块内坐标处方块实体的槽位（以及可选的传送冷却），
// 复用已有 Items 切片底层数组，消除漏斗搬运热路径上的切片分配。
func (c *Chunk) SetBlockEntityItems(x, y, z int, typeID int32, src []ContainerItem, cooldown int32, updateCooldown bool) {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return
	}
	if _, ok := SectionIndex(y); !ok {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	index := blockEntityIndex(x, y, z)
	entity, ok := c.blockEntities[index]
	if !ok {
		hasItem := false
		for i := range src {
			if !src[i].IsEmpty() {
				hasItem = true
				break
			}
		}
		if !hasItem && (!updateCooldown || cooldown <= 0) && (typeID == 0 || typeID != commandBlockEntityTypeID()) {
			return
		}
		entity.TypeID = typeID
	} else if entity.TypeID == 0 {
		entity.TypeID = typeID
	}
	if cap(entity.Items) >= len(src) {
		prevLen := len(entity.Items)
		entity.Items = entity.Items[:len(src)]
		copy(entity.Items, src)
		if prevLen > len(src) {
			clear(entity.Items[len(src):prevLen])
		}
	} else {
		entity.Items = make([]ContainerItem, len(src))
		copy(entity.Items, src)
	}
	if updateCooldown {
		entity.TransferCooldown = cooldown
	}
	if entity.Empty() {
		delete(c.blockEntities, index)
		if len(c.blockEntities) == 0 {
			c.blockEntities = nil
		}
		c.blockEntityCount.Store(int32(len(c.blockEntities)))
		c.revision++
		return
	}
	if c.blockEntities == nil {
		c.blockEntities = make(map[int]BlockEntity)
	}
	c.blockEntities[index] = entity
	c.blockEntityCount.Store(int32(len(c.blockEntities)))
	c.revision++
}

// RemoveBlockEntity 删除区块内坐标处的方块实体数据。
func (c *Chunk) RemoveBlockEntity(x, y, z int) {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return
	}
	if _, ok := SectionIndex(y); !ok {
		return
	}
	if c.blockEntityCount.Load() == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.blockEntities, blockEntityIndex(x, y, z))
	if len(c.blockEntities) == 0 {
		c.blockEntities = nil
	}
	c.blockEntityCount.Store(int32(len(c.blockEntities)))
}

// SetTransferCooldown 就地更新区块内坐标处方块实体的传送冷却字段
// （漏斗每 tick 递减时调用：不重建槽位数组，也不产生闭包分配）；
// 记录不存在时返回 false，更新后为空的记录会被删除。返回是否修改了记录。
func (c *Chunk) SetTransferCooldown(x, y, z int, cooldown int32) bool {
	if x < 0 || x >= SectionSize || z < 0 || z >= SectionSize {
		return false
	}
	if _, ok := SectionIndex(y); !ok {
		return false
	}
	if c.blockEntityCount.Load() == 0 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	index := blockEntityIndex(x, y, z)
	entity, ok := c.blockEntities[index]
	if !ok {
		return false
	}
	entity.TransferCooldown = cooldown
	if cooldown <= 0 && entity.Empty() {
		delete(c.blockEntities, index)
		if len(c.blockEntities) == 0 {
			c.blockEntities = nil
		}
		c.blockEntityCount.Store(int32(len(c.blockEntities)))
		return true
	}
	c.blockEntities[index] = entity
	c.blockEntityCount.Store(int32(len(c.blockEntities)))
	return true
}

// BlockEntityCount 返回区块中的方块实体数量。
func (c *Chunk) BlockEntityCount() int {
	return int(c.blockEntityCount.Load())
}

// ForEachBlockEntity 遍历区块中的方块实体（顺序不确定）。回调在持有区块读锁时
// 调用，不能回调内修改区块。
func (c *Chunk) ForEachBlockEntity(fn func(x, y, z int, entity BlockEntity)) {
	if c.blockEntityCount.Load() == 0 {
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	for index, entity := range c.blockEntities {
		x := index & 0xF
		z := (index >> 4) & 0xF
		y := (index >> 8) + WorldMinY
		fn(x, y, z, entity)
	}
}

// appendBlockEntityPacketData 把区块中的全部方块实体按 Chunk Data 包格式
// 追加到 dst。调用方必须持有 c.mu（读或写）。
//
// 每个条目为：packed XZ（u8：x<<4|z）、y（i16）、type（VarInt 方块实体类型 ID）、
// NBT（匿名 NBT，此处为含 Items 的空 compound）。
func (c *Chunk) appendBlockEntityPacketData(dst []byte) []byte {
	count := len(c.blockEntities)
	dst = protocol.AppendVarInt(dst, int32(count))
	if count == 0 {
		return dst
	}
	if count == 1 {
		for index, entity := range c.blockEntities {
			x := index & 0xF
			z := (index >> 4) & 0xF
			y := (index >> 8) + WorldMinY
			dst = append(dst, byte((x<<4)|z))
			dst = protocol.AppendInt16(dst, int16(y))
			dst = protocol.AppendVarInt(dst, entity.TypeID)
			return appendBlockEntityNBT(dst, entity)
		}
	}
	// 按索引排序输出，保证结果确定（map 遍历顺序随机）。
	var stackIndices [32]int
	var indices []int
	if count <= len(stackIndices) {
		indices = stackIndices[:0]
	} else {
		indices = make([]int, 0, count)
	}
	for index := range c.blockEntities {
		indices = append(indices, index)
	}
	if len(indices) <= len(stackIndices) {
		sortInts(indices)
	} else {
		slices.Sort(indices)
	}
	for _, index := range indices {
		entity := c.blockEntities[index]
		x := index & 0xF
		z := (index >> 4) & 0xF
		y := (index >> 8) + WorldMinY
		dst = append(dst, byte((x<<4)|z))
		dst = protocol.AppendInt16(dst, int16(y))
		dst = protocol.AppendVarInt(dst, entity.TypeID)
		// NBT 负载：槽位内容不通过区块发送，改由打开容器时的
		// Container Set Content 下发；告示牌/刷怪笼需要初始 NBT 才能显示。
		dst = appendBlockEntityNBT(dst, entity)
	}
	return dst
}

// sortInts 对整数切片排序（小规模插入排序，避免引入 sort 依赖）。
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		value := values[i]
		j := i - 1
		for j >= 0 && values[j] > value {
			values[j+1] = values[j]
			j--
		}
		values[j+1] = value
	}
}

// appendBlockEntityNBT 把客户端需要的初始方块实体 NBT 追加到 dst。
// 普通容器仍发送空 compound；刷怪笼/告示牌/蜂箱发送原版字段名。
func appendBlockEntityNBT(dst []byte, entity BlockEntity) []byte {
	hasSign := entity.FrontText != [4]string{} || entity.BackText != [4]string{} ||
		entity.SignFrontFiltered != [4]string{} || entity.SignBackFiltered != [4]string{}
	hasProfile := entity.ProfileName != "" || entity.ProfileUUID != ([16]byte{}) || len(entity.ProfileProperties) > 0
	if entity.SpawnerEntity == "" && !hasSign && len(entity.Bees) == 0 && !hasProfile {
		// 1.20.2+ 网络 NBT 的根 TAG_Compound 没有名字：类型字节后直接是
		// 子标签；空复合体因此是 0x0A 0x00（不是含空名的 0x0A 0x00 0x00）。
		return append(dst, 0x0A, 0x00)
	}
	// 网络 NBT 根 TAG_Compound 匿名：0x0A 后直接跟子标签，不能写名字长度。
	dst = append(dst, 0x0A)
	if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
		dst = appendNBTString(dst, "id", name)
	}
	if entity.SpawnerEntity != "" {
		dst = append(dst, 0x0A)
		dst = appendNBTName(dst, "SpawnData")
		dst = append(dst, 0x0A)
		dst = appendNBTName(dst, "entity")
		dst = appendNBTString(dst, "id", entity.SpawnerEntity)
		dst = append(dst, 0x00) // entity end
		dst = append(dst, 0x00) // SpawnData end
		dst = appendNBTInt(dst, "Delay", entity.SpawnerDelay)
		dst = appendNBTInt(dst, "MinSpawnDelay", entity.SpawnerMinDelay)
		dst = appendNBTInt(dst, "MaxSpawnDelay", entity.SpawnerMaxDelay)
	}
	if hasSign {
		frontColor, backColor := entity.SignFrontColor, entity.SignBackColor
		if !entity.HasSignStyle {
			frontColor, backColor = 15, 15
		}
		dst = appendSignText(dst, "front_text", entity.FrontText, entity.SignFrontFiltered, frontColor, entity.SignFrontGlowing)
		dst = appendSignText(dst, "back_text", entity.BackText, entity.SignBackFiltered, backColor, entity.SignBackGlowing)
	}
	if len(entity.Bees) > 0 {
		dst = appendBeeList(dst, entity.Bees)
	}
	if hasProfile {
		dst = appendProfileNBT(dst, entity)
	}
	dst = append(dst, 0x00) // root end
	return dst
}

// appendBeeList 写 BeehiveBlockEntity 的 bees 列表：
// TAG_List<Compound> { entity_data: { id: "minecraft:bee" },
//
//	ticks_in_hive, min_ticks_in_hive }。
func appendBeeList(dst []byte, bees []BeeEntry) []byte {
	dst = append(dst, 0x09) // TAG_List
	dst = appendNBTName(dst, "bees")
	dst = append(dst, 0x0A) // 元素类型 TAG_Compound
	dst = binary.BigEndian.AppendUint32(dst, uint32(len(bees)))
	for _, bee := range bees {
		// 列表已声明元素类型为 TAG_Compound；每个元素直接写 compound 负载。
		dst = append(dst, 0x0A) // entity_data 字段类型 TAG_Compound
		dst = appendNBTName(dst, "entity_data")
		// 这里不能再写 0x0A：entity_data 的 compound 负载直接以 id 子标签开始。
		dst = appendNBTString(dst, "id", "minecraft:bee")
		dst = append(dst, 0x00) // entity_data 结束
		dst = appendNBTInt(dst, "ticks_in_hive", bee.TicksInHive)
		dst = appendNBTInt(dst, "min_ticks_in_hive", bee.MinTicksInHive)
		dst = append(dst, 0x00) // 蜜蜂条目结束
	}
	return dst
}

// appendProfileNBT 写入玩家头方块实体的 profile compound
// （name / id int array / properties list）。
func appendProfileNBT(dst []byte, entity BlockEntity) []byte {
	dst = append(dst, 0x0A)
	dst = appendNBTName(dst, "profile")
	if entity.ProfileName != "" {
		dst = appendNBTString(dst, "name", entity.ProfileName)
	}
	if entity.ProfileUUID != ([16]byte{}) {
		dst = append(dst, 0x0B)
		dst = appendNBTName(dst, "id")
		dst = binary.BigEndian.AppendUint32(dst, 4)
		dst = append(dst, entity.ProfileUUID[:]...)
	}
	if len(entity.ProfileProperties) > 0 {
		dst = append(dst, 0x09)
		dst = appendNBTName(dst, "properties")
		dst = append(dst, 0x0A)
		dst = binary.BigEndian.AppendUint32(dst, uint32(len(entity.ProfileProperties)))
		for _, property := range entity.ProfileProperties {
			dst = appendNBTString(dst, "name", property.Name)
			dst = appendNBTString(dst, "value", property.Value)
			if property.Signature != "" {
				dst = appendNBTString(dst, "signature", property.Signature)
			}
			dst = append(dst, 0x00)
		}
	}
	return append(dst, 0x00)
}

var signColorNames = [16]string{
	"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
	"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
}

const (
	signTextJSONPrefix = `{"text":"`
	signTextJSONSuffix = `"}`
)

func isPlainJSONASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < 0x20 || b >= 0x80 || b == '"' || b == '\\' || b == '<' || b == '>' || b == '&' {
			return false
		}
	}
	return true
}

func appendSignJSONTextPayload(dst []byte, line string) []byte {
	const overhead = len(signTextJSONPrefix) + len(signTextJSONSuffix)
	if len(line)+overhead <= math.MaxUint16 && isPlainJSONASCII(line) {
		n := len(line) + overhead
		dst = binary.BigEndian.AppendUint16(dst, uint16(n))
		dst = append(dst, signTextJSONPrefix...)
		dst = append(dst, line...)
		return append(dst, signTextJSONSuffix...)
	}
	component, _ := json.Marshal(struct {
		Text string `json:"text"`
	}{Text: line})
	return appendNBTStringPayload(dst, string(component))
}

func appendSignTextLines(dst []byte, field string, values [4]string) []byte {
	dst = append(dst, 0x09) // TAG_List
	dst = appendNBTName(dst, field)
	dst = append(dst, 0x08) // TAG_String element
	dst = binary.BigEndian.AppendUint32(dst, 4)
	for _, line := range values {
		dst = appendSignJSONTextPayload(dst, line)
	}
	return dst
}

func appendSignText(dst []byte, name string, lines, filtered [4]string, color uint8, glowing bool) []byte {
	dst = append(dst, 0x0A)
	dst = appendNBTName(dst, name)
	dst = appendSignTextLines(dst, "messages", lines)
	if filtered != ([4]string{}) {
		dst = appendSignTextLines(dst, "filtered_messages", filtered)
	}
	colorName := "black"
	if int(color) < len(signColorNames) {
		colorName = signColorNames[color]
	}
	dst = append(dst, 0x08)
	dst = appendNBTName(dst, "color")
	dst = appendNBTStringPayload(dst, colorName)
	dst = append(dst, 0x01)
	dst = appendNBTName(dst, "has_glowing_text")
	if glowing {
		dst = append(dst, 1)
	} else {
		dst = append(dst, 0)
	}
	dst = append(dst, 0x00) // front/back_text end
	return dst
}

func truncateNBTString(value string) string {
	if len(value) <= math.MaxUint16 {
		return value
	}
	end := math.MaxUint16
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

func appendNBTName(dst []byte, name string) []byte {
	name = truncateNBTString(name)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(name)))
	return append(dst, name...)
}

func appendNBTString(dst []byte, name, value string) []byte {
	dst = append(dst, 0x08)
	dst = appendNBTName(dst, name)
	return appendNBTStringPayload(dst, value)
}

func appendNBTStringPayload(dst []byte, value string) []byte {
	value = truncateNBTString(value)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(value)))
	return append(dst, value...)
}

func appendNBTInt(dst []byte, name string, value int32) []byte {
	dst = append(dst, 0x03)
	dst = appendNBTName(dst, name)
	return binary.BigEndian.AppendUint32(dst, uint32(value))
}
