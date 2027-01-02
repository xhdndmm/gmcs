//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// handleDataCommand 实现 /data get 以及 entity/block 的写路径分派：
//
//	/data get entity|block ...
//	/data merge|modify|remove entity|block ...
//
// 输出为简化的 SNBT 文本。支持直接字段名、Compound 点路径与列表下标
// （Pos/Items/Inventory 等）；实体与方块实体的常用字段子集见
// commands_data_mutate.go。
func (s *Server) handleDataCommand(player *session, source commandSource, argument string) {
	fields, parseErr := splitSummonFields(argument)
	if parseErr != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + parseErr.Error()))
		return
	}
	if len(fields) >= 1 && s.handleDataMutation(player, source, fields) {
		return
	}
	if len(fields) < 2 || !strings.EqualFold(fields[0], "get") {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block|storage ..."))
		return
	}
	switch strings.ToLower(fields[1]) {
	case "entity":
		if len(fields) < 3 || len(fields) > 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get entity <目标> [路径]"))
			return
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		if len(entities) != 1 {
			player.tryWrite(protocol.EncodeSystemChat("目标选择器必须匹配单个实体。"))
			return
		}
		data := commandEntityData(entities[0])
		path := ""
		if len(fields) == 4 {
			path = fields[3]
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(entities[0].name + " has the following entity data: " + formatDataResult(label, value)))
	case "block":
		if len(fields) < 5 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data get block <x> <y> <z> [路径]"))
			return
		}
		x, y, z, err := commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		w := s.worldFor(source.dim)
		if w == nil {
			player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
			return
		}
		if !w.ChunkLoaded(x>>4, z>>4) {
			player.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
			return
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("读取方块实体失败：" + err.Error()))
			return
		}
		data := blockEntityData(entity)
		if blockName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z)); ok && registry.IsSignName(blockName) {
			state, found := signEditTableFor(s).getExisting(signEditKey{dim: source.dim, pos: [3]int{x, y, z}})
			if !found {
				state = signStateFromBlockEntity(entity)
			}
			data = signCommandData(entity, blockName, state)
		}
		path := ""
		if len(fields) >= 6 {
			path = strings.Join(fields[5:], " ")
		}
		value, label, err := selectCommandData(data, path)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Block at (%d, %d, %d) has the following block data: %s", x, y, z, formatDataResult(label, value))))
	case "storage":
		s.handleDataGetStorage(player, fields)
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get|merge|modify|remove entity|block|storage ..."))
	}
}

type commandDataField struct {
	key   string
	value string
}

type commandData struct {
	fields []commandDataField
}

func (d commandData) full() string {
	if len(d.fields) == 0 {
		return "{}"
	}
	capHint := 2 + len(d.fields)*2 - 1 // "{", "}", ":" and ","
	for _, field := range d.fields {
		capHint += len(field.key) + len(field.value)
	}
	var b strings.Builder
	b.Grow(capHint)
	b.WriteByte('{')
	for i, field := range d.fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(field.key)
		b.WriteByte(':')
		b.WriteString(field.value)
	}
	b.WriteByte('}')
	return b.String()
}

func (d commandData) get(key string) (string, bool) {
	for _, field := range d.fields {
		if field.key == key {
			return field.value, true
		}
	}
	// SNBT 字段名大小写不敏感（Items[0].Count 与 Items[0].count 等价）；
	// 精确匹配优先，避免只依赖大小写折叠。
	for _, field := range d.fields {
		if strings.EqualFold(field.key, key) {
			return field.value, true
		}
	}
	return "", false
}

const maxCommandDataPathLen = 512

// selectCommandData 选择完整数据或简单路径；返回显示标签和值。
func selectCommandData(data commandData, path string) (string, string, error) {
	if len(path) > maxCommandDataPathLen {
		return "", "", fmt.Errorf("路径过长（最大 %d 字符）", maxCommandDataPathLen)
	}
	if r1510TrimSpace(path) == "" {
		return data.full(), "", nil
	}
	value, ok, err := commandDataLookupPath(data, path)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("路径不存在：%s", path)
	}
	return value, commandDataPathLabel(path), nil
}

func commandDataPathLabel(path string) string {
	// 数组下标也是路径的一部分：Pos[0] 不能显示成 Pos，否则输出无法区分
	// 分量与整个坐标数组。
	return path
}

// commandDataLookup 支持 Compound 路径的逐级点访问；数组下标仍由
// selectCommandData 在最终值上处理。未知/非 Compound 路径返回 false，
// 不把解析失败伪装成空值。
const maxCommandDataLookupDepth = 16

func commandDataLookup(data commandData, path string) (string, bool) {
	return commandDataLookupDepth(data, path, 0)
}

func lookupSimpleSNBTKey(raw, key string) (string, bool, error) {
	raw = r1101TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return "", false, fmt.Errorf("NBT 必须是复合值")
	}
	body := r1101TrimSpaceASCII(raw[1 : len(raw)-1])
	if body == "" {
		return "", false, nil
	}
	var foldValue string
	var foldFound bool
	for pos := 0; pos <= len(body); {
		field, next := r1410NextTopLevel(body, ',', pos)
		colon := snbtKeyValueColon(field)
		if colon < 0 {
			return "", false, fmt.Errorf("NBT 字段无效：%s", field)
		}
		fKey := r1101TrimQuotesASCII(field[:colon])
		if fKey == key {
			return r1101TrimSpaceASCII(field[colon+1:]), true, nil
		}
		if !foldFound && strings.EqualFold(fKey, key) {
			foldValue = r1101TrimSpaceASCII(field[colon+1:])
			foldFound = true
		}
		if next < 0 {
			break
		}
		pos = next
	}
	if foldFound {
		return foldValue, true, nil
	}
	return "", false, nil
}

