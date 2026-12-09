//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"sync"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// lockedBytesBuffer 是后台 tick 与会话命令测试共享的安全写缓冲。
// bytes.Buffer 本身不支持并发 Write/Reset，Race runner 上 tickLoop 的
// drainPlayerWrites 会与测试线程读取输出同时发生。
type lockedBytesBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBytesBuffer) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(data)
}

func (b *lockedBytesBuffer) Read(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Read(data)
}

func (b *lockedBytesBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

func (b *lockedBytesBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func (b *lockedBytesBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Len()
}

func (b *lockedBytesBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newBossBarCommandTest(t *testing.T) (*Server, *session, *lockedBytesBuffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"BossAdmin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	buf := &lockedBytesBuffer{}
	player := &session{server: instance, writer: buf, name: "BossAdmin", uuid: [16]byte{1}}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld})
	instance.mu.Lock()
	instance.players[[16]byte{1}] = player
	instance.mu.Unlock()
	return instance, player, buf
}

// TestBossBarCommandLifecycle 校验 /bossbar 的创建、玩家列表、值/颜色/样式、
// 可见性、标题更新与移除对应的协议动作。
func TestBossBarCommandLifecycle(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)

	instance.handleCommand(player, `/bossbar add test {"text":"Hello"}`)
	buf.Reset()
	instance.handleCommand(player, "/bossbar set test players @a")
	if action, health := decodeBossBarPacket(t, buf); action != protocol.BossBarActionAdd || health != 0 {
		t.Fatalf("add action=%d health=%v", action, health)
	}

	buf.Reset()
	instance.handleCommand(player, "/bossbar set test value 25")
	if action, health := decodeBossBarPacket(t, buf); action != protocol.BossBarActionHealth || health != 0.25 {
		t.Fatalf("value action=%d health=%v", action, health)
	}

	buf.Reset()
	instance.handleCommand(player, "/bossbar set test color red")
	if action, _ := decodeBossBarPacket(t, buf); action != protocol.BossBarActionStyle {
		t.Fatalf("color action=%d", action)
	}

	buf.Reset()
	instance.handleCommand(player, `/bossbar set test name {"text":"New"}`)
	if action, _ := decodeBossBarPacket(t, buf); action != protocol.BossBarActionTitle {
		t.Fatalf("name action=%d", action)
	}

	buf.Reset()
	instance.handleCommand(player, "/bossbar set test visible false")
	if action, _ := decodeBossBarPacket(t, buf); action != protocol.BossBarActionRemove {
		t.Fatalf("hide action=%d", action)
	}

	buf.Reset()
	instance.handleCommand(player, "/bossbar set test visible true")
	if action, _ := decodeBossBarPacket(t, buf); action != protocol.BossBarActionAdd {
		t.Fatalf("show action=%d", action)
	}

	buf.Reset()
	instance.handleCommand(player, "/bossbar remove test")
	if action, _ := decodeBossBarPacket(t, buf); action != protocol.BossBarActionRemove {
		t.Fatalf("remove action=%d", action)
	}
	if len(instance.customBossBars) != 0 {
		t.Fatalf("移除后仍有 %d 个 Boss 条", len(instance.customBossBars))
	}
}

// TestBossBarCommandValidation 校验重复/缺失 id 与非法参数不会创建或修改状态。
func TestBossBarCommandValidation(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, `/bossbar add test Hello`)
	instance.handleCommand(player, `/bossbar add test "Again"`)
	if len(instance.customBossBars) != 1 {
		t.Fatalf("重复 add 改变了条数：%d", len(instance.customBossBars))
	}
	instance.handleCommand(player, "/bossbar set test visible maybe")
	instance.handleCommand(player, "/bossbar set test color nope")
	instance.handleCommand(player, "/bossbar set test max 0")
	instance.customBossMu.Lock()
	bar := instance.customBossBars["minecraft:test"]
	if bar == nil || !bar.visible || bar.color != protocol.BossBarColorWhite || bar.max != 100 {
		instance.customBossMu.Unlock()
		t.Fatalf("非法参数修改了状态：%+v", bar)
	}
	instance.customBossMu.Unlock()
	instance.handleCommand(player, "/bossbar remove missing")
}

func TestBossBarCommandListAndGet(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, `/bossbar add test "Hello"`)
	buf.Reset()
	instance.handleCommand(player, "/bossbar list")
	if !bytes.Contains(buf.Bytes(), []byte("minecraft:test")) {
		t.Fatalf("list 输出缺少 id：%q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/bossbar get test max")
	if !bytes.Contains(buf.Bytes(), []byte("100")) {
		t.Fatalf("get max 输出缺少 100：%q", buf.Bytes())
	}
	buf.Reset()
	instance.handleCommand(player, "/bossbar get test visible")
	if !bytes.Contains(buf.Bytes(), []byte("true")) {
		t.Fatalf("get visible 输出缺少 true：%q", buf.Bytes())
	}
}

// TestBossBarCommandStatePersists 验证自定义 Boss 条随 command_state.json
// 跨服务器重启保留，包括标题 NBT、值/最大值、颜色、可见性与 UUID 玩家集合。
func TestBossBarCommandStatePersists(t *testing.T) {
	instance, player, _ := newBossBarCommandTest(t)
	instance.handleCommand(player, `/bossbar add test {"text":"Hello"}`)
	instance.handleCommand(player, "/bossbar set test value 42")
	instance.handleCommand(player, "/bossbar set test max 200")
	instance.handleCommand(player, "/bossbar set test color green")
	instance.handleCommand(player, "/bossbar set test players @a")
	if err := instance.saveCommandState(); err != nil {
		t.Fatal(err)
	}
	cfg := instance.config
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	second.customBossMu.Lock()
	bar := second.customBossBars["minecraft:test"]
	if bar == nil {
		second.customBossMu.Unlock()
		t.Fatal("Boss 条未恢复")
	}
	if bar.value != 42 || bar.max != 200 || bar.color != protocol.BossBarColorGreen || !bar.visible {
		second.customBossMu.Unlock()
		t.Fatalf("恢复的 Boss 条状态错误：%+v", bar)
	}
	if len(bar.titleNBT) == 0 {
		second.customBossMu.Unlock()
		t.Fatal("标题 NBT 未恢复")
	}
	if name, ok := bar.players[[16]byte{1}]; !ok || name != "BossAdmin" {
		second.customBossMu.Unlock()
		t.Fatalf("玩家集合未恢复：%v", bar.players)
	}
	second.customBossMu.Unlock()
}
