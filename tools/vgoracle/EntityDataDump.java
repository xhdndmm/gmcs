//[https://github.com/xhdmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// EntityDataDump：从官方 Minecraft jar 反射导出全部实体类的
// EntityDataAccessor（索引 + 序列化器协议 ID）与 EntityDataSerializers
// 注册表，作为实体元数据的 ground truth（见 docs/PACKET_ORACLE.md 与
// internal/server/entity_metadata_audit_test.go）。
//
// 模式与 DisplayEntityData.java 相同：先 SharedConstants.tryDetectVersion()
// + Bootstrap.bootStrap()，再按类扫描。注意 1.21.11 的客户端 jar 采用
// 根包扁平混淆，因此这里扫描 jar 内全部根级类并按"是否继承 Entity"过滤。
//
// 运行方式（classpath = 官方 jar + 官方依赖库）：
//   javac -cp "@classpath.txt" -d out tools/vgoracle/EntityDataDump.java
//   java -cp "out:@classpath.txt" oracle.EntityDataDump <官方 jar>
// 输出行格式（stdout 可能带 log4j 前缀）：
//   SER|<obfField>|<id>|<generic>            序列化器注册表
//   JARCOUNT|<n>                             参与扫描的类数量
//   ACC|<obfClass>|<obfField>|<index>|<serializerId>|<generic>
//   DONE|<obfClass>|<父类链>                 实体类及继承链
//   SKIP|<obfClass>|<原因>                   初始化失败（客户端渲染类等）
// 混淆名可用 Mojang 官方映射（client.txt / server.txt）还原为官方名。
package oracle;

import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Collections;
import java.util.Enumeration;
import java.util.List;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;

public final class EntityDataDump {
    public static void main(String[] args) throws Exception {
        // SharedConstants.tryDetectVersion()，随后 Bootstrap.bootStrap()。
        // 不初始化这些，实体类静态块里的 defineId 会因注册表未就绪而失败。
        Class.forName("w").getDeclaredMethod("a").invoke(null);
        Class.forName("amv").getDeclaredMethod("a").invoke(null);

        Class<?> entityClass = Class.forName("cgk");        // net.minecraft.world.entity.Entity
        Class<?> accessorClass = Class.forName("alw");      // EntityDataAccessor
        Class<?> serializerClass = Class.forName("alx");    // EntityDataSerializer
        Class<?> serializersClass = Class.forName("aly");   // EntityDataSerializers
        java.lang.reflect.Method serializedId = serializersClass.getDeclaredMethod("b", serializerClass);
        serializedId.setAccessible(true);

        // EntityDataSerializers 注册表：字段名 → 协议 ID。
        for (Field f : serializersClass.getDeclaredFields()) {
            if (!Modifier.isStatic(f.getModifiers()) || !f.getType().equals(serializerClass)) continue;
            f.setAccessible(true);
            Object ser = f.get(null);
            int id = (Integer) serializedId.invoke(null, ser);
            System.out.println("SER|" + f.getName() + "|" + id + "|" + f.getGenericType());
        }

        // 扫描 jar 内全部根级类（1.21.11 客户端 jar 为根包扁平混淆），初始化后
        // 按"继承链包含 Entity"过滤出实体类。defineId 的索引按定义类分配，
        // 与初始化顺序无关。
        JarFile jar = new JarFile(args[0]);
        List<String> names = new ArrayList<>();
        for (Enumeration<JarEntry> e = jar.entries(); e.hasMoreElements();) {
            String n = e.nextElement().getName();
            if (!n.endsWith(".class")) continue;
            if (n.contains("$") || n.contains("module-info") || n.startsWith("META-INF")) continue;
            names.add(n.substring(0, n.length() - 6).replace('/', '.'));
        }
        jar.close();
        Collections.sort(names);
        System.out.println("JARCOUNT|" + names.size());

        // accessor 实例的字段（混淆名来自官方映射 EntityDataAccessor 块）：
        //   int id -> a；EntityDataSerializer serializer -> b。
        for (String name : names) {
            Class<?> type;
            try {
                type = Class.forName(name, true, EntityDataDump.class.getClassLoader());
            } catch (Throwable t) {
                System.out.println("SKIP|" + name + "|" + t.getClass().getSimpleName());
                continue;
            }
            boolean isEntity = false;
            for (Class<?> c = type; c != null; c = c.getSuperclass()) {
                if (c == entityClass) { isEntity = true; break; }
            }
            if (!isEntity) continue;
            StringBuilder chain = new StringBuilder();
            for (Class<?> c = type.getSuperclass(); c != null; c = c.getSuperclass()) {
                if (chain.length() > 0) chain.append(" < ");
                chain.append(c.getName());
            }
            for (Field f : type.getDeclaredFields()) {
                if (!Modifier.isStatic(f.getModifiers()) || !f.getType().equals(accessorClass)) continue;
                f.setAccessible(true);
                Object acc = f.get(null);
                if (acc == null) {
                    System.out.println("ACC|" + type.getName() + "|" + f.getName() + "|null|||");
                    continue;
                }
                int id;
                Object ser;
                try {
                    Field idField = acc.getClass().getDeclaredField("a");
                    idField.setAccessible(true);
                    id = idField.getInt(acc);
                    Field serField = acc.getClass().getDeclaredField("b");
                    serField.setAccessible(true);
                    ser = serField.get(acc);
                } catch (Throwable t) {
                    System.out.println("ACC|" + type.getName() + "|" + f.getName() + "|err|" + t + "|");
                    continue;
                }
                int serId = -1;
                try { serId = (Integer) serializedId.invoke(null, ser); } catch (Throwable ignored) {}
                System.out.println("ACC|" + type.getName() + "|" + f.getName() + "|" + id + "|" + serId + "|" + f.getGenericType());
            }
            System.out.println("DONE|" + type.getName() + "|" + chain);
        }
    }
}