func commandDataLookupDepth(data commandData, path string, depth int) (string, bool) {
	if depth > maxCommandDataLookupDepth {
		return "", false
	}
	if value, ok := data.get(path); ok {
		return value, true
	}
	parent, child, nested := strings.Cut(path, ".")
	if !nested {
		return "", false
	}
	raw, ok := data.get(parent)
	if !ok {
		return "", false
	}
	for depth < maxCommandDataLookupDepth {
		depth++
		nextKey, rest, hasRest := strings.Cut(child, ".")
		val, found, err := lookupSimpleSNBTKey(raw, child)
		if err != nil {
			return "", false
		}
		if found {
			return val, true
		}
		if !hasRest {
			return "", false
		}
		val, found, err = lookupSimpleSNBTKey(raw, nextKey)
		if err != nil || !found {
			return "", false
		}
		raw = val
		child = rest
	}
	return "", false
}

// commandDataLookupPath 支持复合值逐级点访问和任意层级的数组下标，
// 例如 profile.properties[0].value、Items[0].id、Pos[0]。
func commandDataLookupPath(data commandData, path string) (string, bool, error) {
	return commandDataLookupPathDepth(data, path, 0)
}

func commandDataLookupPathDepth(data commandData, path string, depth int) (string, bool, error) {
	if depth > maxCommandDataLookupDepth {
		return "", false, fmt.Errorf("路径嵌套过深（最大 %d 层）", maxCommandDataLookupDepth)
	}
	if value, ok := data.get(path); ok {
		return value, true, nil
	}
	key, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return "", false, err
	}
	value, ok := data.get(key)
	if !ok {
		return "", false, nil
	}
	if index >= 0 {
		part, ok := dataArrayElement(value, index)
		if !ok {
			return "", false, fmt.Errorf("路径下标超出范围：%s", path)
		}
		value = part
	}
	for rest != "" {
		depth++
		if depth > maxCommandDataLookupDepth {
			return "", false, fmt.Errorf("路径嵌套过深（最大 %d 层）", maxCommandDataLookupDepth)
		}
		fullVal, fullFound, err := lookupSimpleSNBTKey(value, rest)
		if err != nil {
			return "", false, nil
		}
		if fullFound {
			return fullVal, true, nil
		}
		segKey, segIndex, segRest, err := parseDataPathSegment(rest)
		if err != nil {
			return "", false, err
		}
		nextVal, found, err := lookupSimpleSNBTKey(value, segKey)
		if err != nil || !found {
			return "", false, nil
		}
		if segIndex >= 0 {
			part, ok := dataArrayElement(nextVal, segIndex)
			if !ok {
				return "", false, fmt.Errorf("路径下标超出范围：%s", rest)
			}
			nextVal = part
		}
		value = nextVal
		rest = segRest
	}
	return value, true, nil
}

