//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"container/list"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	mathbits "math/bits"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// regionFileCache 是打开的区域文件句柄缓存（磁盘缓存）：读路径反复
// open/close 同一区域文件的系统调用开销可省；句柄按 LRU 有界。
//
// 缓存项使用引用计数：读者持有期间即使发生 LRU 淘汰、写入替换或
// ReleaseRegionHandles，也不会关闭正在 ReadAt/复制的文件；最后一个引用
// 归还时才真正 Close，避免旧实现依赖 GC 回收 fd 造成的句柄堆积。
type regionFileCache struct {
	mu      sync.Mutex
	entries map[string]*list.Element
	order   *list.List // 前端最新
}

type regionFileEntry struct {
	path    string
	file    *os.File
	refs    int
	retired bool // 已从缓存移除，等待最后一个引用释放
}

// regionCacheMax 是缓存的区域文件句柄上限（每个句柄占一个 fd）。
const regionCacheMax = 32

var regionCache = &regionFileCache{
	entries: make(map[string]*list.Element),
	order:   list.New(),
}

// openRegion 获取区域文件句柄并增加引用；调用方必须调用 entry.release()。
func openRegion(path string) (*regionFileEntry, error) {
	regionCache.mu.Lock()
	defer regionCache.mu.Unlock()
	if elem, ok := regionCache.entries[path]; ok {
		regionCache.order.MoveToFront(elem)
		entry := elem.Value.(*regionFileEntry)
		entry.refs++
		return entry, nil
	}
	file, err := openReadNoFollow(path)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		return nil, fmt.Errorf("拒绝打开非普通区域文件 %s", path)
	}
	entry := &regionFileEntry{path: path, file: file, refs: 1}
	regionCache.entries[path] = regionCache.order.PushFront(entry)
	if regionCache.order.Len() > regionCacheMax {
		oldest := regionCache.order.Back()
		retire := oldest.Value.(*regionFileEntry)
		regionCache.order.Remove(oldest)
		delete(regionCache.entries, retire.path)
		retire.retired = true
		if retire.refs == 0 {
			_ = retire.file.Close()
		}
	}
	return entry, nil
}

// release 归还一次引用；缓存项已淘汰/替换时关闭最后一个引用。
func (e *regionFileEntry) release() {
	regionCache.mu.Lock()
	defer regionCache.mu.Unlock()
	if e.refs > 0 {
		e.refs--
	}
	if e.refs == 0 && e.retired {
		_ = e.file.Close()
	}
}

// dropRegion 丢弃缓存的句柄（写入重命名后调用）；正在读取的引用会保持
// 旧文件打开，直到 release。
func dropRegion(path string) {
	regionCache.mu.Lock()
	defer regionCache.mu.Unlock()
	if elem, ok := regionCache.entries[path]; ok {
		entry := elem.Value.(*regionFileEntry)
		regionCache.order.Remove(elem)
		delete(regionCache.entries, path)
		entry.retired = true
		if entry.refs == 0 {
			_ = entry.file.Close()
		}
	}
}

// ReleaseRegionHandles 清空全部缓存句柄（服务器空闲时释放 fd）；
// 活跃引用在 release 时关闭，避免关闭正在使用的文件。
func ReleaseRegionHandles() {
	regionCache.mu.Lock()
	defer regionCache.mu.Unlock()
	for elem := regionCache.order.Front(); elem != nil; elem = elem.Next() {
		entry := elem.Value.(*regionFileEntry)
		entry.retired = true
		if entry.refs == 0 {
			_ = entry.file.Close()
		}
	}
	regionCache.entries = make(map[string]*list.Element)
	regionCache.order.Init()
}

// ReleaseRegionHandlesUnder 释放指定目录下的区域文件句柄；服务器关闭某个
// 维度时调用，避免 Windows 上临时/旧世界目录因缓存句柄无法删除。仍在读取
// 的引用会保持文件打开，直到 release。
func ReleaseRegionHandlesUnder(dir string) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return
	}
	absDir = filepath.Clean(absDir)
	regionCache.mu.Lock()
	defer regionCache.mu.Unlock()
	for elem := regionCache.order.Front(); elem != nil; {
		next := elem.Next()
		entry := elem.Value.(*regionFileEntry)
		absPath, pathErr := filepath.Abs(entry.path)
		if pathErr == nil {
			absPath = filepath.Clean(absPath)
			if absPath == absDir || strings.HasPrefix(absPath, absDir+string(filepath.Separator)) {
				regionCache.order.Remove(elem)
				delete(regionCache.entries, entry.path)
				entry.retired = true
				if entry.refs == 0 {
					_ = entry.file.Close()
				}
			}
		}
		elem = next
	}
}

