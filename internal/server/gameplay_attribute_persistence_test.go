//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// TestPlayerAttributePersistenceRoundTrip 验证基础值与修饰符经
// players.json 的持久化格式往返后保持不变。
func TestPlayerAttributePersistenceRoundTrip(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrMaxHealth, 30)
	player.setAttributeBase(attrAttackDamage, 5)
	if err := player.addAttributeModifier(attrMaxHealth, attributeModifier{
		ID: "boost", Name: "测试加成", Amount: 2, Operation: attributeAdd,
	}); err != nil {
		t.Fatal(err)
	}
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID: "sharp", Amount: 0.5, Operation: attributeMultiplyBase,
	}); err != nil {
		t.Fatal(err)
	}

	record := playerRecordFromSession(player)
	if len(record.Attributes) != 2 {
		t.Fatalf("持久化属性数量 = %d, want 2：%+v", len(record.Attributes), record.Attributes)
	}
	data, err := json.Marshal(playerFile{Players: []playerRecord{record}})
	if err != nil {
		t.Fatal(err)
	}
	raw := string(data)
	if !strings.Contains(raw, `"attributes":[`) ||
		!strings.Contains(raw, `"operation":"multiply_base"`) ||
		!strings.Contains(raw, `"id":"max_health"`) {
		t.Fatalf("持久化 JSON 形状不符合预期：%s", raw)
	}

	var decoded playerFile
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Players) != 1 {
		t.Fatalf("往返后玩家记录数量 = %d, want 1", len(decoded.Players))
	}
	var restored session
	restored.applyPlayerRecord(decoded.Players[0])
	// (30 + 2) = 32。
	if got := restored.attributeValue(attrMaxHealth); got != 32 {
		t.Fatalf("恢复后的 max_health = %v, want 32", got)
	}
	// 5 * (1 + 0.5) = 7.5。
	if got := restored.attributeValue(attrAttackDamage); got != 7.5 {
		t.Fatalf("恢复后的 attack_damage = %v, want 7.5", got)
	}
	restored.stateMu.Lock()
	modifiers := append([]attributeModifier(nil), restored.attributeInstanceLocked(attrMaxHealth).Modifiers...)
	restored.stateMu.Unlock()
	if len(modifiers) != 1 || modifiers[0].ID != "boost" || modifiers[0].Name != "测试加成" ||
		modifiers[0].Operation != attributeAdd {
		t.Fatalf("恢复后的修饰符 = %+v, want id=boost name=测试加成 operation=add", modifiers)
	}
}

// TestPlayerAttributePersistenceOldRecordWithoutField 验证旧 players.json
// 不含 attributes 字段时仍能加载，并全部使用默认属性值。
func TestPlayerAttributePersistenceOldRecordWithoutField(t *testing.T) {
	const content = `{"players":[{"uuid":"00000000000000000000000000000001","name":"Old",` +
		`"dimension":"minecraft:overworld","x":0,"y":64,"z":0,"health":20,"food":20,` +
		`"game_mode":"survival"}]}`
	var file playerFile
	if err := json.Unmarshal([]byte(content), &file); err != nil {
		t.Fatalf("旧 players.json 解析失败：%v", err)
	}
	if len(file.Players) != 1 {
		t.Fatalf("旧 players.json 玩家数量 = %d, want 1", len(file.Players))
	}
	var player session
	player.applyPlayerRecord(file.Players[0])
	player.stateMu.Lock()
	hasAttributes := len(player.attributes) != 0
	player.stateMu.Unlock()
	if hasAttributes {
		t.Fatal("旧记录不应创建属性表")
	}
	cases := []struct {
		id   attributeID
		want float64
	}{
		{attrMaxHealth, 20},
		{attrMovementSpeed, 0.1},
		{attrAttackDamage, 1},
		{attrArmor, 0},
		{attrArmorToughness, 0},
	}
	for _, tc := range cases {
		if got := player.attributeValue(tc.id); got != tc.want {
			t.Fatalf("旧记录属性 %d = %v, want %v", tc.id, got, tc.want)
		}
	}
	if data, err := json.Marshal(file.Players[0]); err != nil || strings.Contains(string(data), `"attributes"`) {
		t.Fatalf("空属性不应写入 JSON：%s（err=%v）", data, err)
	}
}

// TestPlayerAttributePersistenceIgnoresUnknownNames 验证未知属性名被忽略，
// 已知属性仍按存档恢复。
func TestPlayerAttributePersistenceIgnoresUnknownNames(t *testing.T) {
	record := playerRecord{Attributes: []storedAttribute{
		{ID: "max_health", Base: 24},
		{ID: "bogus_attribute", Base: 5},
	}}
	var player session
	player.applyPlayerRecord(record)
	if got := player.attributeValue(attrMaxHealth); got != 24 {
		t.Fatalf("恢复后的 max_health = %v, want 24", got)
	}
	player.stateMu.Lock()
	count := len(player.attributes)
	player.stateMu.Unlock()
	if count != 1 {
		t.Fatalf("恢复的属性数量 = %d, want 1（未知属性应被忽略）", count)
	}
}

