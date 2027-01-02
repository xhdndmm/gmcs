//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
)

// decodeBlockEntities 解析版本 2+ 负载中的方块实体部分
// （v3 起含熔炉进度，v5 起槽位含药水 ID 且含酿造台进度，
// v6 起槽位含耐久/铁砧惩罚/名称，v7 起槽位含附魔列表，
// v8 起槽位含纹饰图案/材质名，v9 起含漏斗传送冷却，
// v10 起含末地折跃门 ExitPortal/exact）。
func decodeBlockEntities(payload []byte, offset int, chunk *Chunk, version uint16) (int, error) {
	if offset < 0 || offset >= len(payload) {
		return 0, fmt.Errorf("方块实体数据截断")
	}
	count, size := binary.Uvarint(payload[offset:])
	if size <= 0 {
		return 0, fmt.Errorf("方块实体数量前缀无效")
	}
	offset += size
	if count > uint64(len(payload)-offset)/3 {
		return 0, fmt.Errorf("方块实体数量 %d 越界", count)
	}
	for i := uint64(0); i < count; i++ {
		if offset >= len(payload) {
			return 0, fmt.Errorf("方块实体数据截断")
		}
		var index int
		if version >= 3 {
			// v3：完整索引（含 Y 高位）。
			value, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("方块实体索引无效")
			}
			offset += size
			if value >= uint64(WorldHeight<<8) {
				return 0, fmt.Errorf("方块实体索引 %d 越界", value)
			}
			index = int(value)
		} else {
			// v2：单字节 packed XZ（历史格式，Y 高位丢失）。
			index = int(payload[offset])
			offset++
		}
		typeID, size := binary.Uvarint(payload[offset:])
		if size <= 0 {
			return 0, fmt.Errorf("方块实体类型无效")
		}
		offset += size
		slotCount, size := binary.Uvarint(payload[offset:])
		if size <= 0 {
			return 0, fmt.Errorf("方块实体槽位数量无效")
		}
		offset += size
		if slotCount > SectionVolume {
			return 0, fmt.Errorf("方块实体槽位数量 %d 越界", slotCount)
		}
		if slotCount > uint64((len(payload)-offset)/2) {
			return 0, fmt.Errorf("方块实体槽位数量 %d 超过剩余字节上限", slotCount)
		}
		entity := BlockEntity{TypeID: int32(typeID)}
		if slotCount > 0 {
			initCap := int(slotCount)
			if initCap > 64 {
				initCap = 64
			}
			entity.Items = make([]ContainerItem, 0, initCap)
			for slot := uint64(0); slot < slotCount; slot++ {
				itemID, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("容器槽位物品 ID 无效")
				}
				offset += size
				itemCount, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("容器槽位数量无效")
				}
				offset += size
				potionID := uint64(0)
				if version >= 5 {
					potionID, size = binary.Uvarint(payload[offset:])
					if size <= 0 {
						return 0, fmt.Errorf("容器槽位药水 ID 无效")
					}
					offset += size
				}
				damage, repairCost := uint64(0), uint64(0)
				customName := ""
				if version >= 6 {
					if damage, size = binary.Uvarint(payload[offset:]); size <= 0 {
						return 0, fmt.Errorf("容器槽位耐久无效")
					}
					offset += size
					if repairCost, size = binary.Uvarint(payload[offset:]); size <= 0 {
						return 0, fmt.Errorf("容器槽位铁砧惩罚无效")
					}
					offset += size
					nameLen, nameSize := binary.Uvarint(payload[offset:])
					if nameSize <= 0 {
						return 0, fmt.Errorf("容器槽位名称长度无效")
					}
					offset += nameSize
					if nameLen > maxStoredNameLength || uint64(len(payload)-offset) < nameLen {
						return 0, fmt.Errorf("容器槽位名称越界")
					}
					if nameLen > 0 {
						customName = string(payload[offset : offset+int(nameLen)])
					}
					offset += int(nameLen)
				}
				var enchantments []EnchantedItem
				if version >= 7 {
					enchCount, enchSize := binary.Uvarint(payload[offset:])
					if enchSize <= 0 {
						return 0, fmt.Errorf("容器槽位附魔数量无效")
					}
					offset += enchSize
					if enchCount > maxStoredEnchantments {
						return 0, fmt.Errorf("容器槽位附魔数量 %d 越界", enchCount)
					}
					if enchCount > 0 {
						enchantments = make([]EnchantedItem, 0, enchCount)
					}
					for j := uint64(0); j < enchCount; j++ {
						enchID, idSize := binary.Uvarint(payload[offset:])
						if idSize <= 0 {
							return 0, fmt.Errorf("容器槽位附魔 ID 无效")
						}
						offset += idSize
						enchLevel, levelSize := binary.Uvarint(payload[offset:])
						if levelSize <= 0 {
							return 0, fmt.Errorf("容器槽位附魔等级无效")
						}
						offset += levelSize
						enchantments = append(enchantments, EnchantedItem{ID: int32(enchID), Level: int32(enchLevel)})
					}
				}
				trimPattern, trimMaterial := "", ""
				if version >= 8 {
					var err error
					if trimPattern, offset, err = readStoredName(payload, offset, "容器槽位纹饰图案"); err != nil {
						return 0, err
					}
					if trimMaterial, offset, err = readStoredName(payload, offset, "容器槽位纹饰材质"); err != nil {
						return 0, err
					}
				}
				var components []StoredComponent
				if version >= 15 {
					count, countSize := binary.Uvarint(payload[offset:])
					if countSize <= 0 {
						return 0, fmt.Errorf("容器槽位组件数量无效")
					}
					offset += countSize
					if count > 64 {
						return 0, fmt.Errorf("容器槽位组件数量 %d 越界", count)
					}
					if count > 0 {
						components = make([]StoredComponent, 0, count)
					}
					for j := uint64(0); j < count; j++ {
						componentID, idSize := binary.Uvarint(payload[offset:])
						if idSize <= 0 {
							return 0, fmt.Errorf("容器槽位组件 ID 无效")
						}
						offset += idSize
						length, lengthSize := binary.Uvarint(payload[offset:])
						if lengthSize <= 0 {
							return 0, fmt.Errorf("容器槽位组件长度无效")
						}
						offset += lengthSize
						if length > maxChunkPayload || uint64(len(payload)-offset) < length {
							return 0, fmt.Errorf("容器槽位组件负载越界")
						}
						var data []byte
						if length > 0 {
							data = make([]byte, int(length))
							copy(data, payload[offset:offset+int(length)])
						}
						offset += int(length)
						components = append(components, StoredComponent{ID: int32(componentID), Data: data})
					}
				}
				entity.Items = append(entity.Items, ContainerItem{
					ItemID: int32(itemID), Count: int32(itemCount), PotionID: int32(potionID),
					Damage: int32(damage), RepairCost: int32(repairCost), CustomName: customName,
					Enchantments: enchantments,
					TrimPattern:  trimPattern, TrimMaterial: trimMaterial,
					Components: components,
				})
			}
		}
		if version >= 3 {
			var values [4]int32
			for i := range values {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("熔炉进度字段无效")
				}
				offset += size
				values[i] = int32(uint32(value))
			}
			entity.BurnRemaining, entity.BurnTotal = values[0], values[1]
			entity.CookProgress, entity.CookTotal = values[2], values[3]
		}
		if version >= 5 {
			var values [2]int32
			for i := range values {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("酿造台进度字段无效")
				}
				offset += size
				values[i] = int32(uint32(value))
			}
			entity.BrewTime, entity.BrewFuel = values[0], values[1]
		}
		if version >= 9 {
			value, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("漏斗传送冷却字段无效")
			}
			offset += size
			entity.TransferCooldown = int32(uint32(value))
		}
		if version >= 10 {
			flags, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("折跃门标记字段无效")
			}
			offset += size
			entity.GatewayExact = flags&1 != 0
			for i := range entity.GatewayExit {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("折跃门目标字段无效")
				}
				offset += size
				entity.GatewayExit[i] = int(int32(uint32(value)))
			}
		}
		if version >= 11 {
			var err error
			if entity.SpawnerEntity, offset, err = readStoredName(payload, offset, "刷怪笼实体"); err != nil {
				return 0, err
			}
			value, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("刷怪笼延迟字段无效")
			}
			offset += size
			entity.SpawnerDelay = int32(uint32(value))
			value, size = binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("刷怪笼延迟字段无效")
			}
			offset += size
			entity.SpawnerMinDelay = int32(uint32(value))
			value, size = binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("刷怪笼延迟字段无效")
			}
			offset += size
			entity.SpawnerMaxDelay = int32(uint32(value))
			for index := range entity.FrontText {
				if entity.FrontText[index], offset, err = readStoredName(payload, offset, "告示牌正面文本"); err != nil {
					return 0, err
				}
			}
			for index := range entity.BackText {
				if entity.BackText[index], offset, err = readStoredName(payload, offset, "告示牌背面文本"); err != nil {
					return 0, err
				}
			}
			if entity.LootTable, offset, err = readStoredName(payload, offset, "战利品表"); err != nil {
				return 0, err
			}
		}
		if version >= 16 {
			value, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("讲台页码字段无效")
			}
			offset += size
			entity.LecternPage = int32(uint32(value))
		}
		if version >= 17 {
			count, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("蜜蜂数量字段无效")
			}
			offset += size
			if count > 64 {
				return 0, fmt.Errorf("蜜蜂数量 %d 越界", count)
			}
			if count > 0 {
				entity.Bees = make([]BeeEntry, count)
			}
			for index := range entity.Bees {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("蜜蜂 ticks_in_hive 字段无效")
				}
				offset += size
				entity.Bees[index].TicksInHive = int32(uint32(value))
				value, size = binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("蜜蜂 min_ticks_in_hive 字段无效")
				}
				offset += size
				entity.Bees[index].MinTicksInHive = int32(uint32(value))
			}
		}
		if version >= 18 {
			for index := range entity.PotDecorations {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("装饰罐图案字段无效")
				}
				offset += size
				entity.PotDecorations[index] = int32(uint32(value))
			}
		}
		if version >= 19 {
			for index := range entity.CampfireCookProgress {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("营火烹饪进度字段无效")
				}
				offset += size
				entity.CampfireCookProgress[index] = int32(uint32(value))
			}
			for index := range entity.CampfireCookTotal {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("营火烹饪总时长字段无效")
				}
				offset += size
				entity.CampfireCookTotal[index] = int32(uint32(value))
			}
			if version >= 20 {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("雕纹书架最后交互槽位字段无效")
				}
				offset += size
				entity.ChiseledBookshelfLastSlot = int32(uint32(value))
			}
		}
		if version >= 21 {
			flags, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("试炼刷怪笼标记字段无效")
			}
			offset += size
			entity.TrialSpawnerStarting = flags&1 != 0
			entity.TrialSpawnerActive = flags&2 != 0
			entity.TrialSpawnerOminous = flags&4 != 0
			entity.TrialSpawnerOminousReward = flags&8 != 0
			value, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("试炼刷怪笼计时字段无效")
			}
			offset += size
			entity.TrialSpawnerCooldown = int32(uint32(value))
			value, size = binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("试炼刷怪笼计时字段无效")
			}
			offset += size
			entity.TrialSpawnerRewardTicks = int32(uint32(value))
			value, size = binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("试炼刷怪笼计时字段无效")
			}
			offset += size
			entity.TrialSpawnerEjectTicks = int32(uint32(value))
			count, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("试炼刷怪笼生物数量字段无效")
			}
			offset += size
			if count > maxStoredTrialSpawnerMobs {
				return 0, fmt.Errorf("试炼刷怪笼生物数量 %d 越界", count)
			}
			if count > 0 {
				entity.TrialSpawnerMobIDs = make([]int32, count)
			}
			for index := range entity.TrialSpawnerMobIDs {
				value, size := binary.Uvarint(payload[offset:])
				if size <= 0 {
					return 0, fmt.Errorf("试炼刷怪笼生物 ID 字段无效")
				}
				offset += size
				entity.TrialSpawnerMobIDs[index] = int32(uint32(value))
			}
			vaultFlags, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("宝库标记字段无效")
			}
			offset += size
			entity.VaultOminous = vaultFlags&1 != 0
			value, size = binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("宝库解锁倒计时字段无效")
			}
			offset += size
			entity.VaultUnlockTicks = int32(uint32(value))
			if offset+len(entity.VaultPlayerUUID) > len(payload) {
				return 0, fmt.Errorf("宝库开启者 UUID 越界")
			}
			copy(entity.VaultPlayerUUID[:], payload[offset:offset+len(entity.VaultPlayerUUID)])
			offset += len(entity.VaultPlayerUUID)
			rewardedCount, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("宝库已领取玩家数量字段无效")
			}
			offset += size
			if rewardedCount > maxStoredVaultRewarded {
				return 0, fmt.Errorf("宝库已领取玩家数量 %d 越界", rewardedCount)
			}
			if rewardedCount > 0 {
				entity.VaultRewarded = make([][16]byte, rewardedCount)
			}
			for index := range entity.VaultRewarded {
				if offset+16 > len(payload) {
					return 0, fmt.Errorf("宝库已领取玩家 UUID 越界")
				}
				copy(entity.VaultRewarded[index][:], payload[offset:offset+16])
				offset += 16
			}
		}
		if version >= 22 {
			const maxStoredCommandLength = 32767
			commandLength, size := binary.Uvarint(payload[offset:])
			if size <= 0 || commandLength > maxStoredCommandLength || commandLength > uint64(len(payload)-offset-size) {
				return 0, fmt.Errorf("命令方块 Command 字段无效")
			}
			offset += size
			entity.Command = string(payload[offset : offset+int(commandLength)])
			offset += int(commandLength)
			success, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("命令方块 SuccessCount 字段无效")
			}
			offset += size
			entity.SuccessCount = int32(uint32(success))
			flags, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("命令方块标志字段无效")
			}
			offset += size
			entity.TrackOutput = flags&1 != 0
			entity.CommandBlockPowered = flags&2 != 0
			entity.CommandBlockAuto = flags&4 != 0
		}
		if version >= 23 {
			nameLength, size := binary.Uvarint(payload[offset:])
			if size <= 0 || nameLength > uint64(maxStoredNameLength) || offset+size+int(nameLength) > len(payload) {
				return 0, fmt.Errorf("玩家头 profile 名称字段无效")
			}
			offset += size
			entity.ProfileName = string(payload[offset : offset+int(nameLength)])
			offset += int(nameLength)
			if offset+16 > len(payload) {
				return 0, fmt.Errorf("玩家头 profile UUID 越界")
			}
			copy(entity.ProfileUUID[:], payload[offset:offset+16])
			offset += 16
			propertyCount, size := binary.Uvarint(payload[offset:])
			if size <= 0 || propertyCount > 16 {
				return 0, fmt.Errorf("玩家头 profile 属性数量无效")
			}
			offset += size
			if propertyCount > 0 {
				entity.ProfileProperties = make([]BlockEntityProfileProperty, propertyCount)
			}
			for index := range entity.ProfileProperties {
				var texts [3]string
				for field := range texts {
					length, size := binary.Uvarint(payload[offset:])
					if size <= 0 || length > uint64(maxStoredNameLength) || offset+size+int(length) > len(payload) {
						return 0, fmt.Errorf("玩家头 profile 属性字段无效")
					}
					offset += size
					texts[field] = string(payload[offset : offset+int(length)])
					offset += int(length)
				}
				entity.ProfileProperties[index] = BlockEntityProfileProperty{Name: texts[0], Value: texts[1], Signature: texts[2]}
			}
		}
		if version >= 24 {
			flags, size := binary.Uvarint(payload[offset:])
			if size <= 0 {
				return 0, fmt.Errorf("告示牌样式标志无效")
			}
			offset += size
			frontColor, size := binary.Uvarint(payload[offset:])
			if size <= 0 || frontColor > 15 {
				return 0, fmt.Errorf("告示牌正面颜色无效")
			}
			offset += size
			backColor, size := binary.Uvarint(payload[offset:])
			if size <= 0 || backColor > 15 {
				return 0, fmt.Errorf("告示牌背面颜色无效")
			}
			offset += size
			entity.HasSignStyle = flags&1 != 0
			entity.SignFrontGlowing = flags&2 != 0
			entity.SignBackGlowing = flags&4 != 0
			entity.SignWaxed = flags&8 != 0
			entity.SignFrontColor = uint8(frontColor)
			entity.SignBackColor = uint8(backColor)
		}
		if version >= 25 {
			var err error
			for index := range entity.SignFrontFiltered {
				if entity.SignFrontFiltered[index], offset, err = readStoredName(payload, offset, "告示牌正面过滤文本"); err != nil {
					return 0, err
				}
			}
			for index := range entity.SignBackFiltered {
				if entity.SignBackFiltered[index], offset, err = readStoredName(payload, offset, "告示牌背面过滤文本"); err != nil {
					return 0, err
				}
			}
		}
		if chunk.blockEntities == nil {
			initCap := int(count)
			if initCap > 64 {
				initCap = 64
			}
			chunk.blockEntities = make(map[int]BlockEntity, initCap)
		}
		if !entity.Empty() {
			chunk.blockEntities[index] = entity
		}
	}
	chunk.blockEntityCount.Store(int32(len(chunk.blockEntities)))
	return offset, nil
}