// 存储布局与 Minecraft 的区域文件一致：每个区域文件覆盖 32×32 个区块，
// 文件头为 1024 个位置表项（4 字节：3 字节偏移扇区 + 1 字节长度扇区）
// 与 1024 个时间戳（4 字节，Unix 秒），随后是 4KB 对齐的区块数据。
//
// 区块负载为 gmcs 自有格式（不是原版 NBT，不能与原版互读）：
//
//	magic "GMCS" (4B) | version u16 | x i32 | z i32 | 24 × section
//	section: flags u8（bit0 = 含方块数据）| biome u16 |（可选）方块状态
//	(version 13+) 方块状态使用调色板 + 位流：
//	  bits u8（0 = 单值，1/2/4/8 = 调色板索引，16 = 直接状态）
//	  bits == 0：state uvarint
//	  bits <= 8：paletteCount uvarint | paletteCount × state uvarint |
//	             ceil(4096×bits/64) × u64（小端位流，条目连续）
//	  bits == 16：ceil(4096×16/64) × u64（直接状态位流）
//	(version 1–12) 方块状态为 4096 × u16 大端（旧格式，读取兼容）
//	(version 4+) 16 × u16 群系网格（4×4 列分辨率，索引见 biomeCellIndex）
//	(version 2+) blockEntityCount varint | 每项: index uvarint | type varint
//	  | slotCount varint | slotCount × (itemID varint, count varint[, potionID varint]
//	    [, damage varint, repairCost varint, nameLen varint + name]）
//	  | (version 3+) burnRemaining | burnTotal | cookProgress | cookTotal（均为 varint）
//	  | (version 5+) brewTime | brewFuel（均为 varint）
//
// version 1 的负载不含方块实体（读取时视为空），version 2 起追加；
// version 5 起槽位携带药水 ID、方块实体携带酿造台进度；
// version 6 起槽位携带耐久损耗、铁砧累积惩罚与自定义名称；
// version 7 起槽位携带附魔列表；
// version 8 起槽位携带纹饰图案与材质名；
// version 9 起携带漏斗传送冷却，version 10 起携带末地折跃门目标，
// version 11 起携带刷怪笼/告示牌/战利品表，version 12 起携带 LootTable，
// version 14 追加光照数组（flags u8 | 有光照时 skyLen varint + sky | blockLen varint + block；
// 数组为全部 section 的 nibble 数据，长度固定 24×2048 字节）；
// version 15 起槽位追加原始数据组件列表（数量 + 数量 × (id varint, len uvarint, 负载)）；
// version 16 起方块实体追加讲台页码（uvarint）；
// version 17 起方块实体追加蜂箱蜜蜂列表（数量 + 每只 ticks/min_ticks）；
// version 18 起方块实体追加装饰罐四个图案物品 ID；
// version 19 起方块实体追加营火 4 个食物槽的烹饪进度与总时长（各 4 × uvarint）；
// version 20 起追加雕纹书架的最后交互槽位（uvarint，0 表示从未交互）；
// version 21 起方块实体追加试炼刷怪笼/宝库运行时状态，v22 追加命令方块，
// v23 追加玩家头 profile，v24 追加告示牌样式，v25 追加 filtered_messages：
//
//	试炼刷怪笼：flags uvarint（bit0 Starting / bit1 Active / bit2 Ominous /
//	  bit3 OminousReward）| cooldown | rewardTicks | ejectTicks（各 uvarint）|
//	  mobCount uvarint + mobCount × 实体 ID（uvarint，已排序）；
//	宝库：flags uvarint（bit0 Ominous）| unlockTicks uvarint | 开启者 UUID 16B |
//	  rewardedCount uvarint + rewardedCount × 玩家 UUID 16B（已排序）。
//
// 头部、坐标、群系与旧版方块状态为大端；v13 位流按 little-endian u64 存储。
// 负载使用 zlib 压缩（区域文件压缩类型 2）。
const (
	// maxConcurrentRegionSaves 限制一次批量保存中并行重写区域文件的数量：
	// 不同区域文件互不共享数据，并行可掩盖 fsync/磁盘延迟；上限避免
	// 一次 Flush 产生无界 goroutine 与过多页缓存压力。
	maxConcurrentRegionSaves = 4
	regionShift              = 5
	regionSize               = 1 << regionShift // 32 个区块
	sectorSize               = 4096
	headerSectors            = 2
	// chunkVersion 是当前存储负载版本：v13 使用调色板/位流的 section 方块
	// 编码（减小磁盘体积）；v11 追加刷怪笼/告示牌 NBT，v10 追加折跃门，
	// v4 追加 4×4 群系网格（section 内的 biome 字段仅作兼容保留），
	// v5 追加槽位药水 ID 与酿造台进度，v6 追加槽位耐久/铁砧惩罚/自定义名称，
	// v7 追加槽位附魔列表，v8 追加槽位纹饰图案/材质名，v9 追加漏斗传送冷却，
	// v10 追加末地折跃门目标，v14 追加以 nibble 数组保存的天空光/方块光，
	// v15 追加槽位原始数据组件，v16 追加讲台页码，v17 追加蜂箱蜜蜂，v18 追加装饰罐图案，
	// v19 追加营火 4 槽烹饪进度/总时长，v20 追加雕纹书架最后交互槽位，
	// v21 追加试炼刷怪笼/宝库运行时状态，v22 追加命令方块，v23 追加玩家头 profile，
	// v24 追加告示牌颜色/发光/蜡封样式，v25 追加告示牌 filtered_messages。
	chunkVersion = 25
	// maxChunkPayload 是解压后区块负载的大小上限（防压缩炸弹）。
	maxChunkPayload = 1 << 20
	// maxStoredNameLength 是容器槽位自定义名称的存储长度上限（协议字符串上限）。
	maxStoredNameLength = 0xFFFF
	// maxStoredEnchantments 是容器槽位附魔数量的存储上限（附魔总量不超过
	// 注册表条目数，这里留出充足余量以防损坏数据造成超大分配）。
	maxStoredEnchantments = 128
	// maxStoredTrialSpawnerMobs 是试炼刷怪笼持久化生物 ID 数量的存储上限
	// （运行时单次激活最多 4 只，留出余量以防损坏数据造成超大分配）。
	maxStoredTrialSpawnerMobs = 64
	// maxStoredVaultRewarded 是宝库已领取玩家 UUID 数量的存储上限。
	maxStoredVaultRewarded = 4096
)

// regionSlot 返回区块在区域文件中的槽位（0..1023）。
// 负坐标通过按位与自动取模到 [0, 32)。
func regionSlot(x, z int) int {
	return (x & (regionSize - 1)) + (z&(regionSize-1))*regionSize
}

// regionFilePath 构造区域文件路径，避免热路径上的 fmt.Sprintf 与 filepath.Join 额外分配。
func regionFilePath(dir string, rx, rz int) string {
	if dir == "" {
		var buf [64]byte
		b := append(buf[:0], 'r', '.')
		b = strconv.AppendInt(b, int64(rx), 10)
		b = append(b, '.')
		b = strconv.AppendInt(b, int64(rz), 10)
		b = append(b, ".mca"...)
		return string(b)
	}
	var buf [256]byte
	// 最长文件名部分 r.-2147483648.-2147483648.mca + sep ≈ 30 字节。
	if len(dir)+32 <= len(buf) {
		b := append(buf[:0], dir...)
		if !os.IsPathSeparator(dir[len(dir)-1]) {
			b = append(b, filepath.Separator)
		}
		b = append(b, 'r', '.')
		b = strconv.AppendInt(b, int64(rx), 10)
		b = append(b, '.')
		b = strconv.AppendInt(b, int64(rz), 10)
		b = append(b, ".mca"...)
		return string(b)
	}
	b := make([]byte, 0, len(dir)+32)
	b = append(b, dir...)
	if !os.IsPathSeparator(dir[len(dir)-1]) {
		b = append(b, filepath.Separator)
	}
	b = append(b, 'r', '.')
	b = strconv.AppendInt(b, int64(rx), 10)
	b = append(b, '.')
	b = strconv.AppendInt(b, int64(rz), 10)
	b = append(b, ".mca"...)
	return string(b)
}

// regionPath 返回区块所在区域文件的路径。
// 算术右移对负数即向下取整除法，负坐标区域文件名为 r.-1.-1.mca 形式。
func regionPath(dir string, x, z int) string {
	return regionFilePath(dir, x>>regionShift, z>>regionShift)
}

