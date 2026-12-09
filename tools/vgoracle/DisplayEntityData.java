//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// DisplayEntityData：从官方 1.21.11 服务端 jar 导出 Display 家族
// EntityDataAccessor 的字段编号与索引，供 protocol/server 布局测试使用。
//
// 运行方式（classpath = 官方 server jar + 官方依赖库）：
//   javac -cp "@classpath.txt" -d out tools/vgoracle/DisplayEntityData.java
//   java -cp "out;@classpath.txt" oracle.DisplayEntityData
package oracle;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;

public final class DisplayEntityData {
    public static void main(String[] args) throws Exception {
        Class<?> versionClass = Class.forName("aa");
        Class<?> detected = Class.forName("r");
        Object version = detected.getField("a").get(null);
        Class<?> shared = Class.forName("w");
        shared.getMethod("a", versionClass).invoke(null, version);
        Class.forName("amv").getMethod("a").invoke(null);

        String[] classes = {
            "cgh",   // Display
            "cgh$g", // ItemDisplay
            "cgh$k", // TextDisplay
            "cgh$b", // BlockDisplay
            "che",   // Interaction
            "cgc",   // Living-like base used by Mannequin
            "cze"    // Mannequin
        };
        for (String className : classes) {
            Class<?> type = Class.forName(className);
            System.out.println("[" + className + "]");
            for (Field field : type.getDeclaredFields()) {
                if (!Modifier.isStatic(field.getModifiers())) {
                    continue;
                }
                if (!field.getType().getName().startsWith("alw")) {
                    continue;
                }
                field.setAccessible(true);
                Object accessor = field.get(null);
                Method indexMethod = accessor.getClass().getMethod("a");
                indexMethod.setAccessible(true);
                int index = (Integer) indexMethod.invoke(accessor);
                System.out.println(field.getName() + "=" + index + " type=" + field.getGenericType().getTypeName());
            }
        }

        Class<?> serializers = Class.forName("aly");
        Method serializedId = serializers.getMethod("b", Class.forName("alx"));
        System.out.println("[serializers]");
        for (Field field : serializers.getDeclaredFields()) {
            if (!Modifier.isStatic(field.getModifiers())) {
                continue;
            }
            if (!field.getType().getName().equals("alx")) {
                continue;
            }
            field.setAccessible(true);
            Object serializer = field.get(null);
            int id = (Integer) serializedId.invoke(null, serializer);
            System.out.println(field.getName() + "=" + id);
        }
    }
}