func parseDataPathSegment(path string) (key string, index int, rest string, err error) {
	path = r1510TrimSpace(path)
	if path == "" {
		return "", -1, "", fmt.Errorf("空路径")
	}
	index = -1
	open := strings.IndexByte(path, '[')
	dot := strings.IndexByte(path, '.')
	switch {
	case open >= 0 && (dot < 0 || open < dot):
		key = r1510TrimSpace(path[:open])
		if key == "" {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
		close := strings.IndexByte(path[open+1:], ']')
		if close < 0 {
			return "", -1, "", fmt.Errorf("路径下标缺少 ]：%s", path)
		}
		rawIndex := r1510TrimSpace(path[open+1 : open+1+close])
		index, err = strconv.Atoi(rawIndex)
		if err != nil || index < 0 {
			return "", -1, "", fmt.Errorf("路径下标无效：%s", path)
		}
		rest = r1510TrimSpace(path[open+1+close+1:])
		if rest != "" && !strings.HasPrefix(rest, ".") {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
		rest = strings.TrimPrefix(rest, ".")
	case dot >= 0:
		key = r1510TrimSpace(path[:dot])
		rest = r1510TrimSpace(path[dot+1:])
		if key == "" || rest == "" {
			return "", -1, "", fmt.Errorf("路径无效：%s", path)
		}
	default:
		key = path
	}
	return key, index, rest, nil
}

func commandDataMapFields(fields map[string]string) []commandDataField {
	out := make([]commandDataField, 0, len(fields))
	for key, value := range fields {
		out = append(out, commandDataField{key: key, value: value})
	}
	return out
}

// dataArrayElement 从简化的 [a,b] 或 [{...},{...}] 文本中取一个元素。
func dataArrayElement(value string, index int) (string, bool) {
	if index < 0 {
		return "", false
	}
	value = r1510TrimSpace(value)
	if len(value) < 2 || value[0] != '[' || value[len(value)-1] != ']' {
		return "", false
	}
	body := r1510TrimSpace(value[1 : len(value)-1])
	if body == "" {
		return "", false
	}
	cur := 0
	for pos := 0; pos <= len(body); {
		part, next := r1410NextTopLevel(body, ',', pos)
		if cur == index {
			return part, true
		}
		if next < 0 {
			break
		}
		cur++
		pos = next
	}
	return "", false
}

func splitDataArray(body string) []string {
	return splitTopLevel(body, ',')
}

func formatDataResult(label, value string) string {
	if label == "" {
		return value
	}
	return label + " = " + value
}

func commandEntityData(entity commandEntity) commandData {
	if entity.server != nil {
		return entity.server.commandEntityData(entity)
	}
	return appendCommandEntityTags(commandEntityDataBase(entity), entity.tags)
}

// commandEntityData 在真正读取 /data 时重新进入 entityMu，确保命令线程
// 不会与 Tick/AI 并发读取已发布实体。定位阶段不预先格式化 SNBT。
func (s *Server) commandEntityData(entity commandEntity) commandData {
	if entity.kind != commandEntityPlayer {
		s.entityMu.Lock()
		defer s.entityMu.Unlock()
	}
	data := commandEntityDataBase(entity)
	data = appendCommandEntityTags(data, entity.tags)
	return s.appendCustomEntityData(data, entity.uuid)
}

func appendCommandEntityTags(data commandData, entityTags []string) commandData {
	if len(entityTags) == 0 {
		return data
	}
	tags := append([]string(nil), entityTags...)
	sort.Strings(tags)
	quoted := make([]string, 0, len(tags))
	for _, tag := range tags {
		quoted = append(quoted, strconv.Quote(tag))
	}
	data.fields = append(data.fields, commandDataField{"Tags", "[" + strings.Join(quoted, ",") + "]"})
	return data
}

func commandEntityDataBase(entity commandEntity) commandData {
	capHint := 8
	switch entity.kind {
	case commandEntityPlayer:
		capHint = 12
	case commandEntityMob:
		capHint = 28
	case commandEntityDisplay:
		capHint = 24
	}
	fields := make([]commandDataField, 0, capHint)
	fields = append(fields,
		commandDataField{"id", strconv.Quote(entity.typeName)},
		commandDataField{"UUID", uuidSNBT(entity.uuid)},
		commandDataField{"Pos", r2110FormatPos3(entity.x, entity.y, entity.z)},
		commandDataField{"Dimension", strconv.Quote(dimensionName(entity.dim))},
	)
	switch entity.kind {
	case commandEntityPlayer:
		if entity.player != nil {
			health, food, saturation := entity.player.healthStatus()
			_, _, experienceTotal := entity.player.experienceStatus()
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(health)},
				commandDataField{"FoodLevel", strconv.Itoa(int(food))},
				commandDataField{"Saturation", formatDataFloat(saturation)},
			)
			fields = append(fields,
				commandDataField{"Inventory", formatCommandPlayerInventory(entity.player)},
				commandDataField{"Air", r2110IntSuffix(int64(entity.player.air.Load()), 's')},
				commandDataField{"Fire", r2110IntSuffix(int64(entity.player.fireTicks.Load()), 's')},
				commandDataField{"TicksFrozen", strconv.Itoa(int(entity.player.ticksFrozen.Load()))},
				commandDataField{"XpTotal", strconv.Itoa(int(experienceTotal))},
			)
		}
	case commandEntityMob:
		if entity.mob != nil {
			// Mannequin 继承 LivingEntity，和普通生物一样拥有 Health/Dead。
			fields = append(fields,
				commandDataField{"Health", formatDataFloat(entity.mob.Health)},
				commandDataField{"Dead", r2110BoolByteSNBT(entity.mob.Dead)},
			)
			fields = append(fields,
				commandDataField{"PersistenceRequired", r2110BoolByteSNBT(entity.mob.PersistenceRequired)},
				commandDataField{"NoAI", r2110BoolByteSNBT(entity.mob.NoAI)},
				commandDataField{"Invulnerable", r2110BoolByteSNBT(entity.mob.Invulnerable)},
				commandDataField{"Glowing", r2110BoolByteSNBT(entity.mob.Glowing)},
			)
			if entity.mob.CustomName != "" {
				fields = append(fields, commandDataField{"CustomName", strconv.Quote(entity.mob.CustomName)})
			}
			fields = append(fields,
				commandDataField{"CustomNameVisible", r2110BoolByteSNBT(entity.mob.CustomNameVisible)},
				commandDataField{"Fire", r2110IntSuffix(int64(entity.mob.FireTicks), 's')},
				commandDataField{"PortalCooldown", strconv.Itoa(entity.mob.PortalCooldown)},
				commandDataField{"TicksFrozen", strconv.Itoa(entity.mob.TicksFrozen)},
				commandDataField{"Air", r2110IntSuffix(int64(entity.mob.AirTicks), 's')},
				commandDataField{"Motion", formatDataFloat3(entity.mob.MotionX, entity.mob.MotionY, entity.mob.MotionZ)},
				commandDataField{"Rotation", formatDataFloat3(float64(entity.mob.Yaw), float64(entity.mob.Pitch), 0)},
			)
			if entity.mob.Kind == mobArmorStand {
				fields = append(fields,
					commandDataField{"Invisible", r2110BoolByteSNBT(entity.mob.ArmorStandInvisible)},
					commandDataField{"Small", r2110BoolByteSNBT(entity.mob.ArmorStandFlags&armorStandFlagSmall != 0)},
					commandDataField{"ShowArms", r2110BoolByteSNBT(entity.mob.ArmorStandFlags&armorStandFlagShowArms != 0)},
					commandDataField{"NoBasePlate", r2110BoolByteSNBT(entity.mob.ArmorStandFlags&armorStandFlagNoBasePlate != 0)},
					commandDataField{"Marker", r2110BoolByteSNBT(entity.mob.ArmorStandFlags&armorStandFlagMarker != 0)},
					commandDataField{"DisabledSlots", strconv.Itoa(int(entity.mob.ArmorStandDisabledSlots))},
					commandDataField{"Pose", formatArmorStandPose(entity.mob.ArmorStandPose)},
				)
				if mobHasEquipment(entity.mob) {
					fields = append(fields, commandDataField{"Equipment", formatMobEquipment(entity.mob.Equipment)})
				}
			}
			if entity.mob.Kind != mobArmorStand && entity.mob.Kind != mobMannequin && mobHasEquipment(entity.mob) {
				fields = append(fields, commandDataField{"Equipment", formatMobEquipment(entity.mob.Equipment)})
			}
			if entity.mob.Kind == mobMannequin {
				fields = append(fields,
					commandDataField{"hidden_layers", formatMannequinHiddenLayers(entity.mob.MannequinLayers)},
					commandDataField{"main_hand", strconv.Itoa(int(entity.mob.MannequinMainHand))},
					commandDataField{"pose", strconv.Itoa(int(entity.mob.MannequinPose))},
					commandDataField{"immovable", r2110BoolByteSNBT(entity.mob.MannequinImmovable)},
					commandDataField{"description", strconv.Quote(entity.mob.MannequinDescription)},
					commandDataField{"hide_description", r2110BoolByteSNBT(entity.mob.MannequinHideDesc)},
					commandDataField{"profile", formatMannequinProfile(entity.mob.MannequinProfileName, entity.mob.MannequinProfileUUID, entity.mob.mannequinProfileProperties())},
				)
				if mobHasEquipment(entity.mob) {
					fields = append(fields, commandDataField{"equipment", formatMobEquipment(entity.mob.Equipment)})
				}
			}
		}
	case commandEntityItem:
		if entity.item != nil {
			name, _ := registry.ItemName(entity.item.Stack.ItemID)
			fields = append(fields,
				commandDataField{"Item", r2110FormatSimpleItem(name, entity.item.Stack.Count)},
				commandDataField{"Age", r2110IntSuffix(int64(entity.item.AgeTicks), 's')},
				commandDataField{"PickupDelay", r2110IntSuffix(int64(entity.item.PickupDelayTicks), 's')},
				commandDataField{"Motion", formatDataFloat3(entity.item.VelX, entity.item.VelY, entity.item.VelZ)},
			)
		}
	case commandEntityArrow:
		if entity.arrow != nil {
			fields = append(fields,
				commandDataField{"Age", strconv.Itoa(entity.arrow.AgeTicks)},
				commandDataField{"Damage", formatDataFloat(entity.arrow.Damage)},
				commandDataField{"Motion", formatDataFloat3(entity.arrow.VelX, entity.arrow.VelY, entity.arrow.VelZ)},
			)
		}
	case commandEntityXPOrb:
		if entity.xpOrb != nil {
			fields = append(fields,
				commandDataField{"Value", strconv.Itoa(int(entity.xpOrb.Value))},
				commandDataField{"Count", strconv.Itoa(int(entity.xpOrb.Count))},
				commandDataField{"Age", r2110IntSuffix(int64(entity.xpOrb.AgeTicks), 's')},
				commandDataField{"Motion", formatDataFloat3(entity.xpOrb.VelX, entity.xpOrb.VelY, entity.xpOrb.VelZ)},
			)
		}
	case commandEntityVehicle:
		if entity.vehicle != nil {
			fields = append(fields,
				commandDataField{"Item", strconv.Quote(entity.vehicle.ItemName)},
				commandDataField{"Motion", formatDataFloat3(entity.vehicle.VelX, entity.vehicle.VelY, entity.vehicle.VelZ)},
			)
		}
	case commandEntityTNT:
		if entity.tnt != nil {
			fields = append(fields,
				commandDataField{"Fuse", strconv.Itoa(entity.tnt.Fuse)},
				commandDataField{"Motion", formatDataFloat3(entity.tnt.VelX, entity.tnt.VelY, entity.tnt.VelZ)},
			)
		}
	case commandEntityFrame:
		if entity.frame != nil {
			fields = append(fields,
				commandDataField{"Item", formatCommandItemStack(frameItemStack(entity.frame))},
				commandDataField{"Rotation", r2110IntSuffix(int64(entity.frame.Rotation), 'b')},
			)
		}
	case commandEntityPainting:
		if entity.painting != nil {
			variantName := ""
			variantNames := registry.SyncEntryNames("minecraft:painting_variant")
			if entity.painting.Variant >= 0 && int(entity.painting.Variant) < len(variantNames) {
				variantName = variantNames[entity.painting.Variant]
			}
			fields = append(fields,
				commandDataField{"Variant", strconv.Quote(variantName)},
				commandDataField{"Facing", r2110IntSuffix(int64(entity.painting.Direction), 'b')},
			)
		}
	case commandEntityDragon:
		if entity.dragon != nil {
			fields = append(fields, commandDataField{"Health", formatDataFloat(entity.dragon.Health)})
		}
	case commandEntityDisplay:
		if entity.display != nil {
			d := entity.display
			if d.Kind == displayMarker {
				break
			}
			if d.Kind == displayInteraction {
				fields = append(fields,
					commandDataField{"width", formatDataFloat(d.Width)},
					commandDataField{"height", formatDataFloat(d.Height)},
					commandDataField{"response", r2110BoolByteSNBT(d.InteractionResponse)},
				)
				if d.Attack != nil {
					fields = append(fields, commandDataField{"attack", formatInteractionAction(d.Attack)})
				}
				if d.Interaction != nil {
					fields = append(fields, commandDataField{"interaction", formatInteractionAction(d.Interaction)})
				}
				break
			}
			fields = append(fields,
				commandDataField{"teleport_duration", strconv.Itoa(int(d.TeleportDuration))},
				commandDataField{"interpolation_duration", strconv.Itoa(int(d.InterpolationDuration))},
				commandDataField{"start_interpolation", strconv.Itoa(int(d.StartInterpolation))},
				commandDataField{"translation", formatDisplayFloatArray(d.Translation[:])},
				commandDataField{"scale", formatDisplayFloatArray(d.Scale[:])},
				commandDataField{"left_rotation", formatDisplayFloatArray(d.LeftRotation[:])},
				commandDataField{"right_rotation", formatDisplayFloatArray(d.RightRotation[:])},
				commandDataField{"billboard", r2110IntSuffix(int64(d.Billboard), 'b')},
				commandDataField{"brightness", strconv.Itoa(int(d.Brightness))},
				commandDataField{"view_range", formatDataFloat(d.ViewRange)},
				commandDataField{"shadow_radius", formatDataFloat(d.ShadowRadius)},
				commandDataField{"shadow_strength", formatDataFloat(d.ShadowStrength)},
				commandDataField{"width", formatDataFloat(d.Width)},
				commandDataField{"height", formatDataFloat(d.Height)},
				commandDataField{"glow_color_override", strconv.Itoa(int(d.GlowColorOverride))},
			)
			switch d.Kind {
			case displayText:
				fields = append(fields,
					commandDataField{"text", strconv.Quote(d.TextJSON)},
					commandDataField{"line_width", strconv.Itoa(int(d.TextLineWidth))},
					commandDataField{"background", strconv.Itoa(int(d.TextBackground))},
					commandDataField{"text_opacity", r2110IntSuffix(int64(d.TextOpacity), 'b')},
					commandDataField{"see_through", r2110IntSuffix(int64(d.TextSeeThrough), 'b')},
				)
			case displayItem:
				name, _ := registry.ItemName(d.Item.ItemID)
				count := d.Item.Count
				if d.Item.IsEmpty() {
					name = "minecraft:air"
					count = 0
				}
				fields = append(fields,
					commandDataField{"item", r2110FormatSimpleItem(name, count)},
					commandDataField{"item_display", r2110IntSuffix(int64(d.ItemDisplay), 'b')},
				)
			case displayBlock:
				name, props, ok := registry.StateProps(d.BlockState)
				if !ok {
					name, ok = registry.BlockNameByState(d.BlockState)
					if !ok {
						name = "minecraft:air"
					}
					props = nil
				}
				fields = append(fields,
					commandDataField{"block_state", strconv.Quote(name)},
					commandDataField{"block_state_properties", formatDataStringMap(props)},
				)
			}
		}
	}
	return commandData{fields: fields}
}

