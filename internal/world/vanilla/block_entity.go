//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
)

// GeneratedItem 是生成阶段方块实体容器中的一个物品。
// 只保留注册名和数量；组件数据由接线层按需转换。
type GeneratedItem struct {
	Name  string
	Count int
}

// GeneratedBee 是蜂箱/蜂巢中的一只蜜蜂。与原版 BeehiveBlockEntity.BeeData
// 一致：ticks_in_hive 是已停留 tick，min_ticks_in_hive 是允许离开前的下限。
type GeneratedBee struct {
	TicksInHive    int
	MinTicksInHive int
}

// GeneratedBlockEntity 是结构模板中携带的方块实体初始数据。
// Data 保留原始 NBT，便于以后接入刷怪笼、告示牌等类型。
type GeneratedBlockEntity struct {
	Type      string
	Items     []GeneratedItem
	LootTable string
	// 刷怪笼数据（结构模板中的 SpawnData/Delay/MinSpawnDelay/MaxSpawnDelay）。
	SpawnerEntity   string
	SpawnerDelay    int
	SpawnerMinDelay int
	SpawnerMaxDelay int
	// 告示牌文本（front_text/back_text 的 messages，已去掉 JSON 引号）。
	FrontText [4]string
	BackText  [4]string
	// 告示牌过滤后文本（front_text/back_text 的 filtered_messages；缺失时为零值）。
	SignFrontFiltered [4]string
	SignBackFiltered  [4]string
	// 告示牌样式：颜色 0–15（white…black）、荧光文本与蜡封。
	// HasSignStyle 表示模板 NBT 显式提供了 color/has_glowing_text/is_waxed。
	HasSignStyle     bool
	SignFrontColor   uint8
	SignFrontGlowing bool
	SignBackColor    uint8
	SignBackGlowing  bool
	SignWaxed        bool
	// 命令方块模板携带的命令（Command 字段）。
	Command string
	// Bees 是蜂箱/蜂巢内的蜜蜂（BeehiveDecorator 生成）。
	Bees []GeneratedBee
	Data nbtCompound
}

// blockEntityBlock 报告方块名是否为需要生成初始数据的方块实体。
func blockEntityBlock(name string) bool {
	switch name {
	case "minecraft:chest", "minecraft:trapped_chest", "minecraft:barrel",
		"minecraft:dispenser", "minecraft:dropper", "minecraft:hopper",
		"minecraft:furnace", "minecraft:blast_furnace", "minecraft:smoker",
		"minecraft:brewing_stand", "minecraft:spawner", "minecraft:sign",
		"minecraft:hanging_sign", "minecraft:lectern", "minecraft:beehive",
		"minecraft:bee_nest", "minecraft:jukebox", "minecraft:decorated_pot",
		"minecraft:crafter", "minecraft:chiseled_bookshelf", "minecraft:end_gateway",
		"minecraft:brushable_block", "minecraft:command_block",
		"minecraft:repeating_command_block", "minecraft:chain_command_block":
		return true
	}
	// 模板中的告示牌使用具体木材变体（oak_sign / spruce_hanging_sign 等）。
	return strings.HasSuffix(name, "_sign")
}

