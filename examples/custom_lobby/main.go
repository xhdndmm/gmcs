//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// 自定义大厅示例：演示使用 pkg/gmcs 零插件构建受保护的自定义大厅服务器。
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/signal"
	"syscall"

	"gmcs/pkg/gmcs"
)

func main() {
	cfg := gmcs.DefaultConfig()
	cfg.ListenAddress = ":25565"
	cfg.MOTD = "gmcs Custom Lobby SDK Example"
	cfg.WorldDir = "lobby_world"
	cfg.IdleHibernateSeconds = 300

	srv, err := gmcs.New(cfg)
	if err != nil {
		log.Fatalf("init gmcs server: %v", err)
	}

	// 禁止在大厅破坏方块
	srv.Events().OnBlockBreak(func(e *gmcs.BlockBreakEvent) {
		if e != nil {
			e.Cancel()
		}
	})

	// 注册自定义 /lobby 命令
	srv.Commands().Register("lobby", func(sender string, args []string) string {
		return fmt.Sprintf("欢迎 %s 回到大厅（当前刻 %d）", sender, srv.GameTick())
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := srv.ListenAndServe(ctx); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatalf("server exited: %v", err)
	}
}