var r1510MannequinLayerNames = [7]string{
	"cape", "jacket", "left_sleeve", "right_sleeve",
	"left_pants_leg", "right_pants_leg", "hat",
}

// formatCommandPlayerInventory 把玩家物品栏渲染为原版风格的 Inventory
// 列表（只包含非空槽位，Slot 为物品栏槽位号）。
func formatCommandPlayerInventory(player *session) string {
	var b strings.Builder
	var buf [64]byte
	wrote := false
	for slot := 0; slot < item.InventorySlots; slot++ {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if !wrote {
			b.Grow(128)
			b.WriteByte('[')
			wrote = true
		} else {
			b.WriteByte(',')
		}
		b.WriteString("{Slot:")
		b.Write(strconv.AppendInt(buf[:0], int64(slot), 10))
		b.WriteString("b,id:")
		b.Write(strconv.AppendQuote(buf[:0], name))
		b.WriteString(",count:")
		b.Write(strconv.AppendInt(buf[:0], int64(stack.Count), 10))
		b.WriteByte('}')
	}
	if !wrote {
		return "[]"
	}
	b.WriteByte(']')
	return b.String()
}

func formatDisplayFloatArray(values []float32) string {
	if len(values) == 0 {
		return "[]"
	}
	var b strings.Builder
	var buf [32]byte
	b.Grow(2 + len(values)*8)
	b.WriteByte('[')
	for i, value := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(strconv.AppendFloat(buf[:0], float64(value), 'f', -1, 32))
	}
	b.WriteByte(']')
	return b.String()
}

