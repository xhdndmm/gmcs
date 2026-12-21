//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// packetoracle：用 1.21.11 客户端 jar 的真实 clientbound StreamCodec 解码
// gmcs 编码的包，校验字段布局、序列化器与 Holder 编码。
//
// 该文件按 1.21.11 的混淆名反射访问官方类；升级 Minecraft 版本时必须同步
// 更新这里的类名/字段名（见 docs/CONTRIBUTING.md 第 3 节）。不要在 oracle 里
// 手写字段解析，否则会失去“官方解码器真值”的意义。
//
// 输入（stdin，每行一个用例）：<play|configuration|login> <十六进制字节>
// 十六进制字节必须包含包 ID（VarInt），与网络上的包负载一致。
// 输出（stdout，每行一个 JSON）：{"ok":bool,"class":"...","remaining":n}
// 或 {"ok":false,"error":"...","remaining":n}。
//
// 运行需要客户端 jar 与官方依赖 jar；仓库内的 Go 测试会负责拼 classpath。
package oracle;

import io.netty.buffer.ByteBuf;
import io.netty.buffer.Unpooled;
import java.io.BufferedReader;
import java.io.FileDescriptor;
import java.io.FileOutputStream;
import java.io.InputStreamReader;
import java.io.PrintStream;
import java.lang.reflect.*;
import java.util.*;
import java.util.function.Function;
import java.util.stream.Collectors;

public final class ClientOracle {
    static Object registryAccess;
    static final PrintStream OUT = new PrintStream(new FileOutputStream(FileDescriptor.out), true);

    public static void main(String[] args) throws Exception {
        // SharedConstants.tryDetectVersion()，随后 Bootstrap.bootStrap()。
        // 不初始化这些，注册表与游戏版本相关的 codec 会抛 "Game version not set"。
        Class.forName("w").getDeclaredMethod("a").invoke(null);
        Class.forName("amv").getDeclaredMethod("a").invoke(null);

        Class<?> builtin = Class.forName("mi");
        Field writable = builtin.getDeclaredField("aU");
        writable.setAccessible(true);
        Class<?> registryAccessClass = Class.forName("jr");
        Object builtinAccess = registryAccessClass
                .getDeclaredMethod("a", Class.forName("jq"))
                .invoke(null, writable.get(null));
        // 官方客户端在 Configuration 阶段同步动态注册表；这里从 client.jar
        // 内嵌的 vanilla 数据包加载同一批注册表（dimension_type/chat_type/
        // damage_type/生物变体等），使依赖动态注册表的包也能被真实 codec 解码。
        registryAccess = loadDataPackRegistries(builtinAccess);

        Object playCodec = playCodec();
        Object configurationCodec = configurationCodec();
        Object loginCodec = loginCodec();

        BufferedReader reader = new BufferedReader(new InputStreamReader(System.in));
        String line;
        while ((line = reader.readLine()) != null) {
            line = line.trim();
            if (line.isEmpty() || line.startsWith("#")) {
                continue;
            }
            int space = line.indexOf(' ');
            if (space <= 0) {
                OUT.println(errorJSON("invalid input line", 0));
                continue;
            }
            String stage = line.substring(0, space);
            byte[] payload;
            try {
                payload = hex(line.substring(space + 1));
            } catch (RuntimeException e) {
                OUT.println(errorJSON("invalid hex: " + e.getMessage(), 0));
                continue;
            }
            Object codec;
            if (stage.equals("play")) {
                codec = playCodec;
            } else if (stage.equals("configuration")) {
                codec = configurationCodec;
            } else if (stage.equals("login")) {
                codec = loginCodec;
            } else {
                OUT.println(errorJSON("unknown stage: " + stage, payload.length));
                continue;
            }
            OUT.println(decode(codec, payload));
        }
    }

