//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"testing"

	"gmcs/internal/protocol"
)

// 旗帜图案组件的编码/解析边界测试（F31）。
//
// 关注点：
//  1. WithBannerLayers / WithBaseColor 先校验后编码：非法值（未知图案名、颜色
//     越界、层数超限）不得写出截断负载——那样写出的组件无法再被解析，物品会
//     永久损坏；也不得删除已有的合法组件。
//  2. BannerLayerCount 与 BannerLayers 对同一个负载必须给出相同结论（共用
//     scanBannerLayers 的校验：层数上限、Holder 范围、颜色范围、尾部多余字节）。
//  3. 客户端提交（WithRawComponents）的无法解码的 banner_patterns / base_color
//     负载不落地：服务端不得把无法重新编码的组件保存或回发给客户端。
//
// 原版依据：banner_patterns 的负载为 VarInt 层数 + 每层（Holder<BannerPattern>
// 的 inline 形式 = 同步注册表 ID + 1，DyeColor 的 VarInt ID，0–15）。
// 未验证：真实客户端遇到越界颜色/层数时的具体表现（推断为组件解码失败）。

// f31BannerItemName 是测试用的旗帜物品注册名。
const f31BannerItemName = "minecraft:white_banner"

// f31BannerPattern 是全部测试共用的图案注册名（banner_pattern ID 4）。
const f31BannerPattern = "minecraft:creeper"

// f31BannerPatternHolder 是该图案的 inline Holder 编码值（注册表 ID + 1）。
const f31BannerPatternHolder int32 = 5

// f31BannerStack 返回指定注册名与数量的堆栈。
func f31BannerStack(t *testing.T, name string, count int32) Stack {
	t.Helper()
	stack, err := FromName(name, count)
	if err != nil {
		t.Fatalf("缺少物品 %s: %v", name, err)
	}
	return stack
}

// f31BannerTestLayers 构造 n 层图案（颜色 0–15 轮换，保证都在合法范围内）。
func f31BannerTestLayers(n int) []BannerLayer {
	layers := make([]BannerLayer, n)
	for i := range layers {
		layers[i] = BannerLayer{Pattern: f31BannerPattern, Color: int32(i % 16)}
	}
	return layers
}

// f31BannerTestPayload 手工编码一个 banner_patterns 负载：层数 + 每层
// (Holder, 颜色)；extra 追加在负载尾部，用于构造“尾部多余字节”的损坏负载。
func f31BannerTestPayload(layers int, holder, color int32, extra []byte) []byte {
	payload := protocol.AppendVarInt(nil, int32(layers))
	for i := 0; i < layers; i++ {
		payload = protocol.AppendVarInt(payload, holder)
		payload = protocol.AppendVarInt(payload, color)
	}
	return append(payload, extra...)
}

