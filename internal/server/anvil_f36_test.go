//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"slices"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// f36AnvilQuickMoveBacking 是 quickMoveAreaWhole 单元测试用的最小槽位层
// （只提供内容访问；CanPlace/SlotLimit 走默认规则）。
type f36AnvilQuickMoveBacking struct {
	slots []item.Stack
}

func (b *f36AnvilQuickMoveBacking) SlotCount() int { return len(b.slots) }

func (b *f36AnvilQuickMoveBacking) Get(index int) item.Stack { return b.slots[index] }

func (b *f36AnvilQuickMoveBacking) Set(index int, stack item.Stack) { b.slots[index] = stack }

func (b *f36AnvilQuickMoveBacking) Supported(int) bool { return true }

// TestF36AnvilEnchantingLapisPayment 验证附魔台青金石支付判定
// （原版 dif.clickMenuButton：材料槽为空或数量不足且非创造模式时拒绝；
// ItemStack.a(int, Player)：创造模式不消耗）。
func TestF36AnvilEnchantingLapisPayment(t *testing.T) {
	lapis := testStack(t, "minecraft:lapis_lazuli", 2)
	if enchantingCanPayLapis(item.Empty(), 1, false) {
		t.Fatal("空青金石槽在生存模式应拒绝附魔")
	}
	if enchantingCanPayLapis(lapis, 3, false) {
		t.Fatal("青金石不足应拒绝附魔")
	}
	if !enchantingCanPayLapis(lapis, 2, false) {
		t.Fatal("青金石恰好足够应允许附魔")
	}
	if !enchantingCanPayLapis(item.Empty(), 3, true) {
		t.Fatal("创造模式应豁免青金石数量校验")
	}

	if got := enchantingConsumeLapis(lapis, 2, false); !got.IsEmpty() {
		t.Fatalf("生存模式消耗 2 个后应清空：%+v", got)
	}
	if got := enchantingConsumeLapis(lapis, 1, false); got.Count != 1 {
		t.Fatalf("生存模式消耗 1 个后应剩 1 个：%+v", got)
	}
	if got := enchantingConsumeLapis(lapis, 2, true); got.Count != 2 {
		t.Fatalf("创造模式不应消耗青金石：%+v", got)
	}
}

// TestF36AnvilEnchantingCreativeLapis 验证创造模式附魔台的青金石支付：
// 原版 ItemStack.a(int, Player) 在创造模式不消耗材料，但附魔仍照常执行。
func TestF36AnvilEnchantingCreativeLapis(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F36Creative")
	defer conn.Close()

	player := activeSession(t, instance, "F36Creative")
	player.setGameMode(uint8(config.GameModeCreative))
	player.setEnchantmentSeed(123456789)
	player.giveExperienceLevels(10)

	ex, ey, ez := chestPositions(t, instance)
	placeBlockAt(t, instance, ex, ey, ez, enchantingTableName)
	sendUseItemOn(t, conn, ex, ey, ez, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	expectEnchantingProperties(t, conn, windowID, [3]int16{0, 0, 0})

	// 直接写入服务器侧状态并重算选项（固定种子下选项 2 成本为 4）。
	state := player.getEnchanting()
	if state == nil {
		t.Fatal("附魔台窗口状态缺失")
	}
	sword := testStack(t, "minecraft:diamond_sword", 1)
	lapis := testStack(t, "minecraft:lapis_lazuli", 3)
	state.setInput(enchantingInputSlot, sword)
	state.setInput(enchantingLapisSlot, lapis)
	instance.refreshEnchantingOptions(state)
	state.mu.Lock()
	cost := state.costs[2]
	state.mu.Unlock()
	if cost != 4 {
		t.Fatalf("选项 2 成本 = %d, want 4", cost)
	}

	sendContainerButtonClick(t, conn, windowID, 2)
	// 创造模式不扣等级：首个包就是输入槽的附魔结果。
	if _, _, slot, stack := setContainerSlotStack(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerSlot)); slot != enchantingInputSlot || len(stack.Enchantments) == 0 {
		t.Fatalf("输入槽应获得附魔：slot=%d stack=%+v", slot, stack)
	}
	if _, _, slot, stack := setContainerSlotStack(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerSlot)); slot != enchantingLapisSlot || stack.Count != 3 {
		t.Fatalf("创造模式青金石应保持 3 个：slot=%d stack=%+v", slot, stack)
	}
	expectEnchantingProperties(t, conn, windowID, [3]int16{})
	expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
}

// TestF36AnvilDamageChanceRoll 验证铁砧损坏判定使用原版 nextFloat() < 0.12
// 的 24 位随机数边界（而不是取模近似）。
func TestF36AnvilDamageChanceRoll(t *testing.T) {
	const unit = float64(1 << 24) // nextFloat 的 24 位精度
	if !anvilDamageRollHits(0) || !anvilDamageRollHits(2013265/unit) {
		t.Fatal("小于 0.12 的掷骰应命中损坏")
	}
	if anvilDamageRollHits(2013266/unit) || anvilDamageRollHits(0.999999) {
		t.Fatal("大于等于 0.12 的掷骰不应命中损坏")
	}
}

