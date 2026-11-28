//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// BlockLight：从官方 Minecraft 服务端 jar 导出每个方块状态的光照属性。
//
// 输出格式（UTF-8 文本，每行一条；# 开头为注释）：
//   <state id> <lightEmission> <lightBlock>
//
// 原版类名是混淆名（1.21.11）：
//   dzq    = Block              dzq.k = BLOCK_STATE_REGISTRY (IdMapper)
//   eog$a  = BlockBehaviour$BlockStateBase
//            k() = getLightEmission, g() = getLightBlock
//   jj     = IdMapper           d() = size, a(int) = byId
//
// 运行方式（classpath = 官方 server jar + 官方依赖库）：
//   javac -cp "" -d out tools/vgoracle/BlockLight.java
//   java -cp "out:<server.jar>:<libraries>/*" oracle.BlockLight <out.txt>
package oracle;

import java.lang.reflect.*;
import java.nio.file.Files;
import java.nio.file.Path;

public final class BlockLight {
    public static void main(String[] args) throws Exception {
        if (args.length != 1) {
            throw new IllegalArgumentException("用法：BlockLight <out.txt>");
        }

        // 与 vgoracle 其他导出器一致，先固定版本并完成原版注册表 bootstrap，
        // 否则 Block.BLOCK_STATE_REGISTRY 可能尚未填充。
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
        Method emission = stateBase.getDeclaredMethod("k"); // getLightEmission
        Method lightBlock = stateBase.getDeclaredMethod("g"); // getLightBlock
        emission.setAccessible(true);
        lightBlock.setAccessible(true);

        int count = (Integer) size.invoke(registry);
        StringBuilder out = new StringBuilder(count * 12);
        out.append("# Minecraft 1.21.11 block state light table\n");
        out.append("# id lightEmission lightBlock\n");
        int nonNull = 0;
        for (int id = 0; id < count; id++) {
            Object state = byId.invoke(registry, id);
            if (state == null) {
                throw new IllegalStateException("方块状态 ID " + id + " 为空");
            }
            int emit = (Integer) emission.invoke(state);
            int filter = (Integer) lightBlock.invoke(state);
            if (emit < 0 || emit > 15 || filter < 0 || filter > 15) {
                throw new IllegalStateException("方块状态 ID " + id + " 光照越界：emit=" + emit + " block=" + filter);
            }
            out.append(id).append(' ').append(emit).append(' ').append(filter).append('\n');
            nonNull++;
        }
        Files.writeString(Path.of(args[0]), out.toString());
        System.out.println("wrote " + nonNull + " block states to " + args[0]);
    }
}
