package online.gooog1111.orcheroute;

import android.os.SystemClock;

import org.json.JSONObject;
import org.json.JSONException;

import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.function.BooleanSupplier;
import java.util.function.IntPredicate;

import mobilecore.Mobilecore;

/** Optional binding: builds without the native adapter do not list its nodes. */
final class TelemostClient {
    private static final Binding BINDING = Binding.load();

    private TelemostClient() { }

    static boolean available() { return BINDING != null; }

    static boolean requiresActivation(JSONObject proxy) {
        if (proxy == null) return false;
        String type = proxy.optString("type");
        return "freeturn".equals(type) || "telemost".equals(type);
    }

    static String parse(String links, String source) throws JSONException {
        if (BINDING == null) return Mobilecore.parseSubscription(links, source);
        try { return (String) BINDING.parse.invoke(null, links, source); }
        catch (ReflectiveOperationException | LinkageError failure) { throw new JSONException("Не удалось разобрать подписку Телемоста"); }
    }

    static String config(String profile, String state, String routes, String dns) throws Exception {
        if (BINDING == null) throw new IllegalStateException("Телемост не включён в эту сборку");
        return (String) BINDING.config.invoke(null, profile, state, routes, dns);
    }

    static String start(String profile, IntPredicate protect, BooleanSupplier stopping) throws Exception {
        if (BINDING == null) throw new IllegalStateException("Телемост не включён в эту сборку");
        Object protector = Proxy.newProxyInstance(BINDING.protector.getClassLoader(),
                new Class<?>[]{BINDING.protector}, (proxy, method, args) -> {
                    if ("protect".equals(method.getName()) && args != null && args.length == 1) {
                        return !stopping.getAsBoolean() && protect.test(((Number) args[0]).intValue());
                    }
                    if ("hashCode".equals(method.getName())) return System.identityHashCode(proxy);
                    if ("equals".equals(method.getName())) return proxy == args[0];
                    return "TelemostSocketProtector";
                });
        long cleanupDeadline = SystemClock.elapsedRealtime() + 5_000L;
        while ("stopping".equals(currentStatus()) && !stopping.getAsBoolean()
                && SystemClock.elapsedRealtime() < cleanupDeadline) Thread.sleep(100);
        if (stopping.getAsBoolean()) throw new IllegalStateException("Подключение Телемоста отменено");
        DiagnosticLogCollector.event("Телемост: подключение к каналу");
        String error = (String) BINDING.start.invoke(null, profile, protector);
        if (!error.isEmpty()) throw new IllegalStateException("Не удалось запустить Телемост: " + error);
        boolean ready = false;
        try {
            long deadline = SystemClock.elapsedRealtime() + 40_000L;
            while (!stopping.getAsBoolean() && SystemClock.elapsedRealtime() < deadline) {
                String raw = (String) BINDING.status.invoke(null);
                String status = new JSONObject(raw).optString("status");
                if ("ready".equals(status)) {
                    ready = true;
                    DiagnosticLogCollector.event("Телемост: канал готов, локальный прокси запущен");
                    return raw;
                }
                if ("failed".equals(status) || "stopped".equals(status)) break;
                Thread.sleep(100);
            }
            throw new IllegalStateException("Телемост не установил соединение");
        } finally {
            if (!ready) {
                DiagnosticLogCollector.event("Телемост: канал не готов");
                stop();
            }
        }
    }

    static void stop() {
        if (BINDING == null) return;
        try { BINDING.stop.invoke(null); }
        catch (ReflectiveOperationException | LinkageError ignored) { }
    }

    static String currentStatus() throws Exception {
        if (BINDING == null) return "stopped";
        return new JSONObject((String) BINDING.status.invoke(null)).optString("status");
    }

    private record Binding(Class<?> protector, Method start, Method status, Method stop, Method parse, Method config) {
        static Binding load() {
            try {
                ClassLoader loader = TelemostClient.class.getClassLoader();
                Class<?> adapter = Class.forName("mobileadapter.Mobileadapter", false, loader);
                Class<?> protector = Class.forName("mobileadapter.SocketProtector", false, loader);
                return new Binding(protector, adapter.getMethod("start", String.class, protector),
                        adapter.getMethod("status"), adapter.getMethod("stop"),
                        Mobilecore.class.getMethod("parseSubscriptionWithTelemost", String.class, String.class),
                        Mobilecore.class.getMethod("buildTelemostProfileConfig", String.class, String.class, String.class, String.class));
            } catch (ReflectiveOperationException | LinkageError unavailable) {
                return null;
            }
        }
    }
}
