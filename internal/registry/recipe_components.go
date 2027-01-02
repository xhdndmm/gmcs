//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
)

// RecipeEnchantment 是配方结果组件中的一条附魔记录（附魔注册表 ID + 等级）。
type RecipeEnchantment struct {
	ID    int32
	Level int32
}

// ResultComponents 保存配方产物 result.components 中解析出的常用原版 1.21.11 组件。
//
// 仅包含 gmcs 物品模型（internal/item）完整支持并能序列化到网络槽位与存档的组件；
// 未支持的组件键由 ParseRecipeResultComponents 明确返回错误，不静默忽略。
type ResultComponents struct {
	StewEffects               []StewEffect
	CustomName                string
	Damage                    int32
	HasDamage                 bool
	RepairCost                int32
	HasRepairCost             bool
	PotionID                  int32 // 1-based（0 表示未设置；N>0 对应药水注册表 ID N-1）
	DyedColor                 int32
	HasDyedColor              bool
	OminousBottleAmplifier    int32
	HasOminousBottleAmplifier bool
	TrimMaterial              string
	TrimPattern               string
	Enchantments              []RecipeEnchantment
}

// IsEmpty 判断结果组件是否未携带任何字段。
func (c *ResultComponents) IsEmpty() bool {
	if c == nil {
		return true
	}
	return len(c.StewEffects) == 0 &&
		c.CustomName == "" &&
		!c.HasDamage &&
		!c.HasRepairCost &&
		c.PotionID == 0 &&
		!c.HasDyedColor &&
		!c.HasOminousBottleAmplifier &&
		c.TrimMaterial == "" &&
		c.TrimPattern == "" &&
		len(c.Enchantments) == 0
}

func normalizeComponentKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if strings.IndexByte(name, ':') < 0 {
		return "minecraft:" + name
	}
	return name
}

// ParseRecipeResultComponents 解析 1.21.11 配方 JSON 中的 result.components 对象。
// 空输入或 "{}" 返回 (nil, nil)；遇到不支持的组件键或非法值时返回明确错误。
func ParseRecipeResultComponents(raw json.RawMessage) (*ResultComponents, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || (len(trimmed) == 2 && trimmed[0] == '{' && trimmed[1] == '}') || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err != nil {
		return nil, fmt.Errorf("parse recipe result components: %w", err)
	}
	if len(rawMap) == 0 {
		return nil, nil
	}
	// 按键排序保证确定性错误顺序。
	keys := make([]string, 0, len(rawMap))
	for k := range rawMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := &ResultComponents{}
	for _, rawKey := range keys {
		key := normalizeComponentKey(rawKey)
		val := rawMap[rawKey]
		switch key {
		case "minecraft:suspicious_stew_effects":
			var entries []struct {
				ID       string `json:"id"`
				Duration int32  `json:"duration"`
			}
			if err := json.Unmarshal(val, &entries); err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			for _, e := range entries {
				effectName := normalizeComponentKey(e.ID)
				effectID, ok := MobEffectIDs[effectName]
				if !ok {
					return nil, fmt.Errorf("unknown suspicious_stew_effects id %q", e.ID)
				}
				if e.Duration < 0 {
					return nil, fmt.Errorf("negative suspicious_stew_effects duration %d", e.Duration)
				}
				out.StewEffects = append(out.StewEffects, StewEffect{Effect: effectID, Duration: e.Duration})
			}

		case "minecraft:custom_name":
			name, err := parseRecipeCustomName(val)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			out.CustomName = name

		case "minecraft:damage":
			var dmg int32
			if err := json.Unmarshal(val, &dmg); err != nil || dmg < 0 {
				return nil, fmt.Errorf("invalid %s value", key)
			}
			out.Damage = dmg
			out.HasDamage = true

		case "minecraft:repair_cost":
			var cost int32
			if err := json.Unmarshal(val, &cost); err != nil || cost < 0 {
				return nil, fmt.Errorf("invalid %s value", key)
			}
			out.RepairCost = cost
			out.HasRepairCost = true

		case "minecraft:potion_contents":
			potionName, err := parseRecipePotionContents(val)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			pid, ok := PotionIDByName(potionName)
			if !ok || pid < 0 || pid == math.MaxInt32 {
				return nil, fmt.Errorf("unknown potion %q", potionName)
			}
			out.PotionID = pid + 1

		case "minecraft:dyed_color":
			rgb, err := parseRecipeDyedColor(val)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			out.DyedColor = rgb & 0xFFFFFF
			out.HasDyedColor = true

		case "minecraft:ominous_bottle_amplifier":
			var amp int32
			if err := json.Unmarshal(val, &amp); err != nil || amp < 0 || amp > 4 {
				return nil, fmt.Errorf("invalid %s value (want 0..4)", key)
			}
			out.OminousBottleAmplifier = amp
			out.HasOminousBottleAmplifier = true

		case "minecraft:trim":
			var trim struct {
				Material string `json:"material"`
				Pattern  string `json:"pattern"`
			}
			if err := json.Unmarshal(val, &trim); err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			mat := normalizeComponentKey(trim.Material)
			pat := normalizeComponentKey(trim.Pattern)
			if _, ok := TrimMaterialID(mat); !ok {
				return nil, fmt.Errorf("unknown trim material %q", trim.Material)
			}
			if _, ok := TrimPatternID(pat); !ok {
				return nil, fmt.Errorf("unknown trim pattern %q", trim.Pattern)
			}
			out.TrimMaterial = mat
			out.TrimPattern = pat

		case "minecraft:enchantments":
			enchants, err := parseRecipeEnchantments(val)
			if err != nil {
				return nil, fmt.Errorf("parse %s: %w", key, err)
			}
			out.Enchantments = enchants

		default:
			return nil, fmt.Errorf("unsupported recipe result component %q", rawKey)
		}
	}
	if out.IsEmpty() {
		return nil, nil
	}
	return out, nil
}

