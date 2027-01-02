//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/registry"
)

// 原版 playerdata/<uuid>.dat 兼容层。
//
// 以 gmcs 的 players.json 为主存储；保存时把可表达的玩家字段镜像进原版
// gzip NBT，读取时在 players.json 缺失/字段缺失时回退。写入会保留已有
// dat 中未识别的字段（例如原版插件附加数据），gmcs 私有的数据组件放在
// 每个物品的 gmcs_components 字段中，保证自身往返无损。

const (
	vanillaPlayerDataDir          = "playerdata"
	maxVanillaPlayerDatSize       = 16 << 20
	maxVanillaPlayerDatItems      = 256
	maxVanillaPlayerDatAttributes = 64
	maxVanillaPlayerDatEffects    = 64
	r1609MaxPooledReadBuf         = 1 << 20
)

var (
	r1609ReadBufPool = sync.Pool{
		New: func() any {
			buf := make([]byte, 0, 4096)
			return &buf
		},
	}
	r1609EnchantKeys = [2]string{"minecraft:enchantments", "minecraft:stored_enchantments"}
)

func vanillaPlayerDatUUIDString(uuid [16]byte) string {
	var raw [32]byte
	hex.Encode(raw[:], uuid[:])
	var buf [36]byte
	copy(buf[0:8], raw[0:8])
	buf[8] = '-'
	copy(buf[9:13], raw[8:12])
	buf[13] = '-'
	copy(buf[14:18], raw[12:16])
	buf[18] = '-'
	copy(buf[19:23], raw[16:20])
	buf[23] = '-'
	copy(buf[24:36], raw[20:32])
	return string(buf[:])
}

func vanillaPlayerDatPath(worldDir string, uuid [16]byte) string {
	return filepath.Join(worldDir, vanillaPlayerDataDir, vanillaPlayerDatUUIDString(uuid)+".dat")
}

func nbtFloat64(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int64:
		return float64(v), true
	case int32:
		return float64(v), true
	}
	return 0, false
}

func nbtFloat32(value any) (float32, bool) {
	if v, ok := nbtFloat64(value); ok {
		return float32(v), true
	}
	return 0, false
}

func nbtBoolByte(value bool) int8 {
	if value {
		return 1
	}
	return 0
}

func nbtPosList(compound mcnbt.Compound, key string) ([3]float64, bool) {
	var out [3]float64
	list, ok := compound[key].([]any)
	if !ok || len(list) < 3 {
		if raw, ok := compound[key].([]float64); ok && len(raw) >= 3 {
			return [3]float64{raw[0], raw[1], raw[2]}, true
		}
		return out, false
	}
	for i := 0; i < 3; i++ {
		v, ok := nbtFloat64(list[i])
		if !ok {
			return out, false
		}
		out[i] = v
	}
	return out, true
}

func vanillaPlayerDatUUID(compound mcnbt.Compound) ([16]byte, bool) {
	var uuid [16]byte
	raw, ok := compound["UUID"].([]int32)
	if !ok || len(raw) != 4 {
		return uuid, false
	}
	for i, part := range raw {
		binary.BigEndian.PutUint32(uuid[i*4:], uint32(part))
	}
	return uuid, true
}