// TestF31BannerComponentWritersRejectInvalidValues 验证 WithBannerLayers /
// WithBaseColor 的校验顺序：非法图案名、越界颜色、负颜色与超过
// maxBannerPatternLayers 的层数都返回原堆栈（组件负载逐字节不变），不会写出
// “层数大于实际条目”的截断负载，也不会删掉已有的合法底色。
func TestF31BannerComponentWritersRejectInvalidValues(t *testing.T) {
	valid := f31BannerTestLayers(2)
	banner := f31BannerStack(t, f31BannerItemName, 1).WithBannerLayers(valid)
	before, ok := banner.Component(ComponentBannerPatterns)
	if !ok {
		t.Fatal("合法层数应写入 banner_patterns 组件")
	}

	cases := []struct {
		name   string
		layers []BannerLayer
	}{
		{name: "unknown-pattern", layers: []BannerLayer{{Pattern: "minecraft:not_a_pattern", Color: 1}}},
		{name: "color-above-max", layers: []BannerLayer{{Pattern: f31BannerPattern, Color: 16}}},
		{name: "color-negative", layers: []BannerLayer{{Pattern: f31BannerPattern, Color: -1}}},
		{name: "too-many-layers", layers: f31BannerTestLayers(maxBannerPatternLayers + 1)},
		{name: "second-layer-invalid", layers: []BannerLayer{{Pattern: f31BannerPattern, Color: 3}, {Pattern: f31BannerPattern, Color: 99}}},
	}
	for _, tc := range cases {
		got := banner.WithBannerLayers(tc.layers)
		if !got.Equal(banner) {
			t.Fatalf("%s: 非法层数修改了堆栈", tc.name)
		}
		payload, ok := got.Component(ComponentBannerPatterns)
		if !ok || string(payload) != string(before) {
			t.Fatalf("%s: 组件负载被改写：%x，期望 %x", tc.name, payload, before)
		}
		layers, ok := got.BannerLayers()
		if !ok || len(layers) != 2 || layers[0] != valid[0] || layers[1] != valid[1] {
			t.Fatalf("%s: 原有图案丢失：%+v (ok=%v)", tc.name, layers, ok)
		}
	}

	// 空堆栈（没有组件）遇到非法层数同样不应凭空写出组件。
	plain := f31BannerStack(t, f31BannerItemName, 1)
	invalid := plain.WithBannerLayers([]BannerLayer{{Pattern: f31BannerPattern, Color: 16}})
	if _, ok := invalid.Component(ComponentBannerPatterns); ok {
		t.Fatal("非法层数不应写入 banner_patterns 组件")
	}
	if !invalid.Equal(plain) {
		t.Fatal("非法层数不应修改堆栈")
	}

	// 空切片仍然移除组件（既有语义）。
	if _, ok := plain.WithBannerLayers(nil).Component(ComponentBannerPatterns); ok {
		t.Fatal("空层数切片应移除 banner_patterns 组件")
	}

	// base_color 与 banner_patterns 同一策略：非法颜色不删除已有的合法底色。
	colored := banner.WithBaseColor(4)
	if kept := colored.WithBaseColor(99); !kept.Equal(colored) {
		t.Fatalf("非法底色颜色删除了已有组件：%+v", kept)
	}
	if color, ok := colored.WithBaseColor(99).BaseColor(); !ok || color != 4 {
		t.Fatalf("非法底色颜色后的组件 = %d (ok=%v)，期望 4", color, ok)
	}
	if _, ok := plain.WithBaseColor(-1).Component(ComponentBaseColor); ok {
		t.Fatal("负底色颜色不应写入 base_color 组件")
	}
}

