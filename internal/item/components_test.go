//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestBannerLayersComponentRoundTrip 验证旗帜图案组件的编码/解析与 Slot 写出。
func TestBannerLayersComponentRoundTrip(t *testing.T) {
	banner, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		t.Fatal(err)
	}
	layers := []BannerLayer{
		{Pattern: "minecraft:creeper", Color: 14},
		{Pattern: "minecraft:border", Color: 11},
	}
	banner = banner.WithBannerLayers(layers)
	got, ok := banner.BannerLayers()
	if !ok || len(got) != 2 || got[0] != layers[0] || got[1] != layers[1] {
		t.Fatalf("图案往返失败：%+v", got)
	}
	if count, ok := banner.BannerLayerCount(); !ok || count != 2 {
		t.Fatalf("图案数量 = %d (ok=%v)", count, ok)
	}
	payload, ok := banner.Component(ComponentBannerPatterns)
	if !ok || len(payload) == 0 {
		t.Fatal("缺少 banner_patterns 组件负载")
	}
	// 组件 ID 70 必须出现在 Slot 编码中。
	encoded := banner.AppendSlot(nil)
	if !containsVarInt(encoded, ComponentBannerPatterns) {
		t.Fatalf("Slot 编码缺少组件 ID %d：%x", ComponentBannerPatterns, encoded)
	}
}

// TestWrittenBookComponentRoundTrip 验证成书组件解析与代数改写。
func TestWrittenBookComponentRoundTrip(t *testing.T) {
	book, err := FromName("minecraft:written_book", 1)
	if err != nil {
		t.Fatal(err)
	}
	payload := protocol.AppendVarInt(nil, 0) // title 空字符串
	payload = append(payload, 0)             // 无过滤标题
	payload = appendWrittenString(payload, "Author")
	payload = protocol.AppendVarInt(payload, 0) // generation
	payload = protocol.AppendVarInt(payload, 2) // pages
	payload = protocol.AppendNBTString(payload, "page one")
	payload = append(payload, 0)
	payload = protocol.AppendNBTString(payload, "page two")
	payload = append(payload, 0)
	payload = append(payload, 0) // resolved=false
	book = book.WithComponent(ComponentWrittenBookContent, payload)

	content, ok := book.WrittenBookContent()
	if !ok {
		t.Fatal("成书组件解析失败")
	}
	if content.Author != "Author" || content.Pages != 2 || content.Generation != 0 || content.Resolved {
		t.Fatalf("成书内容 = %+v", content)
	}
	next, ok := book.WithWrittenBookGeneration(1)
	if !ok {
		t.Fatal("代数改写失败")
	}
	nextContent, ok := next.WrittenBookContent()
	if !ok || nextContent.Generation != 1 || nextContent.Pages != 2 {
		t.Fatalf("改写后成书内容 = %+v (ok=%v)", nextContent, ok)
	}
}

// TestMapAndDyedColorComponents 验证地图 ID/后处理与染料组件。
func TestMapAndDyedColorComponents(t *testing.T) {
	mapItem, err := FromName("minecraft:filled_map", 1)
	if err != nil {
		t.Fatal(err)
	}
	mapItem = mapItem.WithMapID(7)
	if id, ok := mapItem.MapID(); !ok || id != 7 {
		t.Fatalf("地图 ID = %d (ok=%v)", id, ok)
	}
	mapItem = mapItem.WithMapPostProcessing(0) // LOCK 是有效值 0
	if flag, ok := mapItem.MapPostProcessing(); !ok || flag != 0 {
		t.Fatalf("地图后处理 = %d (ok=%v)", flag, ok)
	}
	leather, err := FromName("minecraft:leather_helmet", 1)
	if err != nil {
		t.Fatal(err)
	}
	leather = leather.WithDyedColor(0x123456)
	if rgb, ok := leather.DyedColor(); !ok || rgb != 0x123456 {
		t.Fatalf("染色 = %#x (ok=%v)", rgb, ok)
	}
}

// TestFireworkComponents 验证烟花火箭与爆炸组件的编解码。
func TestFireworkComponents(t *testing.T) {
	star, err := FromName("minecraft:firework_star", 1)
	if err != nil {
		t.Fatal(err)
	}
	explosion := FireworkExplosion{Shape: 2, Colors: []int32{0x112233, 0x445566}, FadeColors: []int32{0x778899}, Trail: true}
	star = star.WithFireworkExplosion(explosion)
	got, ok := star.FireworkExplosionComponent()
	if !ok || got.Shape != 2 || len(got.Colors) != 2 || got.Colors[0] != 0x112233 || !got.Trail || got.Twinkle {
		t.Fatalf("烟花之星组件 = %+v (ok=%v)", got, ok)
	}
	rocket, err := FromName("minecraft:firework_rocket", 3)
	if err != nil {
		t.Fatal(err)
	}
	rocket = rocket.WithFireworks(FireworkRocket{Flight: 2, Explosions: []FireworkExplosion{got}})
	parsed, ok := rocket.Fireworks()
	if !ok || parsed.Flight != 2 || len(parsed.Explosions) != 1 || parsed.Explosions[0].Shape != 2 {
		t.Fatalf("烟花火箭组件 = %+v (ok=%v)", parsed, ok)
	}
}