func parseRecipeCustomName(raw json.RawMessage) (string, error) {
	var plain string
	if err := json.Unmarshal(raw, &plain); err == nil {
		// 原版 1.21.11 JSON 文本组件可能以嵌套 JSON 字符串或纯字符串形式出现。
		trimmed := strings.TrimSpace(plain)
		if strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}") {
			var obj struct {
				Text string `json:"text"`
			}
			if err := json.Unmarshal([]byte(trimmed), &obj); err == nil && obj.Text != "" {
				return obj.Text, nil
			}
		}
		if plain == "" {
			return "", fmt.Errorf("empty custom_name")
		}
		return plain, nil
	}
	var obj struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.Text != "" {
		return obj.Text, nil
	}
	return "", fmt.Errorf("custom_name must be string or text object")
}

func parseRecipePotionContents(raw json.RawMessage) (string, error) {
	var plain string
	if err := json.Unmarshal(raw, &plain); err == nil {
		if strings.TrimSpace(plain) == "" {
			return "", fmt.Errorf("empty potion id")
		}
		return plain, nil
	}
	var obj struct {
		Potion string `json:"potion"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && strings.TrimSpace(obj.Potion) != "" {
		return obj.Potion, nil
	}
	return "", fmt.Errorf("potion_contents requires potion id")
}

func parseRecipeDyedColor(raw json.RawMessage) (int32, error) {
	var rgb int32
	if err := json.Unmarshal(raw, &rgb); err == nil {
		return rgb, nil
	}
	var obj struct {
		RGB *int32 `json:"rgb"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.RGB != nil {
		return *obj.RGB, nil
	}
	return 0, fmt.Errorf("dyed_color must be int or {rgb: int}")
}

func parseRecipeEnchantments(raw json.RawMessage) ([]RecipeEnchantment, error) {
	var rawLevels map[string]int32
	if err := json.Unmarshal(raw, &rawLevels); err != nil {
		var wrapped struct {
			Levels map[string]int32 `json:"levels"`
		}
		if err2 := json.Unmarshal(raw, &wrapped); err2 != nil || len(wrapped.Levels) == 0 {
			return nil, fmt.Errorf("enchantments must be map[id]level or {levels: map[id]level}")
		}
		rawLevels = wrapped.Levels
	}
	if len(rawLevels) == 0 {
		return nil, nil
	}
	out := make([]RecipeEnchantment, 0, len(rawLevels))
	for name, level := range rawLevels {
		if level <= 0 || level > 255 {
			return nil, fmt.Errorf("invalid enchantment level %d for %q", level, name)
		}
		id, ok := EnchantmentID(normalizeComponentKey(name))
		if !ok {
			return nil, fmt.Errorf("unknown enchantment %q", name)
		}
		out = append(out, RecipeEnchantment{ID: id, Level: level})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
