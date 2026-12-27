# 文档一致性检查清单

每次较大改动或发布前自查；自动检查已接入 `scripts/test.sh` 与 CI。

## 自动检查

- [ ] `python3 scripts/check_docs_links.py` 通过（检查 `docs/*.md`、`audit/*.md`
      与仓库根 `README.md` 中相对链接的目标是否存在；不检查锚点、索引分组或
      TODO 验收入口，后者需手工检查）。
- [ ] `scripts/test.sh --no-race` 通过（gofmt/build/vet/单测/文档链接）。
- [ ] CI `checks` 门禁通过；unit/race 矩阵无 persistent 失败
      （矩阵使用 `scripts/rerun-tests.py`，flaky 会在摘要中单独标出）。

## 结构检查

- [ ] `docs/INDEX.md` 与实际文件一致：新增/删除/改名文档已同步，
      没有列出不存在的文件，也没有漏掉新文档。
- [ ] `README.md`（根目录入口与 `docs/README.md`）的目录与「文档导航」表
      指向的章节仍存在；功能概览新增子系统时补进功能索引。
- [ ] `TODO.md` 只包含状态快照、待完成与已知限制；新的已完成批次写入
      `TODO_ARCHIVE.md`（编号递增，不要重排历史编号）。
- [ ] `PERFORMANCE.md` 只放环境与复现、最新数据（第 2 节）、算法说明与限制；
      历史优化记录在 `PERFORMANCE_HISTORY.md` §3 按编号追加，带日期，不把
      单次观测写成稳定基准；当前结果与历史记录不重复堆放。

## 内容检查

- [ ] TODO 的 `[x]` 有测试、参考或可复现命令；没有把“代码写完”写成
      “已验证”，也没有把 `[~]`/已知限制误标为 `[x]`。
- [ ] README 中声称的功能与当前代码/测试一致；已实现但仍标为限制的条目
      已更新（活塞动画、漏斗矿车、载具攻击移除、空闲实体暂停等）。
- [ ] TODO 的已知限制与 README、SECURITY、PERFORMANCE 不矛盾。
- [ ] PERFORMANCE 的新数字带环境、命令、样本数与噪声说明；没有把单次
      观测写成稳定基准。
- [ ] 与官方服务端的性能对比标注了官方版本、JVM/堆参数、游戏模式、
      视距、是否关闭看门狗，以及 gmcs 的配置和代码基线；单边指标缺失时
      明确写“未取得”。
- [ ] 配置字段、`world/level.json` 字段、游戏内命令表与工具/脚本参数只
      维护在 `docs/CONFIG_AND_TOOLS.md`；README 只保留功能与使用说明并
      链接过去。
      其它文档不得复制字段表或参数列表（工作流步骤可保留命令示例）。
- [ ] 世界生成结论注明基线 commit、参考世界、种子、区块范围与 `vancmp`
      参数；参考结果注明是否复跑。汇总写 `VANILLA_DIFF.md`，明细写
      `worldgen-features-notes.md`，结构结论写 `STRUCTURE_MATRIX.md`。
- [ ] 重要修复有对应回归测试，测试名能在 `go test -run` 复现。
- [ ] `PACKET_ORACLE.md` 的编码函数表/计数与 `internal/protocol/packet_audit_test.go`
      一致；`SERVERBOUND_COVERAGE.md` 的行/分级与 `serverbound_audit_test.go`
      一致（当前为 145 个 clientbound 编码函数、64 行 serverbound）。
- [ ] 新增/删除脚本、配置字段、命令或协议包时，CONFIG_AND_TOOLS.md /
      README / TODO 按分工同步。
- [ ] 文档中的历史数字与“历史记录/需复跑”标记没有混用；引用已删除的
      审计/计划文档时明确写“已删除”并指向替代文档，不留死链。

## 当前已知的一致性例外

- 世界生成纯地形/雕刻器当前隔离复跑为 16/20，森林 4×4 为 7,165、村庄隔离
  为 13；历史 forceload 1,239 在新参考未复现（当前 0）。TODO 与 VANILLA_DIFF
  明确保留为未完成，README 只描述已接入路径，不声称逐方块一致。
- race 需要 CGO 与受支持的平台；Linux CI 与当前 Linux 环境运行
  `go test -race`，Windows 等不支持环境使用 `scripts/test.sh --no-race`。
- 2026-12-10 起生产默认放置结构（此前 `structuresEnabled` 默认 false）；
  旧区块不会回溯生成。结构起点持久化已有重启/驱逐测试，但尚未与原版
  区块 NBT 互读，真实客户端结构视觉仍待验证。