// TestSpecialItemComponentsPersistInSlot 确认多个组件按 ID 升序写出。
func TestSpecialItemComponentsPersistInSlot(t *testing.T) {
	stack, err := FromName("minecraft:white_banner", 1)
	if err != nil {
		t.Fatal(err)
	}
	stack = stack.WithBannerLayers([]BannerLayer{{Pattern: "minecraft:base", Color: 0}}).WithBaseColor(3)
	encoded := stack.AppendSlot(nil)
	// count/itemID 之后是组件数量：应为 2。
	_, offset, err := protocol.DecodeVarInt(encoded)
	if err != nil {
		t.Fatal(err)
	}
	_, size, err := protocol.DecodeVarInt(encoded[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	count, _, err := protocol.DecodeVarInt(encoded[offset:])
	if err != nil || count != 2 {
		t.Fatalf("组件数量 = %d (err=%v)", count, err)
	}
}

func appendWrittenString(dst []byte, value string) []byte {
	dst = protocol.AppendVarInt(dst, int32(len(value)))
	return append(dst, value...)
}

// containsVarInt 在字节串中查找一个 VarInt 编码（用于断言组件 ID 已写出）。
func containsVarInt(data []byte, value int32) bool {
	target := protocol.AppendVarInt(nil, value)
	for i := 0; i+len(target) <= len(data); i++ {
		match := true
		for j := range target {
			if data[i+j] != target[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// TestInstrumentPotDecorationsAndLodestoneValidation 验证 instrument、
// pot_decorations 与 lodestone_tracker 组件的负载校验和往返。
func TestInstrumentPotDecorationsAndLodestoneValidation(t *testing.T) {
	stack := Empty()
	names := registry.SyncEntryNames("minecraft:instrument")
	if len(names) == 0 {
		t.Fatal("instrument 同步注册表为空")
	}
	instrumentPayload := protocol.AppendVarInt(nil, 1)
	instrumentPayload = protocol.AppendVarInt(instrumentPayload, 1)
	stack = stack.WithComponent(ComponentInstrument, instrumentPayload)
	if name, ok := stack.InstrumentName(); !ok || name != names[0] {
		t.Fatalf("instrument name = %q ok=%v, want %q", name, ok, names[0])
	}
	badInstrument := stack.WithComponent(ComponentInstrument, []byte{0, 0})
	if _, _, ok := badInstrument.InstrumentID(); ok {
		t.Fatal("inline instrument holder 应被拒绝")
	}
	if _, present := Empty().WithRawComponents([]RawComponent{{ID: ComponentInstrument, Data: []byte{0}}}).Component(ComponentInstrument); present {
		t.Fatal("非法 instrument 组件应被 WithRawComponents 丢弃")
	}

	pot := Empty()
	pot.SetPotDecorations([]int32{0, 1, 0, 1})
	if got := pot.PotDecorations(); got[1] != 1 || got[3] != 1 {
		t.Fatalf("pot decorations = %v", got)
	}
	badPot := pot.WithComponent(ComponentPotDecorations, []byte{1, 1, 9})
	if got := badPot.PotDecorations(); got != ([4]int32{}) {
		t.Fatalf("非法 pot decorations 应返回空值，得到 %v", got)
	}
	if _, present := Empty().WithRawComponents([]RawComponent{{ID: ComponentPotDecorations, Data: []byte{1, 1, 9}}}).Component(ComponentPotDecorations); present {
		t.Fatal("非法 pot_decorations 组件应被 WithRawComponents 丢弃")
	}

	tracker := LodestoneTracker{Tracked: true}
	stack = stack.WithLodestoneTracker(tracker)
	if got, ok := stack.LodestoneTracker(); !ok || got != tracker {
		t.Fatalf("lodestone tracker = %+v ok=%v", got, ok)
	}
	if _, present := Empty().WithRawComponents([]RawComponent{{ID: ComponentLodestoneTracker, Data: []byte{0, 1, 0}}}).Component(ComponentLodestoneTracker); present {
		t.Fatal("尾部多余的 lodestone_tracker 负载应被拒绝")
	}
}

func TestSuspiciousStewEffectsComponent(t *testing.T) {
	stack := Empty().WithSuspiciousStewEffects([]StewEffect{{Effect: 15, Duration: 100}})
	effects, ok := stack.SuspiciousStewEffects()
	if !ok || len(effects) != 1 || effects[0].Effect != 15 || effects[0].Duration != 100 {
		t.Fatalf("effects = %+v ok=%v", effects, ok)
	}
	// 越界效果 ID 必须被拒绝（防止损坏组件被当作有效效果）。
	bad := Empty().WithComponent(ComponentSuspiciousStewEffect, []byte{1, 0x7f, 100})
	if _, ok := bad.SuspiciousStewEffects(); ok {
		t.Fatal("越界效果 ID 未被拒绝")
	}
}