func vanillaPlayerDatItemToNBT(stored playerItem) mcnbt.Compound {
	slot := min(max(stored.Slot, 0), math.MaxInt8)
	out := make(mcnbt.Compound, 5)
	out["Slot"] = int8(slot)
	out["id"] = stored.Item
	out["count"] = max(int32(1), stored.Count)
	var components mcnbt.Compound
	if stored.Damage > 0 {
		if components == nil {
			components = make(mcnbt.Compound, 4)
		}
		components["minecraft:damage"] = stored.Damage
	}
	if stored.RepairCost > 0 {
		if components == nil {
			components = make(mcnbt.Compound, 4)
		}
		components["minecraft:repair_cost"] = stored.RepairCost
	}
	if stored.CustomName != "" {
		if components == nil {
			components = make(mcnbt.Compound, 4)
		}
		components["minecraft:custom_name"] = stored.CustomName
	}
	if stored.Potion > 0 {
		if name := vanillaPotionComponentName(stored.Potion - 1); name != "" {
			if components == nil {
				components = make(mcnbt.Compound, 2)
			}
			components["minecraft:potion_contents"] = mcnbt.Compound{"potion": name}
		}
	}
	if len(stored.Enchantments) > 0 {
		enchantName := "minecraft:enchantments"
		if itemID, err := registry.ItemID(stored.Item); err == nil && registry.HasStoredEnchantments(itemID) {
			enchantName = "minecraft:stored_enchantments"
		}
		var enchantCompound mcnbt.Compound
		for _, enchant := range stored.Enchantments {
			if name, ok := registry.EnchantmentName(enchant.ID); ok {
				if enchantCompound == nil {
					enchantCompound = make(mcnbt.Compound, len(stored.Enchantments))
				}
				enchantCompound[name] = enchant.Level
			}
		}
		if len(enchantCompound) > 0 {
			if components == nil {
				components = make(mcnbt.Compound, 2)
			}
			components[enchantName] = enchantCompound
		}
	}
	if len(components) > 0 {
		out["components"] = components
	}
	// gmcs 私有组件：完整保留原始数据组件、纹饰等扩展字段，保证自身往返无损。
	var private mcnbt.Compound
	if stored.Potion > 0 {
		if private == nil {
			private = make(mcnbt.Compound, 4)
		}
		private["potion"] = stored.Potion
	}
	if stored.RepairCost > 0 {
		if private == nil {
			private = make(mcnbt.Compound, 4)
		}
		private["repair_cost"] = stored.RepairCost
	}
	if stored.TrimPattern != "" {
		if private == nil {
			private = make(mcnbt.Compound, 4)
		}
		private["trim_pattern"] = stored.TrimPattern
	}
	if stored.TrimMaterial != "" {
		if private == nil {
			private = make(mcnbt.Compound, 4)
		}
		private["trim_material"] = stored.TrimMaterial
	}
	if len(stored.Components) > 0 {
		rawComponents := make([]any, 0, len(stored.Components))
		for _, component := range stored.Components {
			rawComponents = append(rawComponents, mcnbt.Compound{
				"id": component.ID, "data": component.Data,
			})
		}
		if private == nil {
			private = make(mcnbt.Compound, 2)
		}
		private["components"] = rawComponents
	}
	if len(private) > 0 {
		out["gmcs_components"] = private
	}
	return out
}

func vanillaPlayerDatItemFromNBT(compound mcnbt.Compound) (playerItem, bool) {
	name, ok := nbtString(compound["id"])
	if !ok || name == "" {
		return playerItem{}, false
	}
	itemName := qualifyEntityName(name)
	slot := int32(0)
	if v, ok := nbtInt32Value(compound["Slot"]); ok {
		slot = v
	} else if v, ok := nbtInt32Value(compound["slot"]); ok {
		slot = v
	}
	count := int32(1)
	if v, ok := nbtInt32Value(compound["count"]); ok && v > 0 {
		count = v
	} else if v, ok := nbtInt32Value(compound["Count"]); ok && v > 0 {
		count = v
	}
	out := playerItem{Slot: int(slot), Item: itemName, Count: count}
	if components, ok := nbtCompound(compound["components"]); ok {
		if v, ok := nbtInt32Value(components["minecraft:damage"]); ok {
			out.Damage = v
		}
		if v, ok := nbtInt32Value(components["minecraft:repair_cost"]); ok {
			out.RepairCost = v
		}
		if v, ok := nbtString(components["minecraft:custom_name"]); ok {
			out.CustomName = v
		}
		if potion, ok := nbtCompound(components["minecraft:potion_contents"]); ok {
			if potionName, ok := nbtString(potion["potion"]); ok {
				if id, ok := registry.PotionIDByName(potionName); ok {
					out.Potion = id + 1
				}
			}
		}
		for _, key := range r1609EnchantKeys {
			if enchants, ok := nbtCompound(components[key]); ok {
				if out.Enchantments == nil && len(enchants) > 0 {
					out.Enchantments = make([]storedEnchantment, 0, len(enchants))
				}
				for enchantName, rawLevel := range enchants {
					level, ok := nbtInt32Value(rawLevel)
					if !ok {
						continue
					}
					if id, ok := registry.EnchantmentID(enchantName); ok {
						out.Enchantments = append(out.Enchantments, storedEnchantment{ID: id, Level: level})
					}
				}
			}
		}
	}
	if private, ok := nbtCompound(compound["gmcs_components"]); ok {
		if v, ok := nbtInt32Value(private["potion"]); ok {
			out.Potion = v
		}
		if v, ok := nbtInt32Value(private["repair_cost"]); ok {
			out.RepairCost = v
		}
		if v, ok := nbtString(private["trim_pattern"]); ok {
			out.TrimPattern = v
		}
		if v, ok := nbtString(private["trim_material"]); ok {
			out.TrimMaterial = v
		}
		if raw, ok := private["components"].([]any); ok && len(raw) > 0 {
			out.Components = make([]storedComponent, 0, min(len(raw), maxStoredComponentCount))
			for _, entry := range raw {
				if len(out.Components) >= maxStoredComponentCount {
					break
				}
				component, ok := nbtCompound(entry)
				if !ok {
					continue
				}
				id, idOK := nbtInt32Value(component["id"])
				data, dataOK := component["data"].([]byte)
				if idOK && dataOK && id > 0 && len(data) <= maxStoredComponentSize {
					out.Components = append(out.Components, storedComponent{ID: id, Data: append([]byte(nil), data...)})
				}
			}
		}
	}
	if len(out.Enchantments) > 1 {
		slices.SortFunc(out.Enchantments, func(a, b storedEnchantment) int { return cmp.Compare(a.ID, b.ID) })
	}
	return out, true
}