// loadChunkPayload 读取单个区块的负载（已解压）；区块不存在时返回 (nil, nil)。
// dst 是解压缓冲（复用容量），返回的负载可能与其共享底层数组。
// 只读取目标槽位，不加载同一区域文件的其余区块——避免加载单个区块时
// 对大区域文件产生“整区解压”的内存峰值。
func loadChunkPayload(dir string, x, z int, dst []byte) ([]byte, error) {
	path := regionPath(dir, x, z)
	lock := regionLock(path)
	// 崩溃后遗留的日志必须先重放。快速路径只做一次 stat；正常读取不会
	// 与保存并发（保存持有同一分片的写锁）。
	if regionHasJournal(path) {
		lock.Lock()
		err := recoverRegion(path)
		lock.Unlock()
		if err != nil {
			return nil, err
		}
	}
	lock.RLock()
	defer lock.RUnlock()
	handle, err := openRegion(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer handle.release()
	file := handle.file

	slot := regionSlot(x, z)
	var location [4]byte
	if _, err := file.ReadAt(location[:], int64(slot)*4); err != nil {
		return nil, fmt.Errorf("区域文件 %s 读取位置表失败：%w", path, err)
	}
	locationEntry := binary.BigEndian.Uint32(location[:])
	if locationEntry == 0 {
		return nil, nil
	}
	sectorOffset := int64(locationEntry >> 8)
	sectors := int64(locationEntry & 0xFF)
	if sectorOffset < headerSectors || sectors == 0 {
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 的位置表项无效", path, slot)
	}
	offset := sectorOffset * sectorSize

	var header [5]byte
	if _, err := file.ReadAt(header[:], offset); err != nil {
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 读取负载头失败：%w", path, slot, err)
	}
	length := int64(binary.BigEndian.Uint32(header[:4]))
	if length < 2 || length > sectors*sectorSize-4 || length-1 > maxChunkPayload {
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 的负载长度 %d 越界", path, slot, length)
	}
	if header[4] != 2 {
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 使用了不支持的压缩类型 %d", path, slot, header[4])
	}
	compressedPtr := chunkCompressedBufferPool.Get().(*[]byte)
	compressedLen := int(length - 1)
	if cap(*compressedPtr) < compressedLen {
		*compressedPtr = make([]byte, compressedLen)
	}
	compressed := (*compressedPtr)[:compressedLen]
	if _, err := file.ReadAt(compressed, offset+5); err != nil {
		*compressedPtr = compressed[:0]
		chunkCompressedBufferPool.Put(compressedPtr)
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 读取负载失败：%w", path, slot, err)
	}
	payload, err := zlibDecompressInto(compressed, dst, maxChunkPayload)
	if cap(compressed) <= maxChunkPayload {
		*compressedPtr = compressed[:0]
		chunkCompressedBufferPool.Put(compressedPtr)
	}
	if err != nil {
		return nil, fmt.Errorf("区域文件 %s 槽位 %d 解压失败：%w", path, slot, err)
	}
	return payload, nil
}

// maxRegionSectors 是区域位置表中 24 位扇区偏移的上限。
const maxRegionSectors = 1 << 24

// scanRegionUsed 返回头部引用的扇区位图、最大已用扇区，并校验旧头部
// 不指向文件范围之外。位图多留一个槽位便于追加分配。
func scanRegionUsed(header []byte, fileSize int64) ([]bool, uint32, error) {
	return scanRegionUsedInto(header, fileSize, nil)
}

func scanRegionUsedInto(header []byte, fileSize int64, dst []bool) ([]bool, uint32, error) {
	if len(header) != regionHeaderSize {
		return nil, 0, fmt.Errorf("区域头部长度 %d 无效", len(header))
	}
	if fileSize < 0 {
		return nil, 0, fmt.Errorf("区域文件大小 %d 无效", fileSize)
	}
	fileSectors64 := fileSize / sectorSize
	if fileSize%sectorSize != 0 {
		fileSectors64++
	}
	if fileSectors64 > maxRegionSectors {
		return nil, 0, fmt.Errorf("区域文件扇区数 %d 过大", fileSectors64)
	}
	fileSectors := uint32(fileSectors64)
	if fileSize > 0 && fileSize < int64(regionHeaderSize) {
		return nil, 0, fmt.Errorf("区域文件长度 %d 小于头部", fileSize)
	}
	size := int(fileSectors)
	if size < headerSectors {
		size = headerSectors
	}
	var used []bool
	if cap(dst) >= size+1 {
		used = dst[:size+1]
		clear(used)
	} else {
		used = make([]bool, size+1)
	}
	maxUsed := uint32(headerSectors)
	for slot := 0; slot < regionSize*regionSize; slot++ {
		entry := binary.BigEndian.Uint32(header[slot*4:])
		if entry == 0 {
			continue
		}
		offset := entry >> 8
		count := entry & 0xFF
		if count == 0 || offset < headerSectors {
			return nil, 0, fmt.Errorf("区域槽位 %d 的位置表项无效", slot)
		}
		end := offset + count
		if end > fileSectors || end > maxRegionSectors {
			return nil, 0, fmt.Errorf("区域槽位 %d 超出文件范围", slot)
		}
		if int(end) >= len(used) {
			used = append(used, make([]bool, int(end)-len(used)+1)...)
		}
		for sector := offset; sector < end; sector++ {
			used[sector] = true
		}
		if end > maxUsed {
			maxUsed = end
		}
	}
	return used, maxUsed, nil
}

// findFreeSectors 在 used 中寻找第一个连续 count 个空闲扇区；找不到返回 -1。
func findFreeSectors(used []bool, count int) int {
	return findFreeSectorsFrom(used, headerSectors, count)
}

func findFreeSectorsFrom(used []bool, startFrom, count int) int {
	if startFrom < headerSectors {
		startFrom = headerSectors
	}
	for start := startFrom; start+count <= len(used); {
		hit := -1
		for i := 0; i < count; i++ {
			if used[start+i] {
				hit = i
				break
			}
		}
		if hit < 0 {
			return start
		}
		start += hit + 1
	}
	return -1
}

var (
	regionHeaderPool = sync.Pool{
		New: func() any { return new([regionHeaderSize]byte) },
	}
	regionSectorBufPool = sync.Pool{
		New: func() any {
			b := make([]byte, 0, 16*1024)
			return &b
		},
	}
)

type regionSlotPayload struct {
	slot    int
	payload []byte
}

func sortRegionSlots(slots []regionSlotPayload) {
	if len(slots) <= 1 {
		return
	}
	if len(slots) <= 32 {
		for i := 1; i < len(slots); i++ {
			cur := slots[i]
			j := i - 1
			for j >= 0 && slots[j].slot > cur.slot {
				slots[j+1] = slots[j]
				j--
			}
			slots[j+1] = cur
		}
		return
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i].slot < slots[j].slot })
}

// openRegionForSave 获取旧区域文件句柄用于读取头部：若缓存中已有则复用引用，
// 否则直接 os.Open，避免为随后会被 dropRegion 淘汰的句柄分配缓存节点。
func openRegionForSave(path string) (*os.File, *regionFileEntry, error) {
	regionCache.mu.Lock()
	if elem, ok := regionCache.entries[path]; ok {
		entry := elem.Value.(*regionFileEntry)
		entry.refs++
		regionCache.mu.Unlock()
		return entry.file, entry, nil
	}
	regionCache.mu.Unlock()
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, nil, nil
}

// saveRegion 以 copy-on-write + sidecar 日志增量更新区域文件：
// 新负载写入旧头部未引用的扇区，提交头部后旧扇区自然变成空闲区，
// 后续保存可复用；文件末尾的空闲扇区在提交后 truncate 回收。
func saveRegion(path string, payloads map[int][]byte) error {
	if len(payloads) == 0 {
		lock := regionLock(path)
		lock.Lock()
		defer lock.Unlock()
		return recoverRegion(path)
	}
	var slotsStack [32]regionSlotPayload
	slots := slotsStack[:0]
	if len(payloads) > len(slotsStack) {
		slots = make([]regionSlotPayload, 0, len(payloads))
	}
	for slot, payload := range payloads {
		slots = append(slots, regionSlotPayload{slot: slot, payload: payload})
	}
	return saveRegionSlots(path, slots)
}