func formatInteractionAction(action *interactionAction) string {
	if action == nil {
		return "{}"
	}
	var buf [24]byte
	return "{player:" + uuidSNBT(action.PlayerUUID) +
		",timestamp:" + string(strconv.AppendInt(buf[:0], action.Timestamp, 10)) + "L}"
}

// formatMannequinHiddenLayers 把可见层掩码转成 hidden_layers 名称列表：
// 原版 LAYERS_CODEC 的列表项是可见掩码中为 0 的 PlayerModelPart，顺序与
// 枚举一致（cape、jacket、left_sleeve、right_sleeve、left_pants_leg、
// right_pants_leg、hat）。
func formatMannequinHiddenLayers(visible byte) string {
	hidden := mannequinHiddenLayersFromVisible(visible)
	if hidden == 0 {
		return "[]"
	}
	var b strings.Builder
	var buf [32]byte
	wrote := false
	for bit, name := range r1510MannequinLayerNames {
		if hidden&(1<<uint(bit)) == 0 {
			continue
		}
		if !wrote {
			b.Grow(64)
			b.WriteByte('[')
			wrote = true
		} else {
			b.WriteByte(',')
		}
		b.Write(strconv.AppendQuote(buf[:0], name))
	}
	if !wrote {
		return "[]"
	}
	b.WriteByte(']')
	return b.String()
}

// mobEquipmentSlotNames 是 LivingEntity 装备 compound 的槽位键，按
// 协议装备槽 0–6 排列（body 是 1.21.5+ 的槽位）。
var mobEquipmentSlotNames = [protocol.EquipmentSlotCount]string{
	"mainhand", "offhand", "feet", "legs", "chest", "head", "body",
}

// armorStandPoseNBTNames 是 ArmorStand NBT Pose 复合值的键，顺序与
// ArmorStandPose 一致。
var armorStandPoseNBTNames = [6]string{"Head", "Body", "LeftArm", "RightArm", "LeftLeg", "RightLeg"}

// formatArmorStandPose 把六个姿态旋转编码成 ArmorStand NBT 的 Pose 复合值。
func formatArmorStandPose(pose [6][3]float32) string {
	var b strings.Builder
	var buf [32]byte
	b.Grow(128)
	b.WriteByte('{')
	for index, name := range armorStandPoseNBTNames {
		if index > 0 {
			b.WriteByte(',')
		}
		rotation := pose[index]
		b.WriteString(name)
		b.WriteString(":[")
		b.Write(strconv.AppendFloat(buf[:0], float64(rotation[0]), 'g', -1, 32))
		b.WriteByte(',')
		b.Write(strconv.AppendFloat(buf[:0], float64(rotation[1]), 'g', -1, 32))
		b.WriteByte(',')
		b.Write(strconv.AppendFloat(buf[:0], float64(rotation[2]), 'g', -1, 32))
		b.WriteByte(']')
	}
	b.WriteByte('}')
	return b.String()
}

// formatMobEquipment 把生物（Mannequin/ArmorStand）的 7 个装备槽编码成
// LivingEntity NBT 的 Equipment 复合值；空槽省略。
func formatMobEquipment(equipment [protocol.EquipmentSlotCount]item.Stack) string {
	var b strings.Builder
	var buf [64]byte
	wrote := false
	for slot, key := range mobEquipmentSlotNames {
		stack := equipment[slot]
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if !wrote {
			b.Grow(96)
			b.WriteByte('{')
			wrote = true
		} else {
			b.WriteByte(',')
		}
		b.WriteString(key)
		b.WriteString(":{id:")
		b.Write(strconv.AppendQuote(buf[:0], name))
		b.WriteString(",count:")
		b.Write(strconv.AppendInt(buf[:0], int64(stack.Count), 10))
		b.WriteByte('}')
	}
	if !wrote {
		return "{}"
	}
	b.WriteByte('}')
	return b.String()
}

