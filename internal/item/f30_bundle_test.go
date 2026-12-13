//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import "testing"

// 收纳袋按内容列表下标取出的测试（F30）。
//
// 原版依据：1.21.11 BundleContents.Mutable 的列表首项是最后存入的条目，
// 选中条目按列表下标访问；BundleTakeAt 只提供下标语义，选中状态由服务器
// 保存（Server.handleSelectBundleItem）。未验证：真实客户端
// ServerboundSelectBundleItemPacket 的下标映射（协议层未解析该包）。

const f30BundleTestItemName = "minecraft:bundle"

// f30BundleTestStack 返回指定注册名与数量的堆栈。
func f30BundleTestStack(t *testing.T, name string, count int32) Stack {
	t.Helper()
	stack, err := FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// TestF30BundleTakeAtIndexSelectsEntry 验证 BundleTakeAt 按下标取出选中条目
// 的一件：其余条目保持原位置、取空后条目被移除、越界/负数/空条目不修改内容，
// 以及 BundleTake 等价于下标 0（最后存入）。
func TestF30BundleTakeAtIndexSelectsEntry(t *testing.T) {
	bundle := f30BundleTestStack(t, f30BundleTestItemName, 1)
	dirt := f30BundleTestStack(t, "minecraft:dirt", 2)
	stone := f30BundleTestStack(t, "minecraft:stone", 1)
	filled := bundle.WithBundleContents([]Stack{stone, dirt})

	// 下标 1 = 泥土（后存入的条目在下标 1；下标 0 是最后存入的石头）。
	got, taken, ok := filled.BundleTakeAt(1)
	if !ok {
		t.Fatal("BundleTakeAt(1) 应成功")
	}
	if !taken.Equal(f30BundleTestStack(t, "minecraft:dirt", 1)) {
		t.Fatalf("取出 = %+v，期望 1 个泥土", taken)
	}
	items, valid := got.BundleContents()
	if !valid || len(items) != 2 || !items[0].Equal(stone) || items[1].Count != 1 {
		t.Fatalf("取出后的内容 = %+v，期望 [石头, 1 个泥土]", items)
	}

	// 越界与负数下标不修改内容。
	for _, index := range []int{-1, 2, 99} {
		unchanged, _, ok := filled.BundleTakeAt(index)
		if ok {
			t.Fatalf("BundleTakeAt(%d) 应失败", index)
		}
		if !unchanged.Equal(filled) {
			t.Fatalf("BundleTakeAt(%d) 失败了却修改了收纳袋", index)
		}
	}

	// 空条目（count=0）不可取出，也不影响其它下标。
	withEmpty := bundle.WithBundleContents([]Stack{{}, stone})
	if _, _, ok := withEmpty.BundleTakeAt(0); ok {
		t.Fatal("空条目不应可取出")
	}
	_, taken, ok = withEmpty.BundleTakeAt(1)
	if !ok || !taken.Equal(stone) {
		t.Fatalf("下标 1 取出 = %+v（ok=%v），期望 1 个石头", taken, ok)
	}

	// BundleTake 等价于下标 0：取出后条目消失，空内容移除组件。
	last, taken, ok := filled.BundleTake()
	if !ok || !taken.Equal(stone) {
		t.Fatalf("BundleTake = %+v（ok=%v），期望 1 个石头", taken, ok)
	}
	lastItems, valid := last.BundleContents()
	if !valid || len(lastItems) != 1 || !lastItems[0].Equal(dirt) {
		t.Fatalf("BundleTake 后内容 = %+v，期望 [2 个泥土]", lastItems)
	}
	emptied, _, ok := bundle.WithBundleContents([]Stack{stone}).BundleTake()
	if !ok {
		t.Fatal("取唯一一件应成功")
	}
	if _, present := emptied.Component(ComponentBundleContents); present {
		t.Fatal("取空后应移除 bundle_contents 组件")
	}

	// 空收纳袋与损坏负载都不能取出。
	if _, _, ok := bundle.BundleTakeAt(0); ok {
		t.Fatal("空收纳袋不应可取出")
	}
	broken := bundle.WithComponent(ComponentBundleContents, []byte{2, 1})
	if _, _, ok := broken.BundleTakeAt(0); ok {
		t.Fatal("损坏的 bundle_contents 不应可取出")
	}
	if unchanged, _, ok := broken.BundleTakeAt(1); ok || !unchanged.Equal(broken) {
		t.Fatal("损坏负载应保持 ok=false 且不修改")
	}
}