func saveRegionSlots(path string, slots []regionSlotPayload) error {
	lock := regionLock(path)
	lock.Lock()
	defer lock.Unlock()
	journal := regionJournalPath(path)
	if err := recoverRegionAt(path, journal); err != nil {
		return err
	}
	if len(slots) == 0 {
		return nil
	}

	oldFile, oldEntry, err := openRegionForSave(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	headerPtr := regionHeaderPool.Get().(*[regionHeaderSize]byte)
	defer regionHeaderPool.Put(headerPtr)
	var (
		fileSize int64
		header   = headerPtr[:]
	)
	if oldFile != nil {
		if oldEntry != nil {
			defer oldEntry.release()
		} else {
			defer oldFile.Close()
		}
		fileSize, err = oldFile.Seek(0, io.SeekEnd)
		if err != nil {
			return err
		}
		if fileSize < int64(regionHeaderSize) {
			return fmt.Errorf("区域文件 %s 长度 %d 小于头部", path, fileSize)
		}
		if _, err := oldFile.ReadAt(header, 0); err != nil {
			return fmt.Errorf("区域文件 %s 头部读取失败：%w", path, err)
		}
	} else {
		clear(header)
	}
	var usedStack [512]bool
	used, maxUsed, err := scanRegionUsedInto(header, fileSize, usedStack[:0])
	if err != nil {
		return fmt.Errorf("区域文件 %s: %w", path, err)
	}
	nextSector := uint32((fileSize + sectorSize - 1) / sectorSize)
	if nextSector < headerSectors {
		nextSector = headerSectors
	}

	totalWriteBytes := 0
	for i := range slots {
		slot := slots[i].slot
		if slot < 0 || slot >= regionSize*regionSize {
			return fmt.Errorf("区域 %s 槽位 %d 越界", path, slot)
		}
		stored := 5 + len(slots[i].payload)
		sectorCount := (stored + sectorSize - 1) / sectorSize
		if sectorCount == 0 || sectorCount > 255 {
			return fmt.Errorf("区域文件 %s 槽位 %d 的区块负载过大（压缩后 %d 字节）", path, slot, len(slots[i].payload))
		}
		totalWriteBytes += sectorCount * sectorSize
		if int64(totalWriteBytes) > maxRegionJournalSize {
			return fmt.Errorf("区域文件 %s 待写入数据过大（超过日志上限 %d 字节）", path, maxRegionJournalSize)
		}
	}
	sortRegionSlots(slots)

	sectorBufPtr := regionSectorBufPool.Get().(*[]byte)
	sectorBuf := *sectorBufPtr
	if cap(sectorBuf) < totalWriteBytes {
		sectorBuf = make([]byte, totalWriteBytes)
	} else {
		sectorBuf = sectorBuf[:totalWriteBytes]
	}
	defer func() {
		if cap(sectorBuf) <= maxChunkPayload {
			*sectorBufPtr = sectorBuf[:0]
			regionSectorBufPool.Put(sectorBufPtr)
		}
	}()

	now := uint32(time.Now().Unix())
	var writesStack [32]regionWrite
	var writes []regionWrite
	if len(slots) <= len(writesStack) {
		writes = writesStack[:0]
	} else {
		writes = make([]regionWrite, 0, len(slots))
	}
	var applyWritesStack [32]regionWrite
	var applyWrites []regionWrite
	if len(slots) <= len(applyWritesStack) {
		applyWrites = applyWritesStack[:0]
	} else {
		applyWrites = make([]regionWrite, 0, len(slots))
	}
	bufPos := 0
	applyRunStartOffset := int64(0)
	applyRunStartBuf := 0
	applyRunLen := 0
	firstFree := headerSectors
	for i := range slots {
		slot := slots[i].slot
		payload := slots[i].payload
		total := 1 + len(payload)
		stored := 4 + total
		sectorCount := (stored + sectorSize - 1) / sectorSize
		for firstFree < len(used) && used[firstFree] {
			firstFree++
		}
		start := findFreeSectorsFrom(used, firstFree, sectorCount)
		if start < 0 {
			start = int(nextSector)
			nextSector += uint32(sectorCount)
			if nextSector > maxRegionSectors {
				return fmt.Errorf("区域文件 %s 空间不足", path)
			}
			if start+sectorCount > len(used) {
				used = append(used, make([]bool, start+sectorCount-len(used))...)
			}
		}
		if start < headerSectors || start+sectorCount > maxRegionSectors {
			return fmt.Errorf("区域文件 %s 槽位 %d 的扇区分配无效", path, slot)
		}
		for j := 0; j < sectorCount; j++ {
			used[start+j] = true
		}
		end := uint32(start + sectorCount)
		if end > maxUsed {
			maxUsed = end
		}
		if end > nextSector {
			nextSector = end
		}
		nBytes := sectorCount * sectorSize
		data := sectorBuf[bufPos : bufPos+nBytes]
		fileOffset := int64(start) * sectorSize
		binary.BigEndian.PutUint32(data[:4], uint32(total))
		data[4] = 2 // zlib
		copy(data[5:], payload)
		clear(data[5+len(payload):])
		writes = append(writes, regionWrite{offset: fileOffset, data: data})
		if applyRunLen > 0 && applyRunStartOffset+int64(applyRunLen) == fileOffset {
			applyRunLen += nBytes
		} else {
			if applyRunLen > 0 {
				applyWrites = append(applyWrites, regionWrite{
					offset: applyRunStartOffset,
					data:   sectorBuf[applyRunStartBuf : applyRunStartBuf+applyRunLen],
				})
			}
			applyRunStartOffset = fileOffset
			applyRunStartBuf = bufPos
			applyRunLen = nBytes
		}
		bufPos += nBytes

		binary.BigEndian.PutUint32(header[slot*4:], uint32(start)<<8|uint32(sectorCount))
		binary.BigEndian.PutUint32(header[regionSize*regionSize*4+slot*4:], now)
	}
	if applyRunLen > 0 {
		applyWrites = append(applyWrites, regionWrite{
			offset: applyRunStartOffset,
			data:   sectorBuf[applyRunStartBuf : applyRunStartBuf+applyRunLen],
		})
	}
	finalSize := int64(maxUsed) * sectorSize
	if err := writeRegionJournalAt(path, journal, header, finalSize, writes); err != nil {
		return fmt.Errorf("写入区域日志 %s: %w", path, err)
	}
	if err := applyRegionJournal(path, header, finalSize, applyWrites); err != nil {
		// 保留日志，下一次读取/保存会重放。
		return fmt.Errorf("应用区域日志 %s: %w", path, err)
	}
	if err := os.Remove(journal); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("删除区域日志 %s: %w", path, err)
	}
	// 不在这里再同步目录：若删除目录项未持久化，崩溃后残留的日志重放
	// 与已提交的区域内容完全一致（幂等），比日志删除后目录项回滚更安全。
	dropRegion(path)
	return nil
}

// LoadChunk 从世界目录读取区块；区块不存在时返回 (nil, nil)。
func LoadChunk(dir string, x, z int) (*Chunk, error) {
	bufferPtr := chunkDecodeBufferPool.Get().(*[]byte)
	payload, err := loadChunkPayload(dir, x, z, (*bufferPtr)[:0])
	if err != nil {
		*bufferPtr = (*bufferPtr)[:0]
		chunkDecodeBufferPool.Put(bufferPtr)
		return nil, err
	}
	if payload == nil {
		*bufferPtr = (*bufferPtr)[:0]
		chunkDecodeBufferPool.Put(bufferPtr)
		return nil, nil
	}
	chunk, err := decodeChunkPayload(payload)
	// decodeChunkPayload 已把负载完整复制进区块结构；此时可以安全归还缓冲。
	if cap(payload) <= maxChunkPayload {
		*bufferPtr = payload[:0]
		chunkDecodeBufferPool.Put(bufferPtr)
	}
	if err != nil {
		return nil, fmt.Errorf("区块 (%d,%d)：%w", x, z, err)
	}
	if chunk.X != x || chunk.Z != z {
		return nil, fmt.Errorf("区块 (%d,%d) 的负载坐标不匹配（存有 %d,%d）", x, z, chunk.X, chunk.Z)
	}
	return chunk, nil
}