// TestF31BannerLayerAccessorsAgree 验证 BannerLayerCount 与 BannerLayers 对同一
// 负载结论一致：层数上限（64 含上限）、Holder 范围、颜色范围与尾部多余字节
// 都由同一套校验处理。
func TestF31BannerLayerAccessorsAgree(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
		want    int
		ok      bool
	}{
		{name: "single", payload: f31BannerTestPayload(1, f31BannerPatternHolder, 14, nil), want: 1, ok: true},
		{name: "empty-list", payload: f31BannerTestPayload(0, 0, 0, nil), want: 0, ok: true},
		{name: "at-cap", payload: f31BannerTestPayload(maxBannerPatternLayers, f31BannerPatternHolder, 1, nil), want: maxBannerPatternLayers, ok: true},
		{name: "over-cap", payload: f31BannerTestPayload(maxBannerPatternLayers+1, f31BannerPatternHolder, 1, nil)},
		{name: "inline-holder-zero", payload: f31BannerTestPayload(1, 0, 14, nil)},
		{name: "holder-out-of-registry", payload: f31BannerTestPayload(1, f31BannerPatternHolder+64, 14, nil)},
		{name: "color-out-of-range", payload: f31BannerTestPayload(1, f31BannerPatternHolder, 16, nil)},
		{name: "trailing-bytes", payload: f31BannerTestPayload(1, f31BannerPatternHolder, 14, []byte{0x00})},
		{name: "truncated", payload: []byte{0x02, 0x05, 0x0e}},
	}
	for _, tc := range cases {
		stack := f31BannerStack(t, f31BannerItemName, 1).WithComponent(ComponentBannerPatterns, tc.payload)
		count, countOK := stack.BannerLayerCount()
		layers, layersOK := stack.BannerLayers()
		if countOK != tc.ok || layersOK != tc.ok {
			t.Fatalf("%s: count ok=%v layers ok=%v，期望都是 %v", tc.name, countOK, layersOK, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if count != int32(tc.want) || len(layers) != tc.want {
			t.Fatalf("%s: 层数 = %d/%d，期望 %d", tc.name, count, len(layers), tc.want)
		}
	}

	// 组件缺失时两个访问器都视为“0 层且合法”。
	empty := f31BannerStack(t, f31BannerItemName, 1)
	if count, ok := empty.BannerLayerCount(); !ok || count != 0 {
		t.Fatalf("缺少组件时层数 = %d (ok=%v)", count, ok)
	}
	if layers, ok := empty.BannerLayers(); !ok || len(layers) != 0 {
		t.Fatalf("缺少组件时图案 = %+v (ok=%v)", layers, ok)
	}
}

// TestF31BannerRawComponentsDropUndecodableBannerData 验证客户端提交的旗帜组件
// 在落地时校验：无法解码的 banner_patterns（越界颜色、超限层数、截断）与越界
// base_color 被丢弃，合法负载与其他组件照常保留。
func TestF31BannerRawComponentsDropUndecodableBannerData(t *testing.T) {
	validLayers := f31BannerTestPayload(1, f31BannerPatternHolder, 14, nil)
	stack := f31BannerStack(t, f31BannerItemName, 1).WithRawComponents([]RawComponent{
		{ID: ComponentBannerPatterns, Data: validLayers},
		{ID: ComponentBaseColor, Data: protocol.AppendVarInt(nil, 3)},
	})
	layers, ok := stack.BannerLayers()
	if !ok || len(layers) != 1 || layers[0].Pattern != f31BannerPattern || layers[0].Color != 14 {
		t.Fatalf("合法 banner_patterns 未保留：%+v (ok=%v)", layers, ok)
	}
	if color, ok := stack.BaseColor(); !ok || color != 3 {
		t.Fatalf("合法 base_color 未保留：%d (ok=%v)", color, ok)
	}

	dropped := []struct {
		name     string
		entry    RawComponent
		absentID int32
	}{
		{name: "color-out-of-range", entry: RawComponent{ID: ComponentBannerPatterns, Data: f31BannerTestPayload(1, f31BannerPatternHolder, 20, nil)}, absentID: ComponentBannerPatterns},
		{name: "over-cap", entry: RawComponent{ID: ComponentBannerPatterns, Data: f31BannerTestPayload(maxBannerPatternLayers+1, f31BannerPatternHolder, 1, nil)}, absentID: ComponentBannerPatterns},
		{name: "truncated", entry: RawComponent{ID: ComponentBannerPatterns, Data: []byte{0x01, 0x05}}, absentID: ComponentBannerPatterns},
		{name: "base-color-out-of-range", entry: RawComponent{ID: ComponentBaseColor, Data: protocol.AppendVarInt(nil, 16)}, absentID: ComponentBaseColor},
	}
	for _, tc := range dropped {
		got := f31BannerStack(t, f31BannerItemName, 1).WithRawComponents([]RawComponent{tc.entry})
		if _, ok := got.Component(tc.absentID); ok {
			t.Fatalf("%s: 非法负载不应落地（组件 %d 仍存在）", tc.name, tc.absentID)
		}
		if layers, ok := got.BannerLayers(); !ok || len(layers) != 0 {
			t.Fatalf("%s: 丢弃非法负载后应视为无图案：%+v (ok=%v)", tc.name, layers, ok)
		}
	}

	// 非旗帜组件不受影响（避免把校验扩大到其他组件类型）。
	customModelData := []byte{0x00, 0x00, 0x00, 0x00}
	kept := f31BannerStack(t, f31BannerItemName, 1).WithRawComponents([]RawComponent{
		{ID: 17, Data: customModelData},
	})
	if payload, ok := kept.Component(17); !ok || string(payload) != string(customModelData) {
		t.Fatalf("custom_model_data 未保留：%x (ok=%v)", payload, ok)
	}
}