func vanillaPlayerDatItemsToNBT(slots []playerItem) []any {
	out := make([]any, 0, len(slots))
	for _, slot := range slots {
		if slot.Item == "" || slot.Count <= 0 {
			continue
		}
		out = append(out, vanillaPlayerDatItemToNBT(slot))
	}
	return out
}

func vanillaPlayerDatItemsFromNBT(compound mcnbt.Compound, key string) []playerItem {
	raw, ok := compound[key].([]any)
	if !ok {
		return nil
	}
	limit := len(raw)
	if limit > maxVanillaPlayerDatItems {
		limit = maxVanillaPlayerDatItems
	}
	out := make([]playerItem, 0, limit)
	for _, entry := range raw {
		if len(out) >= maxVanillaPlayerDatItems {
			break
		}
		itemCompound, ok := nbtCompound(entry)
		if !ok {
			continue
		}
		if stored, ok := vanillaPlayerDatItemFromNBT(itemCompound); ok {
			out = append(out, stored)
		}
	}
	return out
}

var vanillaPotionComponentNames = [...]string{
	"minecraft:water", "minecraft:mundane", "minecraft:thick", "minecraft:awkward",
	"minecraft:night_vision", "minecraft:long_night_vision", "minecraft:invisibility",
	"minecraft:long_invisibility", "minecraft:leaping", "minecraft:long_leaping",
	"minecraft:strong_leaping", "minecraft:fire_resistance", "minecraft:long_fire_resistance",
	"minecraft:swiftness", "minecraft:long_swiftness", "minecraft:strong_swiftness",
	"minecraft:slowness", "minecraft:long_slowness", "minecraft:strong_slowness",
	"minecraft:turtle_master", "minecraft:long_turtle_master", "minecraft:strong_turtle_master",
	"minecraft:water_breathing", "minecraft:long_water_breathing", "minecraft:healing",
	"minecraft:strong_healing", "minecraft:harming", "minecraft:strong_harming",
	"minecraft:poison", "minecraft:long_poison", "minecraft:strong_poison",
	"minecraft:regeneration", "minecraft:long_regeneration", "minecraft:strong_regeneration",
	"minecraft:strength", "minecraft:long_strength", "minecraft:strong_strength",
	"minecraft:weakness", "minecraft:long_weakness", "minecraft:luck",
	"minecraft:slow_falling", "minecraft:long_slow_falling", "minecraft:wind_charged",
	"minecraft:weaving", "minecraft:oozing", "minecraft:infested",
}