// SavePayloads 把区块负载写入磁盘：按区域文件分组，每个文件只做一次
// 读-改-写（原子替换）。payloads 必须是 zlib 压缩后的负载
// （encodeCompressedChunkPayload 的输出）；未更新的槽位按原始压缩数据复制。
func SavePayloads(dir string, payloads map[ChunkPos][]byte) error {
	if len(payloads) == 0 {
		return nil
	}
	if len(payloads) == 1 {
		for pos, payload := range payloads {
			single := [1]regionSlotPayload{{slot: regionSlot(pos.X, pos.Z), payload: payload}}
			return saveRegionSlots(regionFilePath(dir, pos.X>>regionShift, pos.Z>>regionShift), single[:])
		}
	}
	type regionCoord struct{ x, z int }
	var (
		firstRC    regionCoord
		hasFirst   bool
		slotsStack [32]regionSlotPayload
		singleList = slotsStack[:0]
		byCoord    map[regionCoord][]regionSlotPayload
	)
	for pos, payload := range payloads {
		rc := regionCoord{x: pos.X >> regionShift, z: pos.Z >> regionShift}
		item := regionSlotPayload{slot: regionSlot(pos.X, pos.Z), payload: payload}
		if byCoord == nil {
			if !hasFirst {
				firstRC = rc
				hasFirst = true
				singleList = append(singleList, item)
				continue
			}
			if rc == firstRC {
				singleList = append(singleList, item)
				continue
			}
			byCoord = make(map[regionCoord][]regionSlotPayload)
			byCoord[firstRC] = singleList
		}
		byCoord[rc] = append(byCoord[rc], item)
	}
	if byCoord == nil {
		return saveRegionSlots(regionFilePath(dir, firstRC.x, firstRC.z), singleList)
	}
	type regionJob struct {
		path  string
		slots []regionSlotPayload
	}
	jobList := make([]regionJob, 0, len(byCoord))
	for rc, slots := range byCoord {
		jobList = append(jobList, regionJob{
			path:  regionFilePath(dir, rc.x, rc.z),
			slots: slots,
		})
	}
	// 固定顺序便于诊断；并行只改变 I/O 调度，不改变每个区域的内容。
	sort.Slice(jobList, func(i, j int) bool { return jobList[i].path < jobList[j].path })
	if len(jobList) == 1 {
		return saveRegionSlots(jobList[0].path, jobList[0].slots)
	}
	workers := maxConcurrentRegionSaves
	if workers > len(jobList) {
		workers = len(jobList)
	}
	jobs := make(chan regionJob)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var firstErr error
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for job := range jobs {
				if err := saveRegionSlots(job.path, job.slots); err != nil {
					errMu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					errMu.Unlock()
				}
			}
		}()
	}
	for _, job := range jobList {
		jobs <- job
	}
	close(jobs)
	wg.Wait()
	return firstErr
}

// encodeChunkPayload 把区块编码为存储负载（未压缩）。
// 负载大小可精确计算，先一次分配再按偏移写入，避免 append 反复增长与拷贝。
func encodeChunkPayload(chunk *Chunk) []byte {
	return encodeChunkPayloadInto(chunk, nil)
}

func encodeChunkPayloadInto(chunk *Chunk, dst []byte) []byte {
	// 与运行时方块修改互斥（调用方可能持有 world.mu，但不会持有 chunk 锁）。
	chunk.mu.RLock()
	defer chunk.mu.RUnlock()

	size := 14 + SectionCount*3 + 16*2 // 32 字节群系网格
	var uniformMask uint32
	var uniformVals [SectionCount]uint16
	for i, s := range chunk.sections {
		if s != nil && !s.storage.allAir() {
			sz, val, isUniform := compactSectionSizeCheckedOpt(&s.storage, s.nonAir == 0 || s.nonAir == SectionVolume)
			size += sz
			if isUniform {
				uniformMask |= 1 << uint(i)
				uniformVals[i] = val
			}
		}
	}
	// 方块实体：数量前缀 + 每项 1 字节坐标 + type/槽位数的 varint 上限，
	// 每个槽位按 itemID/count 两个 varint 的上限（10 字节）估算，
	// 加上自定义名称与附魔列表的精确长度；
	// 熔炉进度 4 个 varint 上限 20 字节。
	size += 5
	// v14 光照数组：flags + 两段长度前缀 + 两段 nibble 数据。
	// 始终按最大长度预留：光照可能在“估算大小”与“写入”之间完成计算
	// （两者不能同时持有 lightMu），只预留 1 字节会导致写越界。
	size += 1 + 10 + 2*lightSectionsStored*lightSectionValues
	for _, entity := range chunk.blockEntities {
		size += 31 + len(entity.Items)*25
		size += uvarintSize(uint64(len(entity.SpawnerEntity))) + len(entity.SpawnerEntity) + 5*5
		size += uvarintSize(uint64(len(entity.LootTable))) + len(entity.LootTable)
		size += 5                                                                                           // 讲台页码（v16）
		size += uvarintSize(uint64(len(entity.Bees))) + len(entity.Bees)*10                                 // 蜜蜂列表（v17）
		size += 4 * 5                                                                                       // 装饰罐图案（v18）
		size += 8 * 5                                                                                       // 营火烹饪进度/总时长（v19，各 4 个 varint）
		size += 5                                                                                           // 雕纹书架最后交互槽位（v20）
		size += 21 + uvarintSize(uint64(len(entity.TrialSpawnerMobIDs))) + len(entity.TrialSpawnerMobIDs)*5 // 试炼刷怪笼运行时状态（v21）
		size += 27 + uvarintSize(uint64(len(entity.VaultRewarded))) + len(entity.VaultRewarded)*16          // 宝库运行时状态（v21）
		size += uvarintSize(uint64(len(entity.Command))) + len(entity.Command) + 12                         // 命令方块字段（v22）
		// 玩家头 profile（v23）
		size += uvarintSize(uint64(len(entity.ProfileName))) + len(entity.ProfileName)
		size += len(entity.ProfileUUID)
		size += uvarintSize(uint64(len(entity.ProfileProperties)))
		for _, property := range entity.ProfileProperties {
			size += uvarintSize(uint64(len(property.Name))) + len(property.Name)
			size += uvarintSize(uint64(len(property.Value))) + len(property.Value)
			size += uvarintSize(uint64(len(property.Signature))) + len(property.Signature)
		}
		size += 12 // 告示牌样式（v24）
		for _, line := range entity.FrontText {
			size += uvarintSize(uint64(len(line))) + len(line)
		}
		for _, line := range entity.BackText {
			size += uvarintSize(uint64(len(line))) + len(line)
		}
		for _, line := range entity.SignFrontFiltered {
			size += uvarintSize(uint64(len(line))) + len(line)
		}
		for _, line := range entity.SignBackFiltered {
			size += uvarintSize(uint64(len(line))) + len(line)
		}
		for _, slot := range entity.Items {
			size += uvarintSize(uint64(len(slot.CustomName))) + len(slot.CustomName)
			size += uvarintSize(uint64(len(slot.Enchantments))) + len(slot.Enchantments)*10
			size += uvarintSize(uint64(len(slot.TrimPattern))) + len(slot.TrimPattern)
			size += uvarintSize(uint64(len(slot.TrimMaterial))) + len(slot.TrimMaterial)
			size += uvarintSize(uint64(len(slot.Components)))
			for _, component := range slot.Components {
				size += 5 + uvarintSize(uint64(len(component.Data))) + len(component.Data)
			}
		}
	}
	var payload []byte
	if cap(dst) >= size {
		payload = dst[:size]
	} else {
		payload = make([]byte, size)
	}
	copy(payload, "GMCS")
	binary.BigEndian.PutUint16(payload[4:6], chunkVersion)
	binary.BigEndian.PutUint32(payload[6:10], uint32(int32(chunk.X)))
	binary.BigEndian.PutUint32(payload[10:14], uint32(int32(chunk.Z)))
	offset := 14
	for i, s := range chunk.sections {
		var flags byte
		if s != nil && !s.storage.allAir() {
			flags = 1
		}
		payload[offset] = flags
		// section 内的 biome 字段为 v1–v3 兼容保留（v4 读取方忽略）。
		binary.BigEndian.PutUint16(payload[offset+1:offset+3], chunk.biomes[biomeCellIndex(2, 2)])
		offset += 3
		if flags&1 != 0 {
			if uniformMask&(1<<uint(i)) != 0 {
				payload[offset] = 0
				offset += 1 + binary.PutUvarint(payload[offset+1:], uint64(uniformVals[i]))
			} else {
				offset = writeCompactSectionNonUniform(payload, offset, &s.storage)
			}
		}
	}
	// 群系网格（4×4 列分辨率）。
	for i := 0; i < 16; i++ {
		binary.BigEndian.PutUint16(payload[offset:offset+2], chunk.biomes[i])
		offset += 2
	}
	offset = writeBlockEntities(payload, offset, chunk)
	offset = writeChunkLight(payload, offset, chunk)
	return payload[:offset]
}

