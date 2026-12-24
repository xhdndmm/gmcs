//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

// newAttributeCommandTestServer 构造轻量离线服务器：管理员在线且已完成
// 进入世界，WorldDir 为空表示不创建/访问世界（移动预算校验不需要世界）。
func newAttributeCommandTestServer(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = ""
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var buffer bytes.Buffer
	admin := &session{server: instance, writer: &buffer, name: "Admin", uuid: [16]byte{1}}
	admin.setPlayerPosition(0, 64, 0, 0, 0)
	admin.markJoined()
	instance.players[admin.uuid] = admin
	return instance, admin, &buffer
}

// addAttributeCommandPlayer 添加一名已加入的在线目标玩家。
func addAttributeCommandPlayer(instance *Server, name string, uuidByte byte, x float64) *session {
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: name, uuid: [16]byte{uuidByte}}
	player.setPlayerPosition(x, 64, 0, 0, 0)
	player.markJoined()
	instance.players[player.uuid] = player
	return player
}

// runAttributeCommand 执行命令并返回管理员会话收到的文本。
func runAttributeCommand(t *testing.T, instance *Server, player *session, buffer *bytes.Buffer, command string) string {
	t.Helper()
	buffer.Reset()
	instance.handleCommand(player, command)
	return sessionOutputText(t, buffer.Bytes())
}