func formatMannequinProfile(name string, uuid [16]byte, propertyLists ...[]profileProperty) string {
	var properties []profileProperty
	if len(propertyLists) > 0 {
		properties = propertyLists[0]
	}
	var b strings.Builder
	var buf [64]byte
	b.Grow(64)
	b.WriteByte('{')
	wrote := false
	if name != "" {
		b.WriteString("name:")
		b.Write(strconv.AppendQuote(buf[:0], name))
		wrote = true
	}
	if uuid != ([16]byte{}) {
		if wrote {
			b.WriteByte(',')
		}
		b.WriteString("id:")
		b.WriteString(uuidSNBT(uuid))
		wrote = true
	}
	if len(properties) > 0 {
		if wrote {
			b.WriteByte(',')
		}
		b.WriteString("properties:[")
		for i, property := range properties {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("{name:")
			b.Write(strconv.AppendQuote(buf[:0], property.Name))
			b.WriteString(",value:")
			b.Write(strconv.AppendQuote(buf[:0], property.Value))
			if property.Signature != "" {
				b.WriteString(",signature:")
				b.Write(strconv.AppendQuote(buf[:0], property.Signature))
			}
			b.WriteByte('}')
		}
		b.WriteByte(']')
	}
	b.WriteByte('}')
	return b.String()
}

func formatDataStringMap(values map[string]string) string {
	if len(values) == 0 {
		return "{}"
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	var buf [64]byte
	b.Grow(2 + len(keys)*16)
	b.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(key)
		b.WriteByte(':')
		b.Write(strconv.AppendQuote(buf[:0], values[key]))
	}
	b.WriteByte('}')
	return b.String()
}

func formatCommandContainerItem(slot int, itemStack world.ContainerItem) string {
	var b strings.Builder
	var buf [64]byte
	b.Grow(48)
	b.WriteString("{Slot:")
	b.Write(strconv.AppendInt(buf[:0], int64(slot), 10))
	b.WriteString("b,")
	r2110AppendCommandItemStackFields(&b, &buf, stackFromContainer(itemStack))
	b.WriteByte('}')
	return b.String()
}

// formatCommandItemStack 把完整物品堆栈格式化为 /data 可读的 SNBT 复合值，
// 包含 id/count 与 Stack 可表达的组件（伤害/修复成本/名称/附魔/纹饰/药水）。
func formatCommandItemStack(stack item.Stack) string {
	if stack.IsEmpty() {
		return "{id:\"minecraft:air\",count:0}"
	}
	var b strings.Builder
	var buf [64]byte
	b.Grow(48)
	b.WriteByte('{')
	r2110AppendCommandItemStackFields(&b, &buf, stack)
	b.WriteByte('}')
	return b.String()
}

func r2110AppendCommandItemStackFields(b *strings.Builder, buf *[64]byte, stack item.Stack) {
	if stack.IsEmpty() {
		b.WriteString("id:\"minecraft:air\",count:0")
		return
	}
	name, _ := registry.ItemName(stack.ItemID)
	b.WriteString("id:")
	b.Write(strconv.AppendQuote(buf[:0], name))
	b.WriteString(",count:")
	b.Write(strconv.AppendInt(buf[:0], int64(stack.Count), 10))

	wroteComp := false
	openComp := func() {
		if !wroteComp {
			b.WriteString(",components:{")
			wroteComp = true
		} else {
			b.WriteByte(',')
		}
	}
	if stack.Damage > 0 {
		openComp()
		b.WriteString("minecraft:damage:")
		b.Write(strconv.AppendInt(buf[:0], int64(stack.Damage), 10))
	}
	if stack.RepairCost > 0 {
		openComp()
		b.WriteString("minecraft:repair_cost:")
		b.Write(strconv.AppendInt(buf[:0], int64(stack.RepairCost), 10))
	}
	if stack.CustomName != "" {
		openComp()
		b.WriteString("minecraft:custom_name:{text:")
		b.Write(strconv.AppendQuote(buf[:0], stack.CustomName))
		b.WriteByte('}')
	}
	if len(stack.Enchantments) > 0 {
		componentName := "minecraft:enchantments"
		if registry.HasStoredEnchantments(stack.ItemID) {
			componentName = "minecraft:stored_enchantments"
		}
		wroteEnch := false
		for _, ench := range stack.Enchantments {
			enchName, ok := registry.EnchantmentName(ench.ID)
			if !ok {
				continue
			}
			if !wroteEnch {
				openComp()
				b.WriteString(componentName)
				b.WriteString(":{levels:{")
				wroteEnch = true
			} else {
				b.WriteByte(',')
			}
			b.Write(strconv.AppendQuote(buf[:0], enchName))
			b.WriteByte(':')
			b.Write(strconv.AppendInt(buf[:0], int64(ench.Level), 10))
		}
		if wroteEnch {
			b.WriteString("}}")
		}
	}
	if stack.TrimPattern != "" && stack.TrimMaterial != "" {
		openComp()
		b.WriteString("minecraft:trim:{pattern:")
		b.Write(strconv.AppendQuote(buf[:0], stack.TrimPattern))
		b.WriteString(",material:")
		b.Write(strconv.AppendQuote(buf[:0], stack.TrimMaterial))
		b.WriteByte('}')
	}
	if stack.PotionID > 0 {
		potionNames := registry.SyncEntryNames("minecraft:potion")
		potionIndex := int(stack.PotionID - 1)
		if potionIndex >= 0 && potionIndex < len(potionNames) {
			openComp()
			b.WriteString("minecraft:potion_contents:{potion:")
			b.Write(strconv.AppendQuote(buf[:0], potionNames[potionIndex]))
			b.WriteByte('}')
		}
	}
	if wroteComp {
		b.WriteByte('}')
	}
}

func formatDataIntArray(values []int32) string {
	if len(values) == 0 {
		return "[I;]"
	}
	var b strings.Builder
	var buf [24]byte
	b.Grow(4 + len(values)*6)
	b.WriteString("[I;")
	for i, value := range values {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(strconv.AppendInt(buf[:0], int64(value), 10))
	}
	b.WriteByte(']')
	return b.String()
}