// generatedBlockEntityFromNBT 从结构模板方块 NBT 中解析方块实体初始数据。
func generatedBlockEntityFromNBT(name string, data nbtCompound) (GeneratedBlockEntity, bool) {
	if data == nil || !blockEntityBlock(name) {
		return GeneratedBlockEntity{}, false
	}
	entity := GeneratedBlockEntity{Type: name, LootTable: ""}
	if table, ok := nbtStringValue(data["LootTable"]); ok && table != "" {
		entity.LootTable = qualify(table)
	}
	if rawItems, ok := data["Items"].([]any); ok && len(rawItems) > 0 {
		entity.Items = make([]GeneratedItem, 0, len(rawItems))
		for _, raw := range rawItems {
			item, ok := nbtCompoundValue(raw)
			if !ok {
				continue
			}
			itemName, _ := nbtStringValue(item["id"])
			if itemName == "" {
				continue
			}
			count := 1
			if value, ok := item["count"].(int8); ok {
				count = int(value)
			} else if value, ok := item["Count"].(int8); ok {
				count = int(value)
			} else if value, ok := item["count"].(int32); ok {
				count = int(value)
			} else if value, ok := item["Count"].(int32); ok {
				count = int(value)
			}
			if count <= 0 {
				continue
			}
			entity.Items = append(entity.Items, GeneratedItem{Name: qualify(itemName), Count: count})
		}
	}
	if name == "minecraft:spawner" {
		if spawnData, ok := nbtCompoundValue(data["SpawnData"]); ok {
			if spawnEntity, ok := nbtCompoundValue(spawnData["entity"]); ok {
				entity.SpawnerEntity, _ = nbtStringValue(spawnEntity["id"])
				entity.SpawnerEntity = qualify(entity.SpawnerEntity)
			}
		}
		entity.SpawnerDelay = nbtIntValue(data["Delay"])
		entity.SpawnerMinDelay = nbtIntValue(data["MinSpawnDelay"])
		entity.SpawnerMaxDelay = nbtIntValue(data["MaxSpawnDelay"])
	}
	if name == "minecraft:command_block" || name == "minecraft:repeating_command_block" ||
		name == "minecraft:chain_command_block" {
		entity.Command, _ = nbtStringValue(data["Command"])
	}
	if strings.HasSuffix(name, "_sign") || name == "minecraft:sign" || name == "minecraft:hanging_sign" {
		entity.FrontText = signMessages(data, "front_text")
		entity.BackText = signMessages(data, "back_text")
		entity.SignFrontFiltered = signMessagesField(data, "front_text", "filtered_messages")
		entity.SignBackFiltered = signMessagesField(data, "back_text", "filtered_messages")
		frontColor, frontGlowing, frontHasColor, frontHasGlow := signTextStyle(data, "front_text")
		backColor, backGlowing, backHasColor, backHasGlow := signTextStyle(data, "back_text")
		waxed, hasWaxed := nbtByteBool(data["is_waxed"])
		entity.HasSignStyle = frontHasColor || frontHasGlow || backHasColor || backHasGlow || hasWaxed
		entity.SignFrontColor = frontColor
		entity.SignFrontGlowing = frontGlowing
		entity.SignBackColor = backColor
		entity.SignBackGlowing = backGlowing
		entity.SignWaxed = waxed
	}
	entity.Data = data
	return entity, true
}

var signColorNames = [16]string{
	"white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
	"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black",
}

func nbtByteBool(value any) (bool, bool) {
	switch v := value.(type) {
	case int8:
		return v != 0, true
	case uint8:
		return v != 0, true
	case bool:
		return v, true
	default:
		return false, false
	}
}

func r1701SignColorID(name string) (uint8, bool) {
	switch name {
	case "white":
		return 0, true
	case "orange":
		return 1, true
	case "magenta":
		return 2, true
	case "light_blue":
		return 3, true
	case "yellow":
		return 4, true
	case "lime":
		return 5, true
	case "pink":
		return 6, true
	case "gray":
		return 7, true
	case "light_gray":
		return 8, true
	case "cyan":
		return 9, true
	case "purple":
		return 10, true
	case "blue":
		return 11, true
	case "brown":
		return 12, true
	case "green":
		return 13, true
	case "red":
		return 14, true
	case "black":
		return 15, true
	default:
		return 0, false
	}
}

// signTextStyle 读取告示牌一侧的 color 与 has_glowing_text。缺省颜色为黑色
// （原版 SignText.DEFAULT_COLOR / DyeColor.BLACK，ID 15）。
func signTextStyle(data nbtCompound, side string) (color uint8, glowing, hasColor, hasGlow bool) {
	color = 15
	text, ok := nbtCompoundValue(data[side])
	if !ok {
		return color, false, false, false
	}
	if raw, ok := nbtStringValue(text["color"]); ok {
		hasColor = true
		if id, matched := r1701SignColorID(raw); matched {
			color = id
		} else {
			name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "minecraft:")
			if id, matched := r1701SignColorID(name); matched {
				color = id
			}
		}
	}
	if value, ok := nbtByteBool(text["has_glowing_text"]); ok {
		hasGlow = true
		glowing = value
	}
	return color, glowing, hasColor, hasGlow
}