// vanillaPotionComponentName 把 0 基药水注册表 ID 映射回注册名，用于原版
// potion_contents 的 NBT 表示。
func vanillaPotionComponentName(id int32) string {
	if id < 0 || int(id) >= len(vanillaPotionComponentNames) {
		return ""
	}
	return vanillaPotionComponentNames[id]
}

// writeVanillaPlayerDat 把一条玩家记录写入 playerdata/<uuid>.dat；保留已有文件
// 中未识别字段。文件路径不存在时创建目录。
func writeVanillaPlayerDat(worldDir string, record playerRecord) error {
	uuid, err := parseVanillaPlayerDatUUID(record.UUID)
	if err != nil {
		return fmt.Errorf("无效的玩家 UUID %q：%w", record.UUID, err)
	}
	path := vanillaPlayerDatPath(worldDir, uuid)
	var data mcnbt.Compound
	if existing, readErr := readVanillaPlayerDatCompound(path); readErr == nil {
		data = existing
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return readErr
	} else {
		data = make(mcnbt.Compound, 20)
	}
	data["DataVersion"] = vanillaDataVersion
	data["UUID"] = []int32{
		int32(binary.BigEndian.Uint32(uuid[0:4])),
		int32(binary.BigEndian.Uint32(uuid[4:8])),
		int32(binary.BigEndian.Uint32(uuid[8:12])),
		int32(binary.BigEndian.Uint32(uuid[12:16])),
	}
	data["Pos"] = []any{record.X, record.Y, record.Z}
	data["Rotation"] = []any{record.Yaw, record.Pitch}
	if record.Dimension != "" {
		data["Dimension"] = qualifyEntityName(record.Dimension)
	} else if _, ok := data["Dimension"]; !ok {
		data["Dimension"] = "minecraft:overworld"
	}
	data["Health"] = record.Health
	if record.Dead {
		data["Health"] = float32(0)
	}
	data["foodLevel"] = record.Food
	data["foodSaturationLevel"] = record.Saturation
	data["foodExhaustionLevel"] = record.Exhaustion
	data["foodTickTimer"] = record.FoodTimer
	data["XpTotal"] = record.Experience
	data["SelectedItemSlot"] = record.SelectedSlot
	if mode, ok := config.GameModeID(record.GameMode); ok {
		data["playerGameType"] = int32(mode)
	}
	air := int32(300)
	if record.Air != nil {
		air = *record.Air
	}
	data["Air"] = int16(clampInt32(air, math.MinInt16, math.MaxInt16))
	data["Fire"] = int16(clampInt32(record.FireTicks, math.MinInt16, math.MaxInt16))
	data["TicksFrozen"] = record.TicksFrozen
	// Inventory / EnderItems
	data["Inventory"] = vanillaPlayerDatItemsToNBT(record.Inventory)
	data["EnderItems"] = vanillaPlayerDatItemsToNBT(record.EnderItems)
	if len(record.Effects) > 0 {
		effects := make([]any, 0, len(record.Effects))
		for _, effect := range record.Effects {
			effects = append(effects, mcnbt.Compound{
				"Id":            int8(clampInt32(effect.ID, 0, math.MaxInt8)),
				"Amplifier":     int8(clampInt32(effect.Amplifier, 0, math.MaxInt8)),
				"Duration":      effect.Duration,
				"Ambient":       nbtBoolByte(effect.Ambient),
				"ShowParticles": nbtBoolByte(effect.Visible),
				"ShowIcon":      nbtBoolByte(effect.ShowIcon),
			})
		}
		data["ActiveEffects"] = effects
	} else {
		delete(data, "ActiveEffects")
	}
	data["Absorption"] = float32(0)
	if record.Absorption != nil {
		data["Absorption"] = *record.Absorption
	}
	if len(record.Attributes) > 0 {
		attributes := make([]any, 0, len(record.Attributes))
		for _, attribute := range record.Attributes {
			modifiers := make([]any, 0, len(attribute.Modifiers))
			for _, modifier := range attribute.Modifiers {
				operation := modifier.Operation
				switch operation {
				case "add":
					operation = "add_value"
				case "multiply_base":
					operation = "add_multiplied_base"
				case "multiply_total":
					operation = "add_multiplied_total"
				}
				modifiers = append(modifiers, mcnbt.Compound{
					"id":        modifier.ID,
					"amount":    modifier.Amount,
					"operation": operation,
				})
			}
			attributes = append(attributes, mcnbt.Compound{
				"Name":      qualifyEntityName("minecraft:" + attribute.ID),
				"Base":      attribute.Base,
				"Modifiers": modifiers,
			})
		}
		data["Attributes"] = attributes
	}
	if record.Spawn != nil {
		data["SpawnX"] = int32(record.Spawn.X)
		data["SpawnY"] = int32(record.Spawn.Y)
		data["SpawnZ"] = int32(record.Spawn.Z)
		if record.Spawn.Dimension != "" {
			data["SpawnDimension"] = qualifyEntityName(record.Spawn.Dimension)
		}
		data["SpawnForced"] = nbtBoolByte(record.Spawn.Kind == "forced")
	} else {
		delete(data, "SpawnX")
		delete(data, "SpawnY")
		delete(data, "SpawnZ")
		delete(data, "SpawnDimension")
		delete(data, "SpawnForced")
	}
	if record.Name != "" {
		data["gmcs_name"] = record.Name
	}
	raw, err := mcnbt.Encode(data)
	if err != nil {
		return fmt.Errorf("编码 %s：%w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := writeAtomicFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	return nil
}

func readVanillaPlayerDatCompound(path string) (mcnbt.Compound, error) {
	f, err := openReadNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("拒绝读取非普通文件 %s", path)
	}
	if info.Size() > maxVanillaPlayerDatSize {
		return nil, fmt.Errorf("playerdata 文件过大 (%d > %d): %s", info.Size(), maxVanillaPlayerDatSize, path)
	}
	sizeHint := info.Size() + 1
	if sizeHint < 1 {
		sizeHint = 1
	} else if sizeHint > maxVanillaPlayerDatSize+1 {
		sizeHint = maxVanillaPlayerDatSize + 1
	}
	bufPtr := r1609ReadBufPool.Get().(*[]byte)
	raw := (*bufPtr)[:0]
	if int64(cap(raw)) < sizeHint {
		raw = make([]byte, 0, sizeHint)
	}
	returnBuf := true
	defer func() {
		if returnBuf && cap(raw) <= r1609MaxPooledReadBuf {
			*bufPtr = raw[:0]
			r1609ReadBufPool.Put(bufPtr)
		}
	}()
	limited := io.LimitReader(f, maxVanillaPlayerDatSize+1)
	for {
		if len(raw) == cap(raw) {
			raw = append(raw, 0)[:len(raw)]
		}
		n, readErr := limited.Read(raw[len(raw):cap(raw)])
		raw = raw[:len(raw)+n]
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, readErr
		}
	}
	if int64(len(raw)) > maxVanillaPlayerDatSize {
		return nil, fmt.Errorf("playerdata 文件过大 (> %d): %s", maxVanillaPlayerDatSize, path)
	}
	// Uncompressed NBT decode may retain slices of raw; only return the buffer
	// to the pool when input is gzip-compressed (mcnbt.Decode decompresses into
	// its own pooled buffer).
	isGzip := len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b
	if !isGzip {
		returnBuf = false
	}
	data, err := mcnbt.Decode(raw)
	if err != nil {
		returnBuf = true
		return nil, fmt.Errorf("解析 %s：%w", path, err)
	}
	return data, nil
}