// signCommandData 把告示牌文本与运行时样式（color/glowing/waxed）格式化为
// /data get 可见的字段；messages 与 color/has_glowing_text 形状对齐原版
// SignText NBT。
func signCommandData(entity world.BlockEntity, blockName string, state signState) commandData {
	typeName := "minecraft:sign"
	if typeID, ok := signBlockEntityTypeID(blockName); ok {
		if name, ok := registry.StaticEntryName("minecraft:block_entity_type", typeID); ok {
			typeName = name
		}
	} else if entity.TypeID != 0 {
		if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
			typeName = name
		}
	}
	formatLines := func(lines [4]string) string {
		var b strings.Builder
		var buf [64]byte
		b.Grow(32)
		b.WriteByte('[')
		for i, line := range lines {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(strconv.AppendQuote(buf[:0], line))
		}
		b.WriteByte(']')
		return b.String()
	}
	formatSide := func(lines, filtered [4]string, meta signTextMeta) string {
		var b strings.Builder
		var buf [64]byte
		b.Grow(96)
		b.WriteString("{messages:")
		b.WriteString(formatLines(lines))
		if filtered != ([4]string{}) {
			b.WriteString(",filtered_messages:")
			b.WriteString(formatLines(filtered))
		}
		b.WriteString(",color:")
		b.Write(strconv.AppendQuote(buf[:0], signColorName(meta.color)))
		b.WriteString(",has_glowing_text:")
		b.WriteString(r2110BoolByteSNBT(meta.glowing))
		b.WriteByte('}')
		return b.String()
	}
	return commandData{fields: []commandDataField{
		{"id", strconv.Quote(typeName)},
		{"front_text", formatSide(entity.FrontText, entity.SignFrontFiltered, state.front)},
		{"back_text", formatSide(entity.BackText, entity.SignBackFiltered, state.back)},
		{"is_waxed", r2110BoolByteSNBT(state.waxed)},
	}}
}

func blockEntityData(entity world.BlockEntity) commandData {
	fields := make([]commandDataField, 0, 20)
	if entity.Empty() {
		return commandData{}
	}
	typeName := "minecraft:block_entity"
	if name, ok := registry.StaticEntryName("minecraft:block_entity_type", entity.TypeID); ok {
		typeName = name
	}
	fields = append(fields, commandDataField{"id", strconv.Quote(typeName)})
	if entity.BurnRemaining != 0 || entity.BurnTotal != 0 || entity.CookProgress != 0 || entity.CookTotal != 0 {
		fields = append(fields,
			commandDataField{"BurnTime", strconv.Itoa(int(entity.BurnRemaining))},
			commandDataField{"CookTime", strconv.Itoa(int(entity.CookProgress))},
			commandDataField{"CookTimeTotal", strconv.Itoa(int(entity.CookTotal))},
		)
	}
	if entity.BrewTime != 0 || entity.BrewFuel != 0 {
		fields = append(fields,
			commandDataField{"BrewTime", strconv.Itoa(int(entity.BrewTime))},
			commandDataField{"Fuel", strconv.Itoa(int(entity.BrewFuel))},
		)
	}
	if entity.TransferCooldown != 0 {
		fields = append(fields, commandDataField{"TransferCooldown", strconv.Itoa(int(entity.TransferCooldown))})
	}
	if entity.LecternPage != 0 || typeName == "minecraft:lectern" {
		fields = append(fields, commandDataField{"Page", strconv.Itoa(int(entity.LecternPage))})
	}
	if entity.CampfireCookProgress != [4]int32{} || entity.CampfireCookTotal != [4]int32{} || typeName == "minecraft:campfire" || typeName == "minecraft:soul_campfire" {
		fields = append(fields,
			commandDataField{"CookingTimes", formatDataIntArray(entity.CampfireCookProgress[:])},
			commandDataField{"CookingTotalTimes", formatDataIntArray(entity.CampfireCookTotal[:])},
		)
	}
	if entity.ChiseledBookshelfLastSlot != 0 || typeName == "minecraft:chiseled_bookshelf" {
		fields = append(fields, commandDataField{"last_interacted_slot", strconv.Itoa(int(entity.ChiseledBookshelfLastSlot))})
	}
	if len(entity.Bees) > 0 {
		var b strings.Builder
		var buf [24]byte
		b.Grow(len(entity.Bees) * 64)
		b.WriteByte('[')
		for i, bee := range entity.Bees {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString("{entity_data:{id:\"minecraft:bee\"},ticks_in_hive:")
			b.Write(strconv.AppendInt(buf[:0], int64(bee.TicksInHive), 10))
			b.WriteString(",min_ticks_in_hive:")
			b.Write(strconv.AppendInt(buf[:0], int64(bee.MinTicksInHive), 10))
			b.WriteByte('}')
		}
		b.WriteByte(']')
		fields = append(fields, commandDataField{"bees", b.String()})
	}
	if entity.PotDecorations != [4]int32{} {
		parts := make([]string, 0, 4)
		for _, id := range entity.PotDecorations {
			name, _ := registry.ItemName(id)
			parts = append(parts, strconv.Quote(name))
		}
		fields = append(fields, commandDataField{"pot_decorations", "[" + strings.Join(parts, ",") + "]"})
	}
	if entity.FrontText != [4]string{} {
		lines := make([]string, 0, 4)
		for _, line := range entity.FrontText {
			lines = append(lines, strconv.Quote(line))
		}
		fields = append(fields, commandDataField{"front_text", "{messages:[" + strings.Join(lines, ",") + "]}"})
	}
	if entity.BackText != [4]string{} {
		lines := make([]string, 0, 4)
		for _, line := range entity.BackText {
			lines = append(lines, strconv.Quote(line))
		}
		fields = append(fields, commandDataField{"back_text", "{messages:[" + strings.Join(lines, ",") + "]}"})
	}
	if len(entity.Items) > 0 {
		items := make([]string, 0, len(entity.Items))
		for slot, stack := range entity.Items {
			if stack.IsEmpty() {
				continue
			}
			items = append(items, formatCommandContainerItem(slot, stack))
		}
		if len(items) > 0 {
			fields = append(fields, commandDataField{"Items", "[" + strings.Join(items, ",") + "]"})
		}
		if typeName == "minecraft:lectern" && len(entity.Items) > 0 && !entity.Items[0].IsEmpty() {
			fields = append(fields, commandDataField{"Book", formatCommandContainerItem(0, entity.Items[0])})
		}
		if typeName == "minecraft:jukebox" && len(entity.Items) > 0 && !entity.Items[0].IsEmpty() {
			fields = append(fields, commandDataField{"RecordItem", formatCommandContainerItem(0, entity.Items[0])})
		}
	}
	if entity.ProfileName != "" || entity.ProfileUUID != ([16]byte{}) || len(entity.ProfileProperties) > 0 {
		parts := make([]string, 0, 3)
		if entity.ProfileName != "" {
			parts = append(parts, "name:"+strconv.Quote(entity.ProfileName))
		}
		if entity.ProfileUUID != ([16]byte{}) {
			parts = append(parts, "id:"+uuidSNBT(entity.ProfileUUID))
		}
		if len(entity.ProfileProperties) > 0 {
			props := make([]string, 0, len(entity.ProfileProperties))
			for _, property := range entity.ProfileProperties {
				entry := "name:" + strconv.Quote(property.Name) + ",value:" + strconv.Quote(property.Value)
				if property.Signature != "" {
					entry += ",signature:" + strconv.Quote(property.Signature)
				}
				props = append(props, "{"+entry+"}")
			}
			parts = append(parts, "properties:["+strings.Join(props, ",")+"]")
		}
		fields = append(fields, commandDataField{"profile", "{" + strings.Join(parts, ",") + "}"})
	}
	if entity.SpawnerEntity != "" || entity.SpawnerDelay != 0 || entity.SpawnerMinDelay != 0 || entity.SpawnerMaxDelay != 0 || typeName == "minecraft:mob_spawner" {
		fields = append(fields,
			commandDataField{"Delay", strconv.Itoa(int(entity.SpawnerDelay))},
			commandDataField{"MinSpawnDelay", strconv.Itoa(int(entity.SpawnerMinDelay))},
			commandDataField{"MaxSpawnDelay", strconv.Itoa(int(entity.SpawnerMaxDelay))},
		)
		if entity.SpawnerEntity != "" {
			fields = append(fields, commandDataField{"SpawnData", "{entity:{id:" + strconv.Quote(entity.SpawnerEntity) + "}}"})
		}
	}
	if entity.GatewayExit != ([3]int{}) || entity.GatewayExact || typeName == "minecraft:end_gateway" {
		exact := "0b"
		if entity.GatewayExact {
			exact = "1b"
		}
		fields = append(fields,
			commandDataField{"ExactTeleport", exact},
			commandDataField{"exit_portal", r2110FormatIntArray3(entity.GatewayExit[0], entity.GatewayExit[1], entity.GatewayExit[2])},
		)
	}
	if entity.LootTable != "" {
		fields = append(fields, commandDataField{"LootTable", strconv.Quote(entity.LootTable)})
	}
	if entity.Command != "" {
		fields = append(fields, commandDataField{"Command", strconv.Quote(entity.Command)})
	}
	if entity.SuccessCount != 0 {
		fields = append(fields, commandDataField{"SuccessCount", strconv.Itoa(int(entity.SuccessCount))})
	}
	if entity.TrackOutput {
		fields = append(fields, commandDataField{"TrackOutput", "1b"})
	}
	if entity.CommandBlockPowered {
		fields = append(fields, commandDataField{"powered", "1b"})
	}
	if entity.CommandBlockAuto {
		fields = append(fields, commandDataField{"auto", "1b"})
	}
	return commandData{fields: fields}
}