// TestAttributeCommandGet 验证 get 与 base get（含 minecraft: 命名空间）、
// 以及未知属性/未知目标/参数不足的错误路径。
func TestAttributeCommandGet(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin movement_speed get"); !strings.Contains(output, "当前值") || !strings.Contains(output, "0.1") {
		t.Fatalf("get 输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @s minecraft:movement_speed base get"); !strings.Contains(output, "基础值为 0.1") {
		t.Fatalf("base get 输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @s flying_speed get"); !strings.Contains(output, "未知属性") {
		t.Fatalf("未知属性输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Nobody movement_speed get"); !strings.Contains(output, "玩家不在线") {
		t.Fatalf("未知目标输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @s movement_speed"); !strings.Contains(output, "用法") {
		t.Fatalf("参数不足输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @s movement_speed bogus"); !strings.Contains(output, "用法") {
		t.Fatalf("未知动作输出 = %q", output)
	}
}

// TestAttributeCommandLuckGenericAttribute 验证 generic.luck 属性可通过
// /attribute 设置/查询，映射到协议注册表 ID 17，并参与钓鱼幸运计算。
func TestAttributeCommandLuckGenericAttribute(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	if id, ok := attributeProtocolID(attrLuck); !ok || id != 17 {
		t.Fatalf("luck protocol id = %d ok=%v, want 17", id, ok)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin luck base set 0.5"); !strings.Contains(output, "0.5") {
		t.Fatalf("luck base set output = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin minecraft:luck get"); !strings.Contains(output, "0.5") {
		t.Fatalf("luck get output = %q", output)
	}
	if got := admin.fishingLuckBonus(); got != 0.5 {
		t.Fatalf("fishingLuckBonus = %v, want 0.5", got)
	}
	admin.applyEffect(registry.MobEffectLuck, 200, 0, false)
	if got := admin.fishingLuckBonus(); math.Abs(got-1.5) > 1e-9 {
		t.Fatalf("fishingLuckBonus with Luck I = %v, want 1.5", got)
	}
}

// TestAttributeCommandBaseSet 验证 base set 修改属性并影响移动预算：
// 默认 0.1（1 倍）拒绝 15 格/tick，0.2（2 倍）允许；无效数值不改动。
func TestAttributeCommandBaseSet(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	now := time.Now()
	if admin.acceptMove(15, 64, 0, now) {
		t.Fatal("默认 movement_speed 不应允许 15 格/tick")
	}

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin movement_speed base set 0.2"); !strings.Contains(output, "已将") || !strings.Contains(output, "0.2") {
		t.Fatalf("base set 输出 = %q", output)
	}
	if got := admin.attributeBase(attrMovementSpeed); got != 0.2 {
		t.Fatalf("movement_speed 基础值 = %v, want 0.2", got)
	}
	if got := admin.movementSpeedMultiplier(); math.Abs(got-2) > 1e-9 {
		t.Fatalf("movement_speed 乘数 = %v, want 2", got)
	}
	if !admin.acceptMove(15, 64, 0, now) {
		t.Fatal("0.2 movement_speed 应允许 15 格/tick")
	}

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin movement_speed base set abc"); !strings.Contains(output, "无效的属性数值") {
		t.Fatalf("无效数值输出 = %q", output)
	}
	if got := admin.attributeBase(attrMovementSpeed); got != 0.2 {
		t.Fatalf("无效数值不应改动基础值，当前 = %v", got)
	}
}

// TestAttributeCommandModifier 验证 modifier add/remove/value get、
// 三种结算方式、UUID 规范化以及已存在/不存在的修饰符。
func TestAttributeCommandModifier(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	const boostID = "123e4567-e89b-12d3-a456-426614174000"
	const doubleID = "123e4567-e89b-12d3-a456-426614174001"

	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Boost 4 add", boostID)); !strings.Contains(output, "添加修饰符 Boost") {
		t.Fatalf("modifier add 输出 = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 5 {
		t.Fatalf("attack_damage = %v, want 5", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute @s attack_damage modifier value get %s", boostID)); !strings.Contains(output, "的值为 4") {
		t.Fatalf("modifier value get 输出 = %q", output)
	}

	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Double 1 multiply_base", doubleID)); !strings.Contains(output, "multiply_base") {
		t.Fatalf("modifier add multiply_base 输出 = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 10 {
		t.Fatalf("叠加后 attack_damage = %v, want 10", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin attack_damage get"); !strings.Contains(output, "当前值为 10") {
		t.Fatalf("get 叠加值输出 = %q", output)
	}

	// remove 接受无连字符的大写 UUID：规范化后应移除同一个修饰符。
	undashed := strings.ToUpper(strings.ReplaceAll(boostID, "-", ""))
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier remove %s", undashed)); !strings.Contains(output, "已移除") {
		t.Fatalf("modifier remove 输出 = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 2 {
		t.Fatalf("移除 add 后 attack_damage = %v, want 2", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier remove %s", doubleID)); !strings.Contains(output, "已移除") {
		t.Fatalf("第二次 remove 输出 = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 1 {
		t.Fatalf("移除全部修饰符后 attack_damage = %v, want 1", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier remove %s", boostID)); !strings.Contains(output, "未找到") {
		t.Fatalf("重复 remove 输出 = %q", output)
	}

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin attack_damage modifier add nope Boost 1 add"); !strings.Contains(output, "无效的修饰符 UUID") {
		t.Fatalf("无效 UUID 输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s X 1 divide", boostID)); !strings.Contains(output, "未知修饰符操作") {
		t.Fatalf("无效操作输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s X abc add", boostID)); !strings.Contains(output, "无效的属性数值") {
		t.Fatalf("无效修饰符数值输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier value get %s", doubleID)); !strings.Contains(output, "未找到") {
		t.Fatalf("不存在修饰符的 value get 输出 = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 1 {
		t.Fatalf("失败的 modifier add 不应改动属性，当前 = %v", got)
	}
}

// TestAttributeCommandMaxHealthMutable 验证 max_health 可以修改：base set、
// modifier add/remove 都会改变服务端结算值（下发给客户端的 Update Attributes
// 由 gameplay_attribute_packet_test.go 覆盖）。
func TestAttributeCommandMaxHealthMutable(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	const modifierID = "123e4567-e89b-12d3-a456-426614174010"

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin max_health get"); !strings.Contains(output, "当前值") || !strings.Contains(output, "max_health") {
		t.Fatalf("max_health get 输出 = %q", output)
	}
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin max_health base get"); !strings.Contains(output, "基础值") {
		t.Fatalf("max_health base get 输出 = %q", output)
	}

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute Admin max_health base set 30"); !strings.Contains(output, "已将") || strings.Contains(output, "暂不支持修改") {
		t.Fatalf("max_health base set 输出 = %q", output)
	}
	if got := admin.attributeBase(attrMaxHealth); got != 30 {
		t.Fatalf("max_health 基础值 = %v, want 30", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin max_health modifier add %s Boost 4 add", modifierID)); !strings.Contains(output, "添加修饰符 Boost") {
		t.Fatalf("max_health modifier add 输出 = %q", output)
	}
	if got := admin.attributeValue(attrMaxHealth); got != 34 {
		t.Fatalf("添加修饰符后 max_health = %v, want 34", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin max_health modifier remove %s", modifierID)); !strings.Contains(output, "已移除") {
		t.Fatalf("max_health modifier remove 输出 = %q", output)
	}
	if got := admin.attributeValue(attrMaxHealth); got != 30 {
		t.Fatalf("移除修饰符后 max_health = %v, want 30", got)
	}
}

// TestAttributeCommandTargetSelector 验证目标选择器（@a[name=...]、@a、@p）
// 只修改解析出的玩家。
func TestAttributeCommandTargetSelector(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	tester := addAttributeCommandPlayer(instance, "Tester", 2, 1)
	guest := addAttributeCommandPlayer(instance, "Guest", 3, 10)

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @a[name=Tester] movement_speed base set 0.25"); !strings.Contains(output, "Tester") {
		t.Fatalf("选择器输出 = %q", output)
	}
	if got := tester.attributeBase(attrMovementSpeed); got != 0.25 {
		t.Fatalf("Tester movement_speed = %v, want 0.25", got)
	}
	if got := admin.attributeBase(attrMovementSpeed); got != movementSpeedAttributeBaseline {
		t.Fatalf("Admin 不应被修改，当前 = %v", got)
	}
	if got := guest.attributeBase(attrMovementSpeed); got != movementSpeedAttributeBaseline {
		t.Fatalf("Guest 不应被修改，当前 = %v", got)
	}

	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @a movement_speed base set 0.15"); !strings.Contains(output, "已将") {
		t.Fatalf("@a 输出 = %q", output)
	}
	for _, player := range []*session{admin, tester, guest} {
		if got := player.attributeBase(attrMovementSpeed); got != 0.15 {
			t.Fatalf("%s movement_speed = %v, want 0.15", player.name, got)
		}
	}

	// @p 选择离执行者最近的玩家：Admin 位于 (0,64,0)，距离为 0。
	if output := runAttributeCommand(t, instance, admin, buffer, "/attribute @p movement_speed base set 0.3"); !strings.Contains(output, "Admin") {
		t.Fatalf("@p 输出 = %q", output)
	}
	if got := admin.attributeBase(attrMovementSpeed); got != 0.3 {
		t.Fatalf("Admin movement_speed = %v, want 0.3", got)
	}
	if got := tester.attributeBase(attrMovementSpeed); got != 0.15 {
		t.Fatalf("Tester 不应被 @p 修改，当前 = %v", got)
	}
}