// writeBlockEntities 把方块实体写入 dst 的 offset 处，返回新偏移。
// 按索引排序输出，保证同一区块的负载可复现。
func writeBlockEntities(dst []byte, offset int, chunk *Chunk) int {
	offset += binary.PutUvarint(dst[offset:], uint64(len(chunk.blockEntities)))
	if len(chunk.blockEntities) == 0 {
		return offset
	}
	var indexStack [16]int
	indices := indexStack[:0]
	if len(chunk.blockEntities) > len(indexStack) {
		indices = make([]int, 0, len(chunk.blockEntities))
	}
	for index := range chunk.blockEntities {
		indices = append(indices, index)
	}
	sortInts(indices)
	for _, index := range indices {
		entity := chunk.blockEntities[index]
		// v3 起写完整索引（uvarint）：v2 的单字节写法丢失了 Y 高位，
		// 导致重新加载后按世界 Y 查询不到方块实体。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(index)))
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(int64(entity.TypeID))))
		// 槽位数量与内容（v5 起含药水 ID，v6 起含耐久/铁砧惩罚/名称）。
		offset += binary.PutUvarint(dst[offset:], uint64(len(entity.Items)))
		for _, slot := range entity.Items {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(slot.ItemID)))
			offset += binary.PutUvarint(dst[offset:], uint64(slot.Count))
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(slot.PotionID)))
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(slot.Damage)))
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(slot.RepairCost)))
			offset += binary.PutUvarint(dst[offset:], uint64(len(slot.CustomName)))
			offset += copy(dst[offset:], slot.CustomName)
			// 附魔列表（v7）：数量 + 数量 × (id, level)。
			offset += binary.PutUvarint(dst[offset:], uint64(len(slot.Enchantments)))
			for _, ench := range slot.Enchantments {
				offset += binary.PutUvarint(dst[offset:], uint64(uint32(ench.ID)))
				offset += binary.PutUvarint(dst[offset:], uint64(uint32(ench.Level)))
			}
			// 纹饰（v8）：图案与材质名（长度前缀变量）。
			offset += binary.PutUvarint(dst[offset:], uint64(len(slot.TrimPattern)))
			offset += copy(dst[offset:], slot.TrimPattern)
			offset += binary.PutUvarint(dst[offset:], uint64(len(slot.TrimMaterial)))
			offset += copy(dst[offset:], slot.TrimMaterial)
			// 原始数据组件（v15）。
			offset += binary.PutUvarint(dst[offset:], uint64(len(slot.Components)))
			for _, component := range slot.Components {
				offset += binary.PutUvarint(dst[offset:], uint64(uint32(component.ID)))
				offset += binary.PutUvarint(dst[offset:], uint64(len(component.Data)))
				offset += copy(dst[offset:], component.Data)
			}
		}
		// 熔炉类进度（非熔炉为 0，仍写出以保证格式统一）。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.BurnRemaining)))
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.BurnTotal)))
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.CookProgress)))
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.CookTotal)))
		// 酿造台进度（v5；非酿造台为 0，仍写出以保证格式统一）。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.BrewTime)))
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.BrewFuel)))
		// 漏斗传送冷却（v9；非漏斗为 0，仍写出以保证格式统一）。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.TransferCooldown)))
		// 末地折跃门目标（v10；非折跃门为 0）。
		gatewayFlags := uint64(0)
		if entity.GatewayExact {
			gatewayFlags = 1
		}
		offset += binary.PutUvarint(dst[offset:], gatewayFlags)
		for _, coordinate := range entity.GatewayExit {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(coordinate)))
		}
		// v11：刷怪笼与告示牌数据。
		offset += binary.PutUvarint(dst[offset:], uint64(len(entity.SpawnerEntity)))
		offset += copy(dst[offset:], entity.SpawnerEntity)
		for _, value := range [3]int32{entity.SpawnerDelay, entity.SpawnerMinDelay, entity.SpawnerMaxDelay} {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(value)))
		}
		for _, line := range entity.FrontText {
			offset += binary.PutUvarint(dst[offset:], uint64(len(line)))
			offset += copy(dst[offset:], line)
		}
		for _, line := range entity.BackText {
			offset += binary.PutUvarint(dst[offset:], uint64(len(line)))
			offset += copy(dst[offset:], line)
		}
		offset += binary.PutUvarint(dst[offset:], uint64(len(entity.LootTable)))
		offset += copy(dst[offset:], entity.LootTable)
		// 讲台页码（v16；非讲台为 0）。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.LecternPage)))
		// 蜂箱/蜂巢蜜蜂（v17）。
		offset += binary.PutUvarint(dst[offset:], uint64(len(entity.Bees)))
		for _, bee := range entity.Bees {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(bee.TicksInHive)))
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(bee.MinTicksInHive)))
		}
		// 装饰罐图案（v18）。
		for _, decoration := range entity.PotDecorations {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(decoration)))
		}
		// 营火 4 槽烹饪进度与总时长（v19；非营火为 0，仍写出以保证格式统一）。
		for _, value := range entity.CampfireCookProgress {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(value)))
		}
		for _, value := range entity.CampfireCookTotal {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(value)))
		}
		// 雕纹书架最后交互槽位（v20；非雕纹书架为 0）。
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.ChiseledBookshelfLastSlot)))
		// 试炼刷怪笼运行时状态（v21）。
		trialFlags := uint64(0)
		if entity.TrialSpawnerStarting {
			trialFlags |= 1
		}
		if entity.TrialSpawnerActive {
			trialFlags |= 2
		}
		if entity.TrialSpawnerOminous {
			trialFlags |= 4
		}
		if entity.TrialSpawnerOminousReward {
			trialFlags |= 8
		}
		offset += binary.PutUvarint(dst[offset:], trialFlags)
		for _, value := range [3]int32{entity.TrialSpawnerCooldown, entity.TrialSpawnerRewardTicks, entity.TrialSpawnerEjectTicks} {
			offset += binary.PutUvarint(dst[offset:], uint64(uint32(value)))
		}
		if len(entity.TrialSpawnerMobIDs) <= 1 {
			offset += binary.PutUvarint(dst[offset:], uint64(len(entity.TrialSpawnerMobIDs)))
			for _, id := range entity.TrialSpawnerMobIDs {
				offset += binary.PutUvarint(dst[offset:], uint64(uint32(id)))
			}
		} else {
			sorted := true
			for i := 1; i < len(entity.TrialSpawnerMobIDs); i++ {
				if entity.TrialSpawnerMobIDs[i] < entity.TrialSpawnerMobIDs[i-1] {
					sorted = false
					break
				}
			}
			mobIDs := entity.TrialSpawnerMobIDs
			if !sorted {
				mobIDs = append([]int32(nil), entity.TrialSpawnerMobIDs...)
				sort.Slice(mobIDs, func(i, j int) bool { return mobIDs[i] < mobIDs[j] })
			}
			offset += binary.PutUvarint(dst[offset:], uint64(len(mobIDs)))
			for _, id := range mobIDs {
				offset += binary.PutUvarint(dst[offset:], uint64(uint32(id)))
			}
		}
		// 宝库运行时状态（v21）。
		vaultFlags := uint64(0)
		if entity.VaultOminous {
			vaultFlags = 1
		}
		offset += binary.PutUvarint(dst[offset:], vaultFlags)
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.VaultUnlockTicks)))
		offset += copy(dst[offset:], entity.VaultPlayerUUID[:])
		if len(entity.VaultRewarded) <= 1 {
			offset += binary.PutUvarint(dst[offset:], uint64(len(entity.VaultRewarded)))
			for _, id := range entity.VaultRewarded {
				offset += copy(dst[offset:], id[:])
			}
		} else {
			lessUUID := func(a, b [16]byte) bool {
				for k := 0; k < len(a); k++ {
					if a[k] != b[k] {
						return a[k] < b[k]
					}
				}
				return false
			}
			sorted := true
			for i := 1; i < len(entity.VaultRewarded); i++ {
				if lessUUID(entity.VaultRewarded[i], entity.VaultRewarded[i-1]) {
					sorted = false
					break
				}
			}
			rewarded := entity.VaultRewarded
			if !sorted {
				rewarded = append([][16]byte(nil), entity.VaultRewarded...)
				sort.Slice(rewarded, func(i, j int) bool { return lessUUID(rewarded[i], rewarded[j]) })
			}
			offset += binary.PutUvarint(dst[offset:], uint64(len(rewarded)))
			for _, id := range rewarded {
				offset += copy(dst[offset:], id[:])
			}
		}
		// 命令方块字段（v22）。
		offset += binary.PutUvarint(dst[offset:], uint64(len(entity.Command)))
		offset += copy(dst[offset:], entity.Command)
		offset += binary.PutUvarint(dst[offset:], uint64(uint32(entity.SuccessCount)))
		commandFlags := uint64(0)
		if entity.TrackOutput {
			commandFlags |= 1
		}
		if entity.CommandBlockPowered {
			commandFlags |= 2
		}
		if entity.CommandBlockAuto {
			commandFlags |= 4
		}
		offset += binary.PutUvarint(dst[offset:], commandFlags)
		// 玩家头 profile（v23）。
		if chunkVersion >= 23 {
			offset += binary.PutUvarint(dst[offset:], uint64(len(entity.ProfileName)))
			offset += copy(dst[offset:], entity.ProfileName)
			offset += copy(dst[offset:], entity.ProfileUUID[:])
			offset += binary.PutUvarint(dst[offset:], uint64(len(entity.ProfileProperties)))
			for _, property := range entity.ProfileProperties {
				for _, text := range [3]string{property.Name, property.Value, property.Signature} {
					offset += binary.PutUvarint(dst[offset:], uint64(len(text)))
					offset += copy(dst[offset:], text)
				}
			}
		}
		// 告示牌样式（v24）：flags(bit0 hasStyle/bit1 frontGlow/bit2 backGlow/bit3 waxed)
		// + frontColor + backColor。
		if chunkVersion >= 24 {
			flags := uint64(0)
			if entity.HasSignStyle {
				flags |= 1
			}
			if entity.SignFrontGlowing {
				flags |= 2
			}
			if entity.SignBackGlowing {
				flags |= 4
			}
			if entity.SignWaxed {
				flags |= 8
			}
			offset += binary.PutUvarint(dst[offset:], flags)
			offset += binary.PutUvarint(dst[offset:], uint64(entity.SignFrontColor))
			offset += binary.PutUvarint(dst[offset:], uint64(entity.SignBackColor))
		}
		// 告示牌 filtered_messages（v25）：前后各 4 行。
		if chunkVersion >= 25 {
			for _, lines := range [2][4]string{entity.SignFrontFiltered, entity.SignBackFiltered} {
				for _, line := range lines {
					offset += binary.PutUvarint(dst[offset:], uint64(len(line)))
					offset += copy(dst[offset:], line)
				}
			}
		}
	}
	return offset
}