func uuidSNBT(uuid [16]byte) string {
	var buf [64]byte
	out := append(buf[:0], "[I;"...)
	for i := 0; i < 4; i++ {
		if i > 0 {
			out = append(out, ',')
		}
		var value int32
		for j := 0; j < 4; j++ {
			value = value<<8 | int32(uuid[i*4+j])
		}
		out = strconv.AppendInt(out, int64(value), 10)
	}
	out = append(out, ']')
	return string(out)
}

func dimensionName(dim world.Dimension) string {
	switch dim {
	case world.DimensionNether:
		return "minecraft:the_nether"
	case world.DimensionEnd:
		return "minecraft:the_end"
	default:
		return "minecraft:overworld"
	}
}

func formatDataFloat3(x, y, z float64) string {
	var buf [96]byte
	out := append(buf[:0], '[')
	out = strconv.AppendFloat(out, x, 'f', -1, 64)
	out = append(out, ',')
	out = strconv.AppendFloat(out, y, 'f', -1, 64)
	out = append(out, ',')
	out = strconv.AppendFloat(out, z, 'f', -1, 64)
	out = append(out, ']')
	return string(out)
}

func formatDataFloat(value float32) string {
	return strconv.FormatFloat(float64(value), 'f', -1, 32)
}

func boolByte(value bool) int {
	if value {
		return 1
	}
	return 0
}

func r2110BoolByteSNBT(value bool) string {
	if value {
		return "1b"
	}
	return "0b"
}

func r2110IntSuffix(value int64, suffix byte) string {
	var buf [24]byte
	out := strconv.AppendInt(buf[:0], value, 10)
	out = append(out, suffix)
	return string(out)
}

func r2110FormatPos3(x, y, z float64) string {
	var buf [96]byte
	out := append(buf[:0], '[')
	out = strconv.AppendFloat(out, x, 'f', 3, 64)
	out = append(out, ',')
	out = strconv.AppendFloat(out, y, 'f', 3, 64)
	out = append(out, ',')
	out = strconv.AppendFloat(out, z, 'f', 3, 64)
	out = append(out, ']')
	return string(out)
}

func r2110FormatSimpleItem(name string, count int32) string {
	var buf [96]byte
	out := append(buf[:0], "{id:"...)
	out = strconv.AppendQuote(out, name)
	out = append(out, ",count:"...)
	out = strconv.AppendInt(out, int64(count), 10)
	out = append(out, '}')
	return string(out)
}

func r2110FormatIntArray3(x, y, z int) string {
	var buf [64]byte
	out := append(buf[:0], "[I;"...)
	out = strconv.AppendInt(out, int64(x), 10)
	out = append(out, ',')
	out = strconv.AppendInt(out, int64(y), 10)
	out = append(out, ',')
	out = strconv.AppendInt(out, int64(z), 10)
	out = append(out, ']')
	return string(out)
}
