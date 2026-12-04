# Linux 全量测试报告（mi）

> 测试时间：2026-12-05
> 代码基线：`2978488`
> 主机：`mi`（`.ssh/config`，Ubuntu 22.04，Linux 6.8，8 vCPU，7.7 GiB）
> 工具链：Go 1.27.4 linux/amd64

## 1. 普通全量测试

最新复跑（`2978488`）：全部包通过；`internal/server` 约 137 秒，
`internal/world/vanilla` 约 66 秒。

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

最新复跑（`2978488`）：全部包通过；`internal/server` 约 1034 秒，
`internal/world/vanilla` 约 631 秒。

命令：

```bash
go test -race -count=1 -timeout=20m ./...
```

结果：全部通过。

```text
internal/server                  ok（约 1017 s）
internal/world                   ok（约 76 s）
internal/world/vanilla           ok（约 613 s）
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