// uvarintSize 返回 v 的 uvarint 编码长度。仅用于精确分配负载缓冲。
func uvarintSize(v uint64) int {
	n := 1
	for v >= 0x80 {
		v >>= 7
		n++
	}
	return n
}

// compactSectionSize 返回 v13 调色板/位流 section 的编码大小。
func compactSectionSize(st *sectionStorage) int {
	sz, _, _ := compactSectionSizeChecked(st)
	return sz
}

func compactSectionSizeChecked(st *sectionStorage) (int, uint16, bool) {
	return compactSectionSizeCheckedOpt(st, true)
}

func compactSectionSizeCheckedOpt(st *sectionStorage, mayBeUniform bool) (int, uint16, bool) {
	if st.bits == 0 {
		return 1 + uvarintSize(uint64(st.uniform)), st.uniform, true
	}
	if mayBeUniform {
		if state, uniform := st.uniformState(); uniform {
			return 1 + uvarintSize(uint64(state)), state, true
		}
	}
	if st.bits == 16 {
		return 1 + SectionVolume*2, 0, false
	}
	size := 1 + uvarintSize(uint64(len(st.palette)))
	for _, state := range st.palette {
		size += uvarintSize(uint64(state))
	}
	return size + SectionVolume*int(st.bits)/8, 0, false
}

// writeCompactSection 把 v13 格式的 section 方块数据写入 dst 的 offset 处，
// 返回新偏移。小端 uint64 位流与运行时 sectionStorage 的布局一致，
// 因此常见路径可直接复制 data，无需逐方块重新打包。
func writeCompactSection(dst []byte, offset int, st *sectionStorage) int {
	if st.bits == 0 {
		dst[offset] = 0
		return offset + 1 + binary.PutUvarint(dst[offset+1:], uint64(st.uniform))
	}
	if state, uniform := st.uniformState(); uniform {
		dst[offset] = 0
		return offset + 1 + binary.PutUvarint(dst[offset+1:], uint64(state))
	}
	return writeCompactSectionNonUniform(dst, offset, st)
}

func writeCompactSectionNonUniform(dst []byte, offset int, st *sectionStorage) int {
	if st.bits == 16 {
		dst[offset] = 16
		offset++
		out := dst[offset : offset+len(st.data)*8]
		for i, word := range st.data {
			binary.LittleEndian.PutUint64(out[i*8:], word)
		}
		return offset + len(st.data)*8
	}
	dst[offset] = st.bits
	offset++
	offset += binary.PutUvarint(dst[offset:], uint64(len(st.palette)))
	for _, state := range st.palette {
		offset += binary.PutUvarint(dst[offset:], uint64(state))
	}
	words := SectionVolume * int(st.bits) / 64
	out := dst[offset : offset+words*8]
	for i, word := range st.data[:words] {
		binary.LittleEndian.PutUint64(out[i*8:], word)
	}
	return offset + words*8
}

