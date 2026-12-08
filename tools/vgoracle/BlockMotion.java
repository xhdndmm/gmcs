//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// BlockMotion：从官方 Minecraft 服务端 jar 导出每个方块状态的
// blocksMotion 与 solidRender。
//
// blocksMotion 是 Heightmap.Types.OCEAN_FLOOR/OCEAN_FLOOR_WG 使用的谓词
// （官方 euq$a 的 euq.c 指向 eog$a::d）；solidRender 是
// PlaceOnGroundDecorator 检查地面方块使用的谓词（官方 fcx 的 eog$a::s）。
// 两者都不是碰撞形状：雪层、地毯等有碰撞形状但 blocksMotion=false；
// 蜘蛛网是 legacy solid 但 blocksMotion=false；树叶 blocksMotion=true 但
// solidRender=false。因此不能用 BlockStateCollides 代替。
//
// 输出格式（UTF-8 文本，每行一条；# 开头为注释）：
//   <state id> <blocksMotion 0|1> <solidRender 0|1>
//
// 原版类名是混淆名（1.21.11）：
//   dzq    = Block              dzq.k = BLOCK_STATE_REGISTRY (IdMapper)
//   eog$a  = BlockBehaviour$BlockStateBase，d() = blocksMotion()
//   jj     = IdMapper           d() = size, a(int) = byId
//
// 运行方式（classpath = 官方 server jar + 官方依赖库）：
//   javac -cp "" -d out tools/vgoracle/BlockMotion.java
//   java -cp "out:<server.jar>:<libraries>/*" oracle.BlockMotion <out.txt>
package oracle;

import java.lang.reflect.*;
import java.nio.file.Files;
import java.nio.file.Path;

public final class BlockMotion {
    public static void main(String[] args) throws Exception {
        if (args.length != 1) {
            throw new IllegalArgumentException("用法：BlockMotion <out.txt>");
        }

        // 与 BlockLight 一致：先固定版本并完成原版注册表 bootstrap。
        Class<?> versionClass = Class.forName("aa");       // DetectedVersion
        Class<?> detected = Class.forName("r");            // DetectedVersion.BUILT_IN
        Object version = detected.getField("a").get(null);
        Class<?> shared = Class.forName("w");              // SharedConstants
        shared.getMethod("a", versionClass).invoke(null, version);
        Class.forName("amv").getMethod("a").invoke(null);  // Bootstrap.bootStrap

        Class<?> blockClass = Class.forName("dzq");        // Block
        Field registryField = blockClass.getDeclaredField("k");
        registryField.setAccessible(true);
        Object registry = registryField.get(null);

        Method size = registry.getClass().getDeclaredMethod("d");
        Method byId = registry.getClass().getDeclaredMethod("a", int.class);
        size.setAccessible(true);
        byId.setAccessible(true);

        Class<?> stateBase = Class.forName("eog$a");       // BlockBehaviour$BlockStateBase
        Method blocksMotion = stateBase.getDeclaredMethod("d");
        blocksMotion.setAccessible(true);
        Method solidRender = stateBase.getDeclaredMethod("s");
        solidRender.setAccessible(true);

        int count = (Integer) size.invoke(registry);
        StringBuilder out = new StringBuilder(count * 8);
        out.append("# Minecraft 1.21.11 block state blocksMotion/solidRender table\n");
        out.append("# id blocksMotion(0|1) solidRender(0|1)\n");
        int positive = 0;
        int solidPositive = 0;
        for (int id = 0; id < count; id++) {
            Object state = byId.invoke(registry, id);
            if (state == null) {
                throw new IllegalStateException("方块状态 ID " + id + " 为空");
            }
            boolean motion = (Boolean) blocksMotion.invoke(state);
            boolean solid = (Boolean) solidRender.invoke(state);
            out.append(id).append(' ').append(motion ? '1' : '0').append(' ').append(solid ? '1' : '0').append('\n');
            if (motion) {
                positive++;
            }
            if (solid) {
                solidPositive++;
            }
        }
        Files.writeString(Path.of(args[0]), out.toString());
        System.out.println("wrote " + count + " states (" + positive + " blocksMotion, " + solidPositive + " solidRender) to " + args[0]);
    }
}
