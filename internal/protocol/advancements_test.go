//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// Update Advancements（0x80）的字节级布局：reset、added（AdvancementHolder
// -> Identifier + Advancement：optional parent、optional display、requirements
// 条件组、sends_telemetry_event）、removed、progress（条件名 + optional
// epoch 毫秒 Instant）、showAdvancements。字段顺序与官方
// ClientboundUpdateAdvancementsPacket.write 一致。
func TestClientboundLayoutUpdateAdvancements(t *testing.T) {
	packet := EncodeUpdateAdvancements(false,
		[]AdvancementHolderEntry{{
			ID:     "test:child",
			Parent: "test:root",
			Display: &AdvancementDisplay{
				TitleNBT:       AppendNBTString(nil, "子进度"),
				DescriptionNBT: AppendNBTString(nil, "子描述"),
				IconItemID:     42,
				IconCount:      2,
				Background:     "minecraft:textures/block/stone.png",
				Frame:          AdvancementFrameGoal,
				ShowToast:      true,
				Hidden:         true,
				X:              1.5,
				Y:              -2.25,
			},
			Requirements:        [][]string{{"a"}, {"b", "c"}},
			SendsTelemetryEvent: true,
		}},
		[]string{"test:old"},
		[]AdvancementProgressEntry{{
			AdvancementID: "test:child",
			Criteria: []AdvancementCriterionProgress{
				{Name: "a", Obtained: true, ObtainedAtMillis: 1700000000000},
				{Name: "b"},
			},
		}},
		true,
	)
	c := newPacketLayout(t, "update_advancements", packet)
	c.varInt("packet id", 0x80)
	c.boolean("reset", false)
	c.varInt("added count", 1)
	c.text("advancement id", "test:child")
	c.boolean("has parent", true)
	c.text("parent", "test:root")
	c.boolean("has display", true)
	c.nbtText("title", "子进度")
	c.nbtText("description", "子描述")
	c.varInt("icon count", 2)
	c.varInt("icon item id", 42)
	c.varInt("icon added components", 0)
	c.varInt("icon removed components", 0)
	c.varInt("frame", AdvancementFrameGoal)
	c.varInt("display flags", 1|2|4) // background + show_toast + hidden
	c.text("background", "minecraft:textures/block/stone.png")
	c.float32("x", 1.5)
	c.float32("y", -2.25)
	c.varInt("requirements count", 2)
	c.varInt("group 0 count", 1)
	c.text("group 0 criterion", "a")
	c.varInt("group 1 count", 2)
	c.text("group 1 criterion 0", "b")
	c.text("group 1 criterion 1", "c")
	c.boolean("sends telemetry event", true)
	c.varInt("removed count", 1)
	c.text("removed id", "test:old")
	c.varInt("progress count", 1)
	c.text("progress advancement id", "test:child")
	c.varInt("criteria count", 2)
	c.text("criterion 0 name", "a")
	c.boolean("criterion 0 obtained", true)
	c.int64("criterion 0 obtained at", 1700000000000)
	c.text("criterion 1 name", "b")
	c.boolean("criterion 1 obtained", false)
	c.boolean("show advancements", true)
	c.end()
}