// readStoredName 读取一个长度前缀的存储字符串（uvarint 长度 + 字节），
// 返回读到的字符串与新偏移；长度越界或截断时返回错误。
func readStoredName(payload []byte, offset int, what string) (string, int, error) {
	if offset < 0 || offset > len(payload) {
		return "", 0, fmt.Errorf("%s 偏移越界", what)
	}
	length, size := binary.Uvarint(payload[offset:])
	if size <= 0 {
		return "", 0, fmt.Errorf("%s 长度无效", what)
	}
	offset += size
	if length > maxStoredNameLength || uint64(len(payload)-offset) < length {
		return "", 0, fmt.Errorf("%s 越界", what)
	}
	return string(payload[offset : offset+int(length)]), offset + int(length), nil
}

// decodeChunkPayload 解析存储负载（版本 1 与 2）。
func decodeChunkPayload(payload []byte) (*Chunk, error) {
	if len(payload) < 14 || string(payload[:4]) != "GMCS" {
		return nil, fmt.Errorf("区块负载头无效")
	}
	version := binary.BigEndian.Uint16(payload[4:6])
	if version < 1 || version > chunkVersion {
		return nil, fmt.Errorf("不支持的区块负载版本 %d", version)
	}
	chunkX := int(int32(binary.BigEndian.Uint32(payload[6:10])))
	chunkZ := int(int32(binary.BigEndian.Uint32(payload[10:14])))
	chunk := NewChunk(chunkX, chunkZ)

	offset := 14
	for index := range chunk.sections {
		if offset+3 > len(payload) {
			return nil, fmt.Errorf("区块负载截断于 section %d", index)
		}
		flags := payload[offset]
		offset += 3
		if flags&1 == 0 {
			continue
		}
		var err error
		if version >= 13 {
			offset, err = decodeCompactSection(payload, offset, chunk, index)
		} else {
			offset, err = decodeLegacySection(payload, offset, chunk, index)
		}
		if err != nil {
			return nil, err
		}
	}
	if version >= 4 {
		if offset+32 > len(payload) {
			return nil, fmt.Errorf("区块负载截断于群系网格")
		}
		for i := 0; i < 16; i++ {
			chunk.biomes[i] = binary.BigEndian.Uint16(payload[offset : offset+2])
			offset += 2
		}
	}
	// v1–v3 负载没有群系网格：旧生成器只产出平原，保持 NewChunk 默认值即可。
	if version >= 2 {
		var err error
		offset, err = decodeBlockEntities(payload, offset, chunk, version)
		if err != nil {
			return nil, err
		}
	}
	if version >= 14 {
		var err error
		offset, err = decodeChunkLight(payload, offset, chunk)
		if err != nil {
			return nil, err
		}
	}
	if offset != len(payload) {
		return nil, fmt.Errorf("区块负载尾部有 %d 字节多余数据", len(payload)-offset)
	}
	return chunk, nil
}

// decodeLegacySection 解析 v1–v12 的 4096 × u16 方块状态。
func decodeLegacySection(payload []byte, offset int, chunk *Chunk, index int) (int, error) {
	need := SectionVolume * 2
	if offset+need > len(payload) {
		return 0, fmt.Errorf("区块负载截断于 section %d 的方块数据", index)
	}
	s := &section{}
	// 顺序解码为紧凑存储：全空气保持零值；其余方块走增量维护。
	src := payload[offset : offset+need]
	for i := 0; i < SectionVolume; i++ {
		state := binary.BigEndian.Uint16(src[2*i:])
		if state != AirBlock {
			s.setBlock(i, state)
		}
	}
	if !s.storage.allAir() {
		chunk.sections[index] = s
	}
	return offset + need, nil
}

// decodeCompactSection 解析 v13 调色板/位流 section。
func decodeCompactSection(payload []byte, offset int, chunk *Chunk, index int) (int, error) {
	if offset >= len(payload) {
		return 0, fmt.Errorf("区块负载截断于 section %d 的位宽", index)
	}
	bits := payload[offset]
	offset++
	if bits != 0 && bits != 1 && bits != 2 && bits != 4 && bits != 8 && bits != 16 {
		return 0, fmt.Errorf("section %d 的位宽 %d 无效", index, bits)
	}
	st := sectionStorage{bits: bits}
	if bits == 0 {
		state, size := binary.Uvarint(payload[offset:])
		if size <= 0 || state > 0xFFFF {
			return 0, fmt.Errorf("section %d 的单值状态无效", index)
		}
		offset += size
		st.uniform = uint16(state)
	} else {
		if bits != 16 {
			count, size := binary.Uvarint(payload[offset:])
			if size <= 0 || count == 0 || count > uint64(1)<<bits {
				return 0, fmt.Errorf("section %d 的调色板数量 %d 无效", index, count)
			}
			offset += size
			st.palette = make([]uint16, count)
			for i := range st.palette {
				state, size := binary.Uvarint(payload[offset:])
				if size <= 0 || state > 0xFFFF {
					return 0, fmt.Errorf("section %d 的调色板条目无效", index)
				}
				offset += size
				st.palette[i] = uint16(state)
			}
		}
		words := SectionVolume * int(bits) / 64
		if offset+words*8 > len(payload) {
			return 0, fmt.Errorf("区块负载截断于 section %d 的位流", index)
		}
		st.data = make([]uint64, words)
		src := payload[offset : offset+words*8]
		for i := range st.data {
			st.data[i] = binary.LittleEndian.Uint64(src[i*8:])
		}
		offset += words * 8
	}

	var nonAir uint16
	switch bits {
	case 0:
		if st.uniform != AirBlock {
			nonAir = SectionVolume
		}
	case 16:
		for _, w := range st.data {
			if uint16(w) != AirBlock {
				nonAir++
			}
			if uint16(w>>16) != AirBlock {
				nonAir++
			}
			if uint16(w>>32) != AirBlock {
				nonAir++
			}
			if uint16(w>>48) != AirBlock {
				nonAir++
			}
		}
	default:
		paletteLen := uint64(len(st.palette))
		var nonAirLut [256]uint16
		for i, state := range st.palette {
			if state != AirBlock {
				nonAirLut[i] = 1
			}
		}
		perWord := 64 / int(bits)
		mask := (uint64(1) << bits) - 1
		checkBounds := paletteLen < (uint64(1) << bits)
		if checkBounds {
			for _, w := range st.data {
				for j := 0; j < perWord; j++ {
					idx := w & mask
					if idx >= paletteLen {
						return 0, fmt.Errorf("section %d 的调色板索引越界", index)
					}
					nonAir += nonAirLut[idx]
					w >>= bits
				}
			}
		} else {
			switch bits {
			case 1:
				if nonAirLut[0] == 0 && nonAirLut[1] == 0 {
					nonAir = 0
				} else if nonAirLut[0] == 1 && nonAirLut[1] == 1 {
					nonAir = SectionVolume
				} else if nonAirLut[0] == 0 {
					for _, w := range st.data {
						nonAir += uint16(mathbits.OnesCount64(w))
					}
				} else {
					for _, w := range st.data {
						nonAir += uint16(mathbits.OnesCount64(^w))
					}
				}
			case 2:
				for _, w := range st.data {
					for j := 0; j < 32; j++ {
						nonAir += nonAirLut[w&3]
						w >>= 2
					}
				}
			case 4:
				for _, w := range st.data {
					for j := 0; j < 16; j++ {
						nonAir += nonAirLut[w&0xF]
						w >>= 4
					}
				}
			case 8:
				for _, w := range st.data {
					for j := 0; j < 8; j++ {
						nonAir += nonAirLut[w&0xFF]
						w >>= 8
					}
				}
			}
		}
	}
	if nonAir > 0 {
		chunk.sections[index] = &section{storage: st, nonAir: nonAir}
	}
	return offset, nil
}