// TestPlayerAttributePersistenceIgnoresInvalidModifiers 验证未知结算方式
// 与空修饰符 ID 被忽略，不影响同一属性上的合法修饰符。
func TestPlayerAttributePersistenceIgnoresInvalidModifiers(t *testing.T) {
	record := playerRecord{Attributes: []storedAttribute{{
		ID:   "attack_damage",
		Base: 5,
		Modifiers: []storedAttributeModifier{
			{ID: "bad-operation", Amount: 10, Operation: "explode"},
			{ID: "", Amount: 3, Operation: "add"},
			{ID: "good", Amount: 3, Operation: "add"},
		},
	}}}
	var player session
	player.applyPlayerRecord(record)
	if got := player.attributeValue(attrAttackDamage); got != 8 {
		t.Fatalf("恢复后的 attack_damage = %v, want 8", got)
	}
	player.stateMu.Lock()
	count := len(player.attributeInstanceLocked(attrAttackDamage).Modifiers)
	player.stateMu.Unlock()
	if count != 1 {
		t.Fatalf("恢复的修饰符数量 = %d, want 1", count)
	}
}

// TestPlayerAttributePersistenceRejectsNonFiniteValues 验证 NaN/Inf 基础值
// 或修饰符数值在落盘前被丢弃（JSON 无法表示非有限数值）。
func TestPlayerAttributePersistenceRejectsNonFiniteValues(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrMaxHealth, math.NaN())
	player.setAttributeBase(attrAttackDamage, 4)
	for _, modifier := range []attributeModifier{
		{ID: "nan", Amount: math.NaN(), Operation: attributeAdd},
		{ID: "inf", Amount: math.Inf(1), Operation: attributeMultiplyTotal},
	} {
		if err := player.addAttributeModifier(attrAttackDamage, modifier); err == nil {
			t.Fatalf("非有限修饰符 %q 应被 addAttributeModifier 拒绝", modifier.ID)
		}
	}
	record := playerRecordFromSession(player)
	for i := range record.Attributes {
		if record.Attributes[i].ID == "attack_damage" {
			record.Attributes[i].Modifiers = append(record.Attributes[i].Modifiers,
				storedAttributeModifier{ID: "nan", Amount: math.NaN(), Operation: "add_value"},
				storedAttributeModifier{ID: "inf", Amount: math.Inf(1), Operation: "add_multiplied_total"},
			)
		}
	}
	sanitizePlayerRecord(&record)
	if len(record.Attributes) != 1 || record.Attributes[0].ID != "attack_damage" {
		t.Fatalf("清理后的属性 = %+v, want 仅 attack_damage", record.Attributes)
	}
	if len(record.Attributes[0].Modifiers) != 0 {
		t.Fatalf("清理后的修饰符 = %+v, want 空", record.Attributes[0].Modifiers)
	}
	if _, err := json.Marshal(playerFile{Players: []playerRecord{record}}); err != nil {
		t.Fatalf("NaN/Inf 未被清理，序列化失败：%v", err)
	}
}

// TestPlayerAttributePersistenceMaxHealthClamp 验证恢复 max_health 时：
// 低于存档生命值则夹到新上限，高于存档生命值则不额外治疗。
func TestPlayerAttributePersistenceMaxHealthClamp(t *testing.T) {
	t.Run("lower clamps health", func(t *testing.T) {
		var player session
		player.applyPlayerRecord(playerRecord{
			Health:     20,
			Attributes: []storedAttribute{{ID: "max_health", Base: 10}},
		})
		if health, _, _ := player.healthStatus(); health != 10 {
			t.Fatalf("降低上限后的生命 = %v, want 10", health)
		}
		if got := player.maxHealth(); got != 10 {
			t.Fatalf("恢复后的最大生命 = %v, want 10", got)
		}
	})
	t.Run("higher does not heal", func(t *testing.T) {
		var player session
		player.applyPlayerRecord(playerRecord{
			Health:     15,
			Attributes: []storedAttribute{{ID: "max_health", Base: 30}},
		})
		if health, _, _ := player.healthStatus(); health != 15 {
			t.Fatalf("提高上限不应治疗：生命 = %v, want 15", health)
		}
		if got := player.maxHealth(); got != 30 {
			t.Fatalf("恢复后的最大生命 = %v, want 30", got)
		}
	})
}