// signMessages 读取告示牌一侧的 4 行文本。模板 NBT 里的 messages 是文本组件：
// 1.21 模板写 NBT compound（{text:...}），早期数据写 JSON 字符串，两种都解析。
func signMessages(data nbtCompound, side string) [4]string {
	return signMessagesField(data, side, "messages")
}

// signMessagesField 读取一侧文本 compound 中指定列表字段的 4 行展示文本。
func signMessagesField(data nbtCompound, side, field string) [4]string {
	var result [4]string
	text, ok := nbtCompoundValue(data[side])
	if !ok {
		return result
	}
	messages, ok := text[field].([]any)
	if !ok {
		return result
	}
	for index := 0; index < len(messages) && index < 4; index++ {
		switch message := messages[index].(type) {
		case string:
			result[index] = decodeTextComponent(message)
		case nbtCompound:
			result[index] = plainTextComponent(message)
		}
	}
	return result
}

// plainTextComponent 取 NBT 文本组件的展示文本：text 字段加 extra 子组件
// （原版 Component.getString 的拼接语义）。translate/score 等高级组件类型与
// 样式不处理，告示牌模板只使用 text/extra。
func plainTextComponent(component nbtCompound) string {
	return plainTextComponentDepth(component, 0)
}

func plainTextComponentDepth(component nbtCompound, depth int) string {
	if depth > 8 {
		return ""
	}
	text, _ := nbtStringValue(component["text"])
	extra, _ := component["extra"].([]any)
	if len(extra) == 0 {
		return text
	}
	var builder strings.Builder
	builder.WriteString(text)
	for _, raw := range extra {
		child, ok := nbtCompoundValue(raw)
		if !ok {
			continue
		}
		builder.WriteString(plainTextComponentDepth(child, depth+1))
	}
	return builder.String()
}

// SetBlockEntity 设置生成区块中的方块实体；越界坐标忽略。
func (c *GeneratedChunk) SetBlockEntity(x, y, z int, entity GeneratedBlockEntity) {
	inRange := c.InRange(x, y, z)
	if c.captureEntities != nil && (!c.captureOutside || !inRange) {
		c.captureEntities[[3]int{x, y, z}] = entity
	}
	if !inRange {
		return
	}
	if c.blockEntities == nil {
		c.blockEntities = make(map[[3]int]GeneratedBlockEntity)
	}
	c.blockEntities[[3]int{x, y, z}] = entity
}

// BlockEntityAt 返回生成区块中坐标处的方块实体。
func (c *GeneratedChunk) BlockEntityAt(x, y, z int) (GeneratedBlockEntity, bool) {
	entity, ok := c.blockEntities[[3]int{x, y, z}]
	return entity, ok
}

// ForEachBlockEntity 遍历生成区块中的方块实体；按写入 map 的顺序，调用方
// 不应依赖顺序。
func (c *GeneratedChunk) ForEachBlockEntity(fn func(x, y, z int, entity GeneratedBlockEntity)) {
	for pos, entity := range c.blockEntities {
		fn(pos[0], pos[1], pos[2], entity)
	}
}

// blockEntityTypeName 规范化模板中的方块实体 id，避免早期数据缺少命名空间。
func blockEntityTypeName(name string) string {
	if strings.Contains(name, ":") {
		return name
	}
	return "minecraft:" + name
}

// decodeTextComponent 把告示牌 JSON 文本组件压缩为可展示文本；支持常见的
// {"text":"..."} 与纯字符串。原版完整组件保留在模板 Data 中。
func decodeTextComponent(raw string) string {
	if len(raw) == 0 {
		return ""
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) == 0 {
		return raw
	}
	switch trimmed[0] {
	case '"':
		var text string
		if json.Unmarshal([]byte(trimmed), &text) == nil {
			return text
		}
	case '{':
		var component struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(trimmed), &component) == nil {
			return component.Text
		}
	}
	return raw
}