// TestF36AnvilEnchantingBookTransmute 验证普通书转附魔书保留组件补丁
// （原版 ItemStack.transmuteCopy 只替换物品类型，组件与数量保留）。
func TestF36AnvilEnchantingBookTransmute(t *testing.T) {
	book := testStack(t, "minecraft:book", 3)
	book.CustomName = "Tome"
	book.RepairCost = 7
	book = book.WithComponent(item.ComponentMapID, protocol.AppendVarInt(nil, 9))

	out := enchantingTransmuteBook(book)
	enchantedBookID, err := registry.ItemID("minecraft:enchanted_book")
	if err != nil {
		t.Fatal(err)
	}
	if out.ItemID != enchantedBookID || out.Count != 3 {
		t.Fatalf("转化结果 = 物品 %d/数量 %d, want %d/3", out.ItemID, out.Count, enchantedBookID)
	}
	if out.CustomName != "Tome" || out.RepairCost != 7 {
		t.Fatalf("自定义名/累积惩罚未保留：%+v", out)
	}
	wantComponent := protocol.AppendVarInt(nil, 9)
	gotComponent, ok := out.Component(item.ComponentMapID)
	if !ok || !bytes.Equal(gotComponent, wantComponent) {
		t.Fatalf("原始组件未保留：%x/%v, want %x", gotComponent, ok, wantComponent)
	}
}

// TestF36AnvilClearRawCustomName 验证复合文本 custom_name（保存在原始组件中）
// 的清空与替换：原版按组件存在性判定并 remove(CUSTOM_NAME)，不区分文本形状。
func TestF36AnvilClearRawCustomName(t *testing.T) {
	sword := testStack(t, "minecraft:diamond_sword", 1)
	// 复合文本负载（NBT compound）无法解析为 CustomName 专用字段，保留原始组件。
	sword = sword.WithComponent(anvilCustomNameComponentID, []byte{0x0a, 0x00, 0x00, 0x00})
	if !anvilHasCustomName(sword) {
		t.Fatal("复合文本 custom_name 应被识别为已命名")
	}

	res := computeAnvilResult(sword, item.Empty(), "", true, false)
	if res.result.IsEmpty() || res.cost != 1 || !res.onlyRenaming {
		t.Fatalf("清空复合名称应产生 1 级纯重命名结果：cost=%d only=%v result=%+v", res.cost, res.onlyRenaming, res.result)
	}
	if res.result.CustomName != "" {
		t.Fatalf("CustomName 应清空：%q", res.result.CustomName)
	}
	if _, ok := res.result.Component(anvilCustomNameComponentID); ok {
		t.Fatal("清空名称应移除原始 custom_name 组件")
	}

	renamed := computeAnvilResult(sword, item.Empty(), "Excalibur", true, false)
	if renamed.result.CustomName != "Excalibur" || renamed.cost != 1 {
		t.Fatalf("复合名称应可被替换：%+v", renamed.result)
	}
	if _, ok := renamed.result.Component(anvilCustomNameComponentID); ok {
		t.Fatal("替换名称后不应保留旧原始组件")
	}
}

// TestF36AnvilResultQuickMoveWhole 验证结果槽 Shift 点击的整栈语义：
// quickMoveArea 的部分并入若未整栈成功必须回滚，否则会出现“背包已收到
// 部分结果、输入槽却未消耗”的复制。
func TestF36AnvilResultQuickMoveWhole(t *testing.T) {
	backing := &f36AnvilQuickMoveBacking{slots: make([]item.Stack, anvilSlots)}
	stone := testStack(t, "minecraft:stone", 2)
	sword := testStack(t, "minecraft:diamond_sword", 1)
	makeWorking := func(stoneCount int32) []item.Stack {
		working := make([]item.Stack, anvilSlots)
		working[3] = testStack(t, "minecraft:stone", stoneCount)
		for slot := 4; slot < anvilSlots; slot++ {
			working[slot] = sword
		}
		return working
	}

	// 同类堆叠只差 1 格、其余槽位都被不同物品占满：整栈失败且工作副本不变。
	working := makeWorking(63)
	before := slices.Clone(working)
	if quickMoveAreaWhole(backing, working, stone, 3, anvilSlots, true) {
		t.Fatal("只放得下 1 个时整栈移动应失败")
	}
	if !item.EqualStacks(before, working) {
		t.Fatalf("整栈失败后工作副本不应变化：%+v", working[3])
	}

	// 同类堆叠差 2 格：整栈成功。
	working = makeWorking(62)
	if !quickMoveAreaWhole(backing, working, stone, 3, anvilSlots, true) {
		t.Fatal("整栈可放下时应成功")
	}
	if working[3].Count != 64 {
		t.Fatalf("同类堆叠应补满 64：%d", working[3].Count)
	}
}