// readVanillaPlayerDat 读取一个 playerdata/<uuid>.dat。
func readVanillaPlayerDat(worldDir string, uuid [16]byte) (playerRecord, error) {
	path := vanillaPlayerDatPath(worldDir, uuid)
	data, err := readVanillaPlayerDatCompound(path)
	if err != nil {
		return playerRecord{}, err
	}
	record := playerRecord{UUID: uuidString(uuid), Dimension: "overworld", Food: 20, Saturation: 5, Health: 20}
	if nbtUUID, ok := vanillaPlayerDatUUID(data); ok {
		record.UUID = uuidString(nbtUUID)
	}
	if name, ok := nbtString(data["gmcs_name"]); ok {
		record.Name = name
	}
	if pos, ok := nbtPosList(data, "Pos"); ok {
		if isFiniteFloat64(pos[0]) && isFiniteFloat64(pos[1]) && isFiniteFloat64(pos[2]) {
			record.X, record.Y, record.Z = pos[0], pos[1], pos[2]
		}
	}
	if raw, ok := data["Rotation"].([]any); ok && len(raw) >= 2 {
		yaw, yawOK := nbtFloat64(raw[0])
		pitch, pitchOK := nbtFloat64(raw[1])
		if yawOK && pitchOK && isFiniteFloat64(yaw) && isFiniteFloat64(pitch) {
			record.Yaw, record.Pitch = float32(yaw), float32(pitch)
		}
	}
	if dim, ok := nbtString(data["Dimension"]); ok && dim != "" {
		record.Dimension = strings.TrimPrefix(dim, "minecraft:")
	}
	if health, ok := nbtFloat32(data["Health"]); ok && isFiniteFloat32(health) {
		record.Health = health
		if health <= 0 {
			record.Dead = true
		}
	}
	if food, ok := nbtInt32Value(data["foodLevel"]); ok {
		record.Food = food
	}
	if sat, ok := nbtFloat32(data["foodSaturationLevel"]); ok && isFiniteFloat32(sat) {
		record.Saturation = sat
	}
	if exhaust, ok := nbtFloat32(data["foodExhaustionLevel"]); ok && isFiniteFloat32(exhaust) {
		record.Exhaustion = exhaust
	}
	if timer, ok := nbtInt32Value(data["foodTickTimer"]); ok {
		record.FoodTimer = timer
	}
	if xp, ok := nbtInt32Value(data["XpTotal"]); ok {
		record.Experience = xp
	}
	if slot, ok := nbtInt32Value(data["SelectedItemSlot"]); ok {
		record.SelectedSlot = slot
	}
	if mode, ok := nbtInt32Value(data["playerGameType"]); ok && mode >= 0 && mode <= int32(config.GameModeSpectator) {
		if name, ok := config.GameModeName(config.GameMode(mode)); ok {
			record.GameMode = name
		}
	}
	if absorption, ok := nbtFloat32(data["Absorption"]); ok && isFiniteFloat32(absorption) {
		value := absorption
		record.Absorption = &value
	}
	if rawAttributes, ok := data["Attributes"].([]any); ok {
		record.Attributes = make([]storedAttribute, 0, min(len(rawAttributes), maxVanillaPlayerDatAttributes))
		for _, entry := range rawAttributes {
			if len(record.Attributes) >= maxVanillaPlayerDatAttributes {
				break
			}
			attrCompound, ok := nbtCompound(entry)
			if !ok {
				continue
			}
			name, _ := nbtString(attrCompound["Name"])
			name = strings.TrimPrefix(qualifyEntityName(name), "minecraft:")
			base, baseOK := nbtFloat64(attrCompound["Base"])
			if name == "" || !baseOK || !isFiniteFloat64(base) {
				continue
			}
			attribute := storedAttribute{ID: name, Base: base}
			if rawModifiers, ok := attrCompound["Modifiers"].([]any); ok {
				attribute.Modifiers = make([]storedAttributeModifier, 0, min(len(rawModifiers), maxAttributeModifiersPerAttr))
				for _, rawModifier := range rawModifiers {
					if len(attribute.Modifiers) >= maxAttributeModifiersPerAttr {
						break
					}
					modCompound, ok := nbtCompound(rawModifier)
					if !ok {
						continue
					}
					id, _ := nbtString(modCompound["id"])
					if id == "" {
						id, _ = nbtString(modCompound["ID"])
					}
					amount, ok := nbtFloat64(modCompound["amount"])
					if !ok {
						amount, ok = nbtFloat64(modCompound["Amount"])
					}
					if !ok || !isFiniteFloat64(amount) {
						continue
					}
					operation := ""
					if rawOp, ok := modCompound["operation"]; ok {
						if opName, ok := nbtString(rawOp); ok {
							operation = opName
						} else if opInt, ok := nbtInt32Value(rawOp); ok {
							switch opInt {
							case 0:
								operation = "add"
							case 1:
								operation = "multiply_base"
							case 2:
								operation = "multiply_total"
							}
						}
					}
					if id == "" || len(id) > maxAttributeModifierIDLen || operation == "" {
						continue
					}
					switch operation {
					case "add_value":
						operation = "add"
					case "add_multiplied_base":
						operation = "multiply_base"
					case "add_multiplied_total":
						operation = "multiply_total"
					}
					attribute.Modifiers = append(attribute.Modifiers, storedAttributeModifier{
						ID: id, Amount: amount, Operation: operation,
					})
				}
			}
			record.Attributes = append(record.Attributes, attribute)
		}
	}
	if air, ok := nbtInt32Value(data["Air"]); ok {
		value := air
		record.Air = &value
	}
	if fire, ok := nbtInt32Value(data["Fire"]); ok {
		record.FireTicks = fire
	}
	if frozen, ok := nbtInt32Value(data["TicksFrozen"]); ok {
		record.TicksFrozen = frozen
	}
	record.Inventory = vanillaPlayerDatItemsFromNBT(data, "Inventory")
	record.EnderItems = vanillaPlayerDatItemsFromNBT(data, "EnderItems")
	if raw, ok := data["ActiveEffects"].([]any); ok {
		record.Effects = make([]effectRecord, 0, min(len(raw), maxVanillaPlayerDatEffects))
		for _, entry := range raw {
			if len(record.Effects) >= maxVanillaPlayerDatEffects {
				break
			}
			effectCompound, ok := nbtCompound(entry)
			if !ok {
				continue
			}
			effect := effectRecord{}
			effect.ID, _ = nbtInt32Value(effectCompound["Id"])
			effect.Duration, _ = nbtInt32Value(effectCompound["Duration"])
			effect.Amplifier, _ = nbtInt32Value(effectCompound["Amplifier"])
			effect.Ambient, _ = nbtBool(effectCompound["Ambient"])
			effect.Visible, _ = nbtBool(effectCompound["ShowParticles"])
			effect.ShowIcon, _ = nbtBool(effectCompound["ShowIcon"])
			record.Effects = append(record.Effects, effect)
		}
	}
	if sx, ok := nbtInt32Value(data["SpawnX"]); ok {
		if sy, ok := nbtInt32Value(data["SpawnY"]); ok {
			if sz, ok := nbtInt32Value(data["SpawnZ"]); ok {
				spawn := &spawnRecord{X: float64(sx), Y: float64(sy), Z: float64(sz), Dimension: "overworld"}
				if dim, ok := nbtString(data["SpawnDimension"]); ok && dim != "" {
					spawn.Dimension = strings.TrimPrefix(dim, "minecraft:")
				}
				if forced, ok := nbtBool(data["SpawnForced"]); ok && forced {
					spawn.Kind = "forced"
				}
				record.Spawn = spawn
			}
		}
	}
	return record, nil
}