    static Object loadDataPackRegistries(Object builtinAccess) throws Exception {
        Class<?> repositoryClass = Class.forName("bak");
        Object repository = Class.forName("ban").getMethod("c").invoke(null);
        repositoryClass.getMethod("a").invoke(repository);
        repositoryClass.getMethod("b", Collection.class)
                .invoke(repository, Collections.singletonList("vanilla"));
        Object packs = repositoryClass.getMethod("h").invoke(repository);
        Class<?> packType = Class.forName("azn");
        Object resourceManager = Class.forName("bas")
                .getConstructor(packType, List.class)
                .newInstance(packType.getField("b").get(null), packs);
        try {
            // 与 WorldLoader 相同的加载顺序：先给内建注册表绑定数据包标签，
            // 再加载 worldgen 动态注册表，最后加载 dimension 注册表。
            Class<?> tagLoader = Class.forName("beg");
            Class<?> resourceManagerClass = Class.forName("baz");
            Class<?> registryAccessClass = Class.forName("jr");
            Object pending = tagLoader
                    .getMethod("a", resourceManagerClass, registryAccessClass)
                    .invoke(null, resourceManager, builtinAccess);
            Object resolved = tagLoader
                    .getMethod("a", Class.forName("jr$b"), List.class)
                    .invoke(null, builtinAccess, pending);

            Class<?> registryDataLoader = Class.forName("amp");
            Method load = registryDataLoader.getMethod("a", resourceManagerClass, List.class, List.class);
            Object worldgen = load.invoke(null, resourceManager, resolved,
                    registryDataLoader.getField("a").get(null));

            List<Object> combined = new ArrayList<>((List<?>) resolved);
            Object worldgenLookups = Class.forName("jf$a").getMethod("c").invoke(worldgen);
            combined.addAll(((java.util.stream.Stream<?>) worldgenLookups).collect(Collectors.toList()));
            Object dimensions = load.invoke(null, resourceManager, combined,
                    registryDataLoader.getField("b").get(null));

            Map<Object, Object> merged = new LinkedHashMap<>();
            for (Object access : new Object[]{builtinAccess, worldgen, dimensions}) {
                java.util.stream.Stream<?> entries = (java.util.stream.Stream<?>)
                        registryAccessClass.getMethod("a").invoke(access);
                for (Object entry : entries.collect(Collectors.toList())) {
                    Object key = entry.getClass().getMethod("a").invoke(entry);
                    Object registry = entry.getClass().getMethod("b").invoke(entry);
                    merged.put(key, registry);
                }
            }
            Object access = Class.forName("jr$c").getConstructor(Map.class).newInstance(merged);
            return registryAccessClass.getMethod("e").invoke(access);
        } finally {
            try {
                resourceManager.getClass().getMethod("close").invoke(resourceManager);
            } catch (Exception ignored) {
            }
        }
    }

    static Object loginCodec() throws Exception {
        // LoginProtocols.CLIENTBOUND 是已构建的 clientbound login 协议。
        return Class.forName("akv").getField("d").get(null);
    }

    static Object playCodec() throws Exception {
        // GameProtocols.c 是 clientbound play 的 ProtocolInfoBuilder。
        Object base = Class.forName("aia").getField("c").get(null);
        Object decorator = Class.forName("xq")
                .getMethod("a", Class.forName("jr"))
                .invoke(null, registryAccess);
        return Class.forName("abe")
                .getMethod("a", Function.class)
                .invoke(base, decorator);
    }

    static Object configurationCodec() throws Exception {
        // ConfigurationProtocols.d 是已构建的 clientbound configuration 协议。
        return Class.forName("acp").getField("d").get(null);
    }

    static String decode(Object protocolInfo, byte[] payload) {
        ByteBuf raw = Unpooled.wrappedBuffer(payload);
        try {
            Object registryBuffer = Class.forName("xq")
                    .getConstructor(ByteBuf.class, Class.forName("jr"))
                    .newInstance(raw, registryAccess);
            Object streamCodec = Class.forName("xn")
                    .getMethod("c")
                    .invoke(protocolInfo);
            Method decode = streamCodec.getClass().getMethod("decode", Object.class);
            decode.setAccessible(true);
            Object packet = decode.invoke(streamCodec, registryBuffer);
            int remaining = raw.readableBytes();
            String className = packet.getClass().getName();
            if (remaining != 0) {
                return "{\"ok\":false,\"class\":\"" + escape(className)
                        + "\",\"error\":\"decoder left trailing bytes\",\"remaining\":"
                        + remaining + "}";
            }
            return "{\"ok\":true,\"class\":\"" + escape(className) + "\",\"remaining\":0}";
        } catch (InvocationTargetException e) {
            Throwable cause = e.getCause();
            return errorJSON(describe(cause == null ? e : cause), raw.readableBytes());
        } catch (Throwable t) {
            return errorJSON(describe(t), raw.readableBytes());
        }
    }


    static String describe(Throwable t) {
        StringBuilder out = new StringBuilder();
        Throwable current = t;
        int depth = 0;
        while (current != null && depth < 6) {
            if (depth > 0) {
                out.append(" <- ");
            }
            out.append(current.getClass().getSimpleName()).append(": ").append(current.getMessage());
            current = current.getCause();
            depth++;
        }
        return out.toString();
    }

    static String errorJSON(String message, int remaining) {
        return "{\"ok\":false,\"error\":\"" + escape(message) + "\",\"remaining\":"
                + remaining + "}";
    }

    static String escape(String value) {
        return value.replace("\\", "\\\\").replace("\"", "\\\"")
                .replace("\n", "\\n").replace("\r", "\\r");
    }

    static byte[] hex(String value) {
        String text = value.replaceAll("\\s", "");
        if ((text.length() & 1) != 0) {
            throw new IllegalArgumentException("odd number of hex digits");
        }
        byte[] result = new byte[text.length() / 2];
        for (int i = 0; i < result.length; i++) {
            result[i] = (byte) Integer.parseInt(text.substring(i * 2, i * 2 + 2), 16);
        }
        return result;
    }
}
