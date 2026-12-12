//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"strings"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 书与笔 / 成书组件测试（F31）。
//
// 原版依据：1.21.11 的 WritableBookContent（Filterable<String> 页列表）与
// WrittenBookContent（Filterable<String> 标题、作者、代数、
// Filterable<Component> 页列表、resolved）StreamCodec；签名逻辑对应
// ServerGamePacketListenerImpl.handleEditBook 的 title 分支。
// 未验证：真实客户端发来的过滤文本（filtered）与富文本页；本实现只保留
// 原始文本，解析时跳过 filtered 变体。

// f31BookTestStack 返回指定注册名与数量的堆栈。
func f31BookTestStack(t *testing.T, name string, count int32) Stack {
	t.Helper()
	stack, err := FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// f31BookTestContainsVarInt 在字节串中查找一个 VarInt 编码。
func f31BookTestContainsVarInt(data []byte, value int32) bool {
	target := protocol.AppendVarInt(nil, value)
	for i := 0; i+len(target) <= len(data); i++ {
		matched := true
		for j := range target {
			if data[i+j] != target[j] {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

// TestF31BookWritableContentComponent 验证书与笔页组件的编码/解析与边界：
// 空页列表移除组件、损坏/超页数负载被拒绝、Slot 编码携带组件 ID 52。
func TestF31BookWritableContentComponent(t *testing.T) {
	if ComponentWritableBookContent != 52 {
		t.Fatalf("writable_book_content 组件 ID = %d, want 52", ComponentWritableBookContent)
	}
	book := f31BookTestStack(t, "minecraft:writable_book", 1)
	pages := []string{"first page", "第二页\nwith newline"}
	book = book.WithWritableBookPages(pages)

	got, ok := book.WritableBookPages()
	if !ok || len(got) != len(pages) || got[0] != pages[0] || got[1] != pages[1] {
		t.Fatalf("书与笔页 = %+v (ok=%v), want %+v", got, ok, pages)
	}
	if count, ok := book.BookPageCount(); !ok || count != 2 {
		t.Fatalf("BookPageCount = %d (ok=%v), want 2", count, ok)
	}
	if encoded := book.AppendSlot(nil); !f31BookTestContainsVarInt(encoded, ComponentWritableBookContent) {
		t.Fatalf("Slot 编码缺少 writable_book_content 组件：%x", encoded)
	}

	empty := book.WithWritableBookPages(nil)
	if _, present := empty.Component(ComponentWritableBookContent); present {
		t.Fatal("空页列表应移除 writable_book_content 组件")
	}
	if count, ok := empty.BookPageCount(); !ok || count != 0 {
		t.Fatalf("无组件 BookPageCount = %d (ok=%v), want 0", count, ok)
	}

	truncated := book.WithComponent(ComponentWritableBookContent, []byte{1, 5})
	if _, ok := truncated.WritableBookPages(); ok {
		t.Fatal("截断的 writable_book_content 不应解析成功")
	}
	if _, ok := truncated.BookPageCount(); ok {
		t.Fatal("损坏组件的 BookPageCount 应返回 ok=false")
	}
	tooMany := book.WithComponent(ComponentWritableBookContent, protocol.AppendVarInt(nil, MaxBookPages+1))
	if _, ok := tooMany.WritableBookPages(); ok {
		t.Fatalf("超过 %d 页的组件不应解析成功", MaxBookPages)
	}
}

// TestF31BookSignWritableBook 验证签名成书：页面/标题/作者/代数/resolved
// 语义、非书与笔拒绝，以及标题/单页超长与损坏组件拒绝。
func TestF31BookSignWritableBook(t *testing.T) {
	writable := f31BookTestStack(t, "minecraft:writable_book", 1).
		WithWritableBookPages([]string{"page one", "page two"})
	signed, ok := writable.SignWritableBook("F31 Book", "F31Author")
	if !ok {
		t.Fatal("书与笔签名失败")
	}
	name, ok := registry.ItemName(signed.ItemID)
	if !ok || name != "minecraft:written_book" {
		t.Fatalf("签名结果 = %q (ok=%v), want minecraft:written_book", name, ok)
	}
	if signed.Count != 1 {
		t.Fatalf("签名结果数量 = %d, want 1", signed.Count)
	}
	content, ok := signed.WrittenBookContent()
	if !ok {
		t.Fatal("签名后的 written_book_content 解析失败")
	}
	if content.Title != "F31 Book" || content.Author != "F31Author" ||
		content.Generation != 0 || content.Pages != 2 || content.Resolved {
		t.Fatalf("成书内容 = %+v", content)
	}
	if _, present := signed.Component(ComponentWritableBookContent); present {
		t.Fatal("签名后不应保留 writable_book_content")
	}
	if count, ok := signed.BookPageCount(); !ok || count != 2 {
		t.Fatalf("成书 BookPageCount = %d (ok=%v), want 2", count, ok)
	}

	// 非书与笔（已成书）不能再次签名。
	if _, ok := signed.SignWritableBook("Again", "F31Author"); ok {
		t.Fatal("成书不应能再次签名")
	}
	// 标题上限 32 字符：32 允许，33 拒绝。
	if _, ok := writable.SignWritableBook(strings.Repeat("x", MaxBookTitleLength), "A"); !ok {
		t.Fatal("32 字符标题应允许")
	}
	if _, ok := writable.SignWritableBook(strings.Repeat("x", MaxBookTitleLength+1), "A"); ok {
		t.Fatal("超过 32 字符的标题应拒绝")
	}
	// 单页上限 1024 字符。
	longPage := writable.WithWritableBookPages([]string{strings.Repeat("x", MaxBookPageLength+1)})
	if _, ok := longPage.SignWritableBook("Too Long", "A"); ok {
		t.Fatal("超过单页上限的书不应能签名")
	}
	broken := writable.WithComponent(ComponentWritableBookContent, []byte{1, 5})
	if _, ok := broken.SignWritableBook("Broken", "A"); ok {
		t.Fatal("损坏的 writable_book_content 不应能签名")
	}
}