// 存储压缩使用独立对象池：Flush/UnloadFar 会连续压缩大量区块，
// 每次新建 zlib.Writer（窗口 + 哈希表，数百 KB）会造成显著的分配与 GC 压力。
var (
	storageBufferPool = sync.Pool{New: func() any { return new(bytes.Buffer) }}
	storageWriterPool = sync.Pool{New: func() any { return zlib.NewWriter(io.Discard) }}
)

var chunkEncodeBufferPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, 128<<10)
		return &buf
	},
}

// encodeCompressedChunkPayload 把区块编码为 zlib 压缩的存储负载。
func encodeCompressedChunkPayload(chunk *Chunk) ([]byte, error) {
	bufPtr := chunkEncodeBufferPool.Get().(*[]byte)
	payload := encodeChunkPayloadInto(chunk, (*bufPtr)[:0])
	compressed, err := zlibCompress(payload)
	if cap(payload) <= maxChunkPayload {
		*bufPtr = payload[:0]
		chunkEncodeBufferPool.Put(bufPtr)
	}
	return compressed, err
}

// zlibCompress 压缩数据；复用 zlib.Writer 与缓冲区，
// 返回的切片与池中缓冲不共享底层数组。
func zlibCompress(data []byte) ([]byte, error) {
	buffer := storageBufferPool.Get().(*bytes.Buffer)
	buffer.Reset()
	if buffer.Cap() == 0 && len(data) > 0 {
		grow := len(data) >> 2
		if grow < 4096 {
			grow = 4096
		}
		buffer.Grow(grow)
	}
	writer := storageWriterPool.Get().(*zlib.Writer)
	writer.Reset(buffer)
	_, err := writer.Write(data)
	if err == nil {
		err = writer.Close()
	}
	storageWriterPool.Put(writer)
	var compressed []byte
	if err == nil {
		compressed = append([]byte(nil), buffer.Bytes()...)
	}
	// 防御性处理：不让对象池长期保留超大缓冲。
	if buffer.Cap() > maxChunkPayload {
		buffer = new(bytes.Buffer)
	}
	storageBufferPool.Put(buffer)
	return compressed, err
}

