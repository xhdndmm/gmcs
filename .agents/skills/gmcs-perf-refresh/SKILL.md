---
name: gmcs-perf-refresh
description: 重跑 gmcs 的全量 micro-benchmark 与端到端三档内存×环境×玩家性能矩阵，并把新数据同步到 docs/PERFORMANCE.md 和 docs/README.md。当用户说“重跑性能基准/矩阵”“刷新性能数据”“更新 PERFORMANCE.md 数据”时使用。
---

# gmcs 性能数据刷新

目标：用当前代码重新采集完整性能快照，替换 `docs/PERFORMANCE.md §2.1/§2.2` 与摘要数字，并如实记录失败、修复和限制。先读 `docs/PERFORMANCE.md` 的「如何阅读」和 §1，确认口径；§2.1/§2.2 是唯一需要替换的当前数据，历史文件不要混改。

## 步骤

1. **检查工作区与机器**
   - 运行 `git status --short`、`date -u`、`go version`、`nproc`、`free -h`，确认没有未提交改动会被覆盖、当前日期与文档 §1.1 环境一致；记录机器与日期供文档使用。
   - 确认固定端口（默认 `127.0.0.1:25600`、`127.0.0.1:6061`）没有残留进程。
   - 完成标准：当前 git 状态、机器信息与执行日期已确认。

2. **重跑全量 micro-benchmark（先单独跑，避免与矩阵抢 CPU）**
   - 命令：
     ```bash
     mkdir -p logs
     go test -count=1 -run '^$' -bench=. -benchmem -timeout 30m ./... \
       > logs/bench-full-$(date -u +%Y%m%dT%H%M%SZ).log 2>&1
     echo $? > logs/bench-full.exit
     ```
   - 长任务用后台启动并轮询 `.exit` 与日志末尾；不要和性能矩阵并行运行。
   - **失败处理**：先单独复跑失败 benchmark，区分代码回归与 benchmark 假设失效。仅在确认是基准设置问题时做最小修复并说明原因（例如 warden 基准因监守者空闲 1200 tick 后钻地消失，需在基准中设 `PersistenceRequired = true` 保持 32 只）。不能为了让基准通过修改游戏逻辑。
   - **日志解析陷阱**：并发日志可能把 benchmark 名称行与数值行拆开（名称行后跟着 `INFO 配方书已构建...`，数值在下几行）。解析时按「遇到 `Benchmark...` 记录当前名称，后续包含 `ns/op` 的数值行归属该名称」处理；不要只 grep 以 `Benchmark` 开头且含 `ns/op` 的单行，否则会漏数据。
   - 统计本次结果条数与顶层 benchmark 函数数（按 `/` 前名称去重），与文档旧值对比；新基准要补进表格。
   - 完成标准：退出码为 0，日志 `PASS`，所有 benchmark 都有对应 ns/op、B/op、allocs/op，且条数统计与源文件中的 `func Benchmark` 数量核对一致。

3. **重跑端到端三档矩阵**
   - 先前台构建，避免后台构建被工具调用提前回收：
     ```bash
     mkdir -p dist
     go build -o dist/gmcs ./cmd/gmcs
     go build -o dist/gmcsload ./cmd/gmcsload
     ```
   - 后台分离启动全 45 场景（约 50 分钟）：
     ```bash
     rm -f logs/perf-matrix.exit logs/perf-matrix.run.log
     nohup setsid bash -c \
       'bash scripts/perf-matrix.sh --out logs/perf-matrix --players "10 50 100 300 500" \
        > logs/perf-matrix.run.log 2>&1; echo $? > logs/perf-matrix.exit' \
       >/dev/null 2>&1 < /dev/null &
     ```
   - 定时轮询 `logs/perf-matrix.run.log` 与 `logs/perf-matrix/matrix.csv` 行数（45 行数据 + 表头），直到 `.exit` 出现。不要用短超时阻塞前台命令。
   - 完成标准：退出码为 0，`matrix.csv` 恰有 45 条数据（env × mode × players 全覆盖），每个场景输出目录存在；抽查 500 人/1c1g 等场景 `server.log` 无 panic，失败客户端记录与实际 `join` 一致。

4. **更新文档**
   - `docs/PERFORMANCE.md`：
     - 更新执行日期（§1.1、导航表、§2.1、§2.2）；把「本轮未重跑官方服务端」相关句子中的日期改为新日期，**保留**官方旧数据的 `2026-12-12` / `2026-12-15` 引用。
     - §2.1 用新日志生成完整表格（保持 `| 包 | Benchmark | ns/op | B/op | allocs/op |` 列；省略日志中的 MB/s 列与旧表保持一致），更新条数与顶层函数数，并列出新增 benchmark。
     - §2.2 用 `scripts` 思路从 `matrix.csv` 生成 `1c1g` / `4c4g` / `full` 三张表：列为 `档位 玩家 join join p95 Tick P50 P95 P99 最大帧 >50ms 峰值 RSS CPU 峰/均 发送区块 fill max`；join 用成功数/请求数，Tick 加 ` ms`，RSS 加 ` MiB`，CPU 加 `%`。
     - 重写「结果说明与限制」中的数字范围、各环境完整进入情况、超时次数、最大帧、峰值 RSS/CPU，以及 full 下 high 与 mid 的 CPU 对比；所有结论必须能从新表复核，不编造归因。
     - 更新 §4 中场景数（当前为 45）以及仍沿用旧口径的限制描述。
   - `docs/README.md`：同步「性能对比（实测）」摘要日期、benchmark 条数/顶层函数数、关键 benchmark 数字、full 档 100/300/500 人 P99 范围。
   - 完成标准：文档中当前快照旧日期、旧条数、旧关键数字已替换；官方旧数据日期保留；表格行数与 CSV/日志一致；`git diff --check` 通过。

5. **最终检查与汇报**
   - 运行 `gofmt`（仅改动过 Go 文件时）、`git diff --check`、`git status --short`。
   - 需要时单独复跑被修复的 benchmark 验证通过。
   - 按项目规范汇报：**已完成 / 已验证 / 未验证 / 已知限制**。必须说明：全量 benchmark 与矩阵退出码、实际场景数；本轮未重跑官方服务端；矩阵是 `GOMAXPROCS` + Go 软上限模拟、60–90 秒 loopback 短测，不是真实 VM/公网/长时 soak；`-count=1` benchmark 是单次观测。

## 硬约束

- 正确性优先：不要修改游戏逻辑、协议或配置语义来让性能数字变好或让基准通过。
- 只改与文档数据和基准修复直接相关的文件；不覆盖用户未提交改动。
- 数据必须来自本轮真实日志；未运行或未验证的内容明确标注，不编造。
