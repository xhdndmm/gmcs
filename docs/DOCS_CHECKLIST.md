# 文档一致性检查清单

用于每次较大改动或发布前自查；自动检查已接入 `scripts/test.sh`。

## 自动检查

- [ ] `python3 scripts/check_docs_links.py` 通过（只检查相对链接目标的
      存在性；不检查锚点、文档索引或 TODO 验收入口，后者需手工检查）。
- [ ] `scripts/test.sh --no-race` 通过（gofmt/build/vet/单测/文档链接）。
- [ ] CI `checks` 门禁通过；unit/race 矩阵无 persistent 失败。
      矩阵使用 `scripts/rerun-tests.py`，flaky 会在摘要中单独标出。

## 手工检查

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
- [ ] WORLDGEN_AUDIT/结构/群系审计记录当前基线 commit、参考世界、种子、
      区块范围与 `vancmp` 参数；参考结果注明是否复跑。
- [ ] 重要修复有对应回归测试，测试名能在 `go test -run` 复现。
- [ ] 新增/删除脚本、配置字段、命令或协议包时，CONFIG_AND_TOOLS.md /
      README / TODO 按上文分工同步。
- [ ] 文档中的历史数字与“历史记录/需复跑”标记没有混用。

## 当前已知的一致性例外

- 世界生成森林/村庄/远区边界仍有残差，TODO 与 WORLDGEN_AUDIT 明确保留
  为未完成；README 只描述已接入路径，不声称逐方块一致。
- race 需要 CGO 与受支持的平台；Linux CI 与当前 Linux 环境运行
  `go test -race`，Windows 等不支持环境使用 `scripts/test.sh --no-race`。
- 2026-12-10 起生产默认放置结构（此前 `structuresEnabled` 默认 false）；
  旧区块不会回溯生成。结构起点持久化已有重启/驱逐测试，但尚未与原版
  区块 NBT 互读，真实客户端结构视觉仍待验证。