// chunkDecodeBufferPool 复用区块负载的解压缓冲。一个区块负载通常几十 KiB
// 到数 MiB；300 人跑图时每 tick 都会加载若干区块，逐次 make 会明显增加
// GC 压力（alloc_space profile 中 io.ReadAll 曾占 9%）。
var chunkCompressedBufferPool = sync.Pool{
	New: func() any {
		buffer := make([]byte, 0, 64<<10)
		return &buffer
	},
}

var chunkDecodeBufferPool = sync.Pool{
	New: func() any {
		buffer := make([]byte, 0, 128<<10)
		return &buffer
	},
}

type pooledZlibReader struct {
	br bytes.Reader
	zr io.ReadCloser
}

var storageZlibReaderPool sync.Pool

// zlibDecompressInto 解压数据到 dst（复用其容量）；limit 限制解压后的大小
// （防压缩炸弹）。返回的切片可能复用 dst 的底层数组。
func zlibDecompressInto(data []byte, dst []byte, limit int) ([]byte, error) {
	if limit <= 0 {
		return nil, fmt.Errorf("解压大小上限无效：%d", limit)
	}
	var pr *pooledZlibReader
	if v := storageZlibReaderPool.Get(); v != nil {
		pr = v.(*pooledZlibReader)
		pr.br.Reset(data)
		if err := pr.zr.(zlib.Resetter).Reset(&pr.br, nil); err != nil {
			pr.br.Reset(nil)
			storageZlibReaderPool.Put(pr)
			return nil, err
		}
	} else {
		pr = &pooledZlibReader{}
		pr.br.Reset(data)
		zr, err := zlib.NewReader(&pr.br)
		if err != nil {
			return nil, err
		}
		pr.zr = zr
	}
	reader := pr.zr
	// 解压读取器关闭失败不影响已读取的数据；归还前清空底层切片引用避免滞留。
	defer func() {
		_ = pr.zr.Close()
		pr.br.Reset(nil)
		storageZlibReaderPool.Put(pr)
	}()
	for {
		if len(dst) == cap(dst) {
			if cap(dst) > limit {
				return nil, fmt.Errorf("解压后的区块负载超过大小上限 %d", limit)
			}
			capacity := cap(dst) * 2
			if capacity <= 0 {
				capacity = 64 << 10
			}
			if maxCap := limit; maxCap < 1<<30 && capacity > maxCap+1 {
				capacity = maxCap + 1
			} else if capacity > maxCap {
				capacity = maxCap
			}
			if capacity <= len(dst) {
				return nil, fmt.Errorf("解压后的区块负载超过大小上限 %d", limit)
			}
			grown := make([]byte, len(dst), capacity)
			copy(grown, dst)
			dst = grown
		}
		n, readErr := reader.Read(dst[len(dst):cap(dst)])
		dst = dst[:len(dst)+n]
		if len(dst) > limit {
			return nil, fmt.Errorf("解压后的区块负载超过大小上限 %d", limit)
		}
		if readErr == io.EOF {
			return dst, nil
		}
		if readErr != nil {
			return nil, readErr
		}
	}
}

// zlibDecompress 解压数据；limit 限制解压后的大小（防压缩炸弹）。
func zlibDecompress(data []byte, limit int) ([]byte, error) {
	bufPtr := chunkDecodeBufferPool.Get().(*[]byte)
	decoded, err := zlibDecompressInto(data, (*bufPtr)[:0], limit)
	var out []byte
	if err == nil && len(decoded) > 0 {
		out = make([]byte, len(decoded))
		copy(out, decoded)
	}
	if cap(decoded) <= maxChunkPayload {
		*bufPtr = decoded[:0]
	} else {
		*bufPtr = (*bufPtr)[:0]
	}
	chunkDecodeBufferPool.Put(bufPtr)
	return out, err
}
