//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import "testing"

func TestPlayerProfileComponentRoundTrip(t *testing.T) {
	stack, err := FromName("minecraft:player_head", 1)
	if err != nil {
		t.Fatal(err)
	}
	var uuid [16]byte
	for i := range uuid {
		uuid[i] = byte(i + 1)
	}
	want := PlayerProfile{
		Name: "Steve", UUID: uuid,
		Properties: []ProfileProperty{{Name: "textures", Value: "abc", Signature: "sig"}},
	}
	stack = stack.WithPlayerProfile(want)
	got, present, ok := stack.PlayerProfile()
	if !present || !ok {
		t.Fatalf("profile present=%v ok=%v", present, ok)
	}
	if got.Name != want.Name || got.UUID != want.UUID || len(got.Properties) != 1 ||
		got.Properties[0] != want.Properties[0] {
		t.Fatalf("profile = %+v, want %+v", got, want)
	}
	// 编码 slot 后组件仍按 ID 68 存在于 raw components 中。
	slot := stack.AppendSlot(nil)
	if len(slot) == 0 {
		t.Fatal("empty slot encoding")
	}
	// 非法负载被 ParseProfilePayload 拒绝且 raw 组件过滤。
	bad := stack.WithComponent(ComponentProfile, []byte{1, 2, 3})
	if _, present, ok := bad.PlayerProfile(); !present || ok {
		t.Fatalf("bad profile present=%v ok=%v, want present=true ok=false", present, ok)
	}
	sanitized := Stack{ItemID: stack.ItemID, Count: 1}.WithRawComponents([]RawComponent{{ID: ComponentProfile, Data: []byte{1, 2, 3}}})
	if _, exists := sanitized.Component(ComponentProfile); exists {
		t.Fatal("invalid profile payload should be rejected by WithRawComponents")
	}
}

func TestPlayerProfilePartialWithoutUUID(t *testing.T) {
	profile := PlayerProfile{Name: "Alex", Properties: []ProfileProperty{{Name: "textures", Value: "v"}}}
	payload := AppendProfilePayload(nil, profile)
	got, ok := ParseProfilePayload(payload)
	if !ok || got.Name != "Alex" || got.UUID != ([16]byte{}) || len(got.Properties) != 1 {
		t.Fatalf("partial profile = %+v ok=%v", got, ok)
	}
}
