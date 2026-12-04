# 未完成内容测试报告

> 基线：`a1d9de8`（2026-12-05）
>
> 本报告只记录测试执行结果；不把未测试项标记为完成。

## 1. 测试范围

本轮针对尚未完整完成/最近补齐的内容执行：

- 34 个官方结构的生成路径
- 沉船/埋藏宝藏/雪屋/林地府邸/沙漠神殿/丛林神庙/海底神殿/海底废墟/沼泽小屋
- 204 个群系 placed_feature 的运行时审计
- 下界要塞/化石/废弃传送门
- 末地城/末影龙/水晶/潜影贝/折跃门/通关事件
- `/locate structure` 与要塞定位
- 末影之眼引导
- 红石同 tick 计划刻顺序
- 世界种子冲突拒绝
- Chunk Batch Received 限速
- 模拟客户端三维度并发

## 2. 通过项

```text
TestAllOfficialStructuresBuild
TestRemainingCustomStructureBuilders
TestBuriedTreasureAndShipwreckBuild
TestBastionRemnantUsesJigsawRuntime
TestNestedBiomeFeatureReferencesHaveRuntime
TestHugeMushroomAndCoralNestedFeatures
TestAllBiomeFeaturesHaveRuntime
TestLocate
TestEnderEyePointsToStronghold
TestDragon*
TestShulkerBulletLevitation（断言通过）
TestPlaceEndCrystalOnObsidian
TestRedstoneScheduledTickOrder
TestWorldSeedMismatchRejected
TestChunkSendRateRoundTripAndClamp
```

结果：

```text
world/vanilla 定向测试：通过
server 定向测试断言：通过
```

## 3. 未通过项

Windows 本机唯一失败形式：

```text
TempDir RemoveAll cleanup: unlinkat ...mca:
The process cannot access the file because it is being used by another process.
```

这是测试临时目录中的区域文件仍被句柄缓存持有导致的 Windows 清理失败；测试断言本身通过。Linux CI 上该噪声预期不会出现。

## 4. 未测试/无法测试

- 128×128 区块完整官方参考：官方服务器 3G 堆生成 16,384 个强制加载区块时 `OutOfMemoryError`，参考世界未完成
- 真实 1.21.11 客户端视觉：区块边界、光照跳变、实体闪烁
- 2 小时稳定性
- 100 次完整重连
- 强杀重启与磁盘满/只读故障注入
- 完整末影龙路径点 AI
- 全部 34 个结构的逐方块结构参考

## 5. 模拟客户端结果

12 个 gmcsload 客户端三维度并发 30 秒：

```text
进入世界：12/12
失败：0
主世界：≈12.4 区块/s
下界：≈11.8 区块/s
末地：≈11.7 区块/s
合计：≈35.9 区块/s
峰值 Working Set：≈452.6 MiB
```

服务端日志无功能错误。

## 6. 结论

```text
结构生成路径：34/34 可构建
结构完整逐方块：0/34
群系特征运行时：204/204
主要通关链路：已通过定向测试
真实客户端/大范围参考：未完成
```

不能把未测试的外部验证项标记为完成。
