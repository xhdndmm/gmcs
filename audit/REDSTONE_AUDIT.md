# 红石系统审计（1.21.11）

> 基线：`787cdc9`。本审计区分“方块已注册”和“红石行为已完成”。

## 1. 注册完整性

新增测试：

```text
TestRedstoneComponentsRegistered
```

覆盖并验证：

- 红石线/红石火把/红石墙火把
- 红石块/中继器/比较器/观察者
- 活塞/粘性活塞/移动活塞
- 发射器/投掷器/漏斗
- 拉杆/按钮/压力板
- 绊线/绊线钩
- 阳光探测器/红石灯
- 音符盒/唱片机/钟
- 幽匿感测体/校准幽匿感测体
- 铜灯泡/合成器/避雷针
- 铁轨/动力铁轨/探测铁轨/激活铁轨
- 红石矿/深层红石矿

同时验证官方方块标签：

```text
minecraft:buttons          14
minecraft:pressure_plates  16
minecraft:rails             4
```

注册结果：

```text
红石组件默认状态 ID        完整
连续状态区间               完整
标签归属                   完整
```

## 2. 已实现行为

有代码/测试的红石行为：

```text
红石线信号传播/衰减
红石火把/墙火把反相
中继器延迟/锁定
比较器比较/减法/容器信号
观察者脉冲
活塞/粘性活塞/移动活塞
发射器/投掷器
漏斗传输
拉杆/按钮/压力板
绊线/绊线钩
阳光探测器
红石灯
门/活板门/栅栏门
动力/探测/激活铁轨部分
```

相关测试来自 `redstone_test.go`、`redstone_extra_test.go`、
`redstone_piston_test.go`、`hopper_*_test.go`。

## 3. 仍未完成

```text
音符盒：音高循环、乐器判定、红石触发、音效
唱片机：唱片插入/播放/比较器信号
钟：敲击/振动/袭击触发
目标方块：弹射物命中信号/比较器输出
幽匿感测体：振动事件、频率、冷却、比较器
校准幽匿感测体：频率过滤
合成器：红石脉冲合成、槽位/配方
避雷针：红石信号与闪电导流
铜灯泡：上升沿翻转 lit、powered 跟随信号（已完成）
红石计划刻优先级/同 tick 更新顺序
跨区块红石更新与完整准连接
```

这些组件**已注册**，但专属红石行为尚未完成，不能把
`TestRedstoneComponentsRegistered` 当成红石系统全部完成。

## 4. 验收

```bash
go test ./internal/registry -run 'Redstone|AllRegisteredBlocks' -count=1
go test ./internal/server -run 'Redstone|Piston|Hopper|Comparator|Repeater' -count=1
```
