# Linux 全量测试报告（mi）

> 测试时间：2026-12-05
> 代码基线：`1fc5541`（测试修复见第 3 节）
> 主机：`mi`（`.ssh/config`，Ubuntu 22.04，Linux 6.8，8 vCPU，7.7 GiB）
> 工具链：Go 1.27.4 linux/amd64

## 1. 普通全量测试

最新复跑（`1fc5541`）：全部包通过；`internal/server` 约 137 秒，
`internal/world/vanilla` 约 67 秒。

命令：

```bash
cd ~/gmcs-test
go vet ./...
go build ./...
go test -count=1 -timeout=20m ./...
```

结果：全部通过。

```text
cmd/gmcs                         ok
cmd/gmcsload                     ok
internal/config                  ok
internal/item                    ok
internal/logging                 ok
internal/protocol                ok
internal/registry                ok
internal/server                  ok（约 135 s）
internal/world                   ok
internal/world/vanilla           ok（约 65 s）
tools/mapconvert                  ok
```

## 2. Race 全量测试

最新复跑（`1fc5541`）：全部包通过；`internal/server` 约 1012 秒，
`internal/world/vanilla` 约 617 秒。

命令：

```bash
go test -race -count=1 -timeout=20m ./...
```

结果：全部通过。

```text
internal/server                  ok（约 1012 s）
internal/world                   ok（约 76 s）
internal/world/vanilla           ok（约 617 s）
```

没有 `WARNING: DATA RACE`。

## 3. 本次修正的测试问题

`TestChunkUnloadFarFromPlayers` 在慢速 race 模式下加载 500 个区块可能超过
会话 `playTimeout`，导致测试客户端被服务器断开，进而触发区块清理。

修正：

- 在批量加载区块时周期性发送 `Client Tick End`
- 保持会话读循环活跃
- 单测定向 race 运行通过（约 39 s）

## 4. 结论

```text
Linux 普通全量测试：通过
Linux -race 全量测试：通过
go vet / go build：通过
```

该结果证明当前基线在 Linux 下没有测试断言失败或数据竞争报告。
真实 1.21.11 客户端视觉验证、2 小时稳定性和磁盘故障注入仍需单独执行。

## 3. PR 偶发失败排查（2026-12-05）

PR #7 当前 head `2fd0889`，在 `mi` 上使用 LF 代码副本（与 GitHub Actions
checkout 一致）复现 CI 流程：

```text
gofmt -l .   → 0 个文件
go vet ./... → 通过
go build ./... → 通过
go test 普通全量 3 次 → 全部通过
go test -race 全量 2 次 → 全部通过
```

随后用随机测试顺序压力测试，发现了两个**测试隔离/时序**问题：

1. `TestDensityMatchesOfficialSnapshot` 使用共享的 `Load()` 结果并修改
   `NoiseSettings["minecraft:overworld"]`（sea_level=-65、surface_rule=stone）。
   后续测试如果排在其后，会读到被污染的全局设置，表现为：
   `sea_level = -65, want 63`、海洋区块无水、地形层错误。
   已改为使用独立的 `loadFrom(...)` 数据副本。
2. `TestLecternWindowFlow` 在窗口页码已经变为 1、但 `flushLectern` 尚未把
   页码写回方块实体时读取方块实体，偶发得到 `LecternPage=0`。
   已改为等待窗口页码和方块实体页码都为 1。

修复后：

```text
go test -shuffle=on 全量连续 5 次 → 全部通过
go test -race 全量 → 全部通过
```

复现时的失败种子包括 `1796413765167567946` 和 `1796414746299369082`。