// readAllVanillaPlayerData 扫描 playerdata/*.dat，返回全部可解析玩家记录。
// UUID 损坏的文件跳过（保持其它玩家可恢复）。
func readAllVanillaPlayerData(worldDir string) ([]playerRecord, error) {
	dir := filepath.Join(worldDir, vanillaPlayerDataDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	records := make([]playerRecord, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || !strings.HasSuffix(entry.Name(), ".dat") {
			continue
		}
		rawUUID := strings.TrimSuffix(entry.Name(), ".dat")
		uuid, err := parseVanillaPlayerDatUUID(rawUUID)
		if err != nil {
			continue
		}
		record, err := readVanillaPlayerDat(worldDir, uuid)
		if err != nil {
			continue
		}
		records = append(records, record)
	}
	slices.SortFunc(records, func(a, b playerRecord) int { return cmp.Compare(a.UUID, b.UUID) })
	return records, nil
}

func parseVanillaPlayerDatUUID(text string) ([16]byte, error) {
	trimmed := strings.TrimSpace(text)
	var clean [32]byte
	n := 0
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if c == '-' {
			continue
		}
		if n >= 32 {
			return [16]byte{}, fmt.Errorf("invalid UUID %q", text)
		}
		clean[n] = c
		n++
	}
	if n != 32 {
		return [16]byte{}, fmt.Errorf("invalid UUID %q", text)
	}
	var uuid [16]byte
	_, err := hex.Decode(uuid[:], clean[:])
	return uuid, err
}
