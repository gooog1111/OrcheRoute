package online.gooog1111.orcheroute;

import java.io.ByteArrayOutputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import freeturnbridge.Freeturnbridge;

final class DiagnosticLogCollector {
    static String collect() {
        String nativeLog;
        try { nativeLog = "State: " + Freeturnbridge.stateJSON() + "\nTunnel: " + Freeturnbridge.tunnelStatsJSON() + "\n" + Freeturnbridge.dumpLogs(); }
        catch (Throwable error) { nativeLog = "Native log unavailable: " + error.getClass().getSimpleName(); }
        String systemLog;
        Process process = null;
        ExecutorService reader = Executors.newSingleThreadExecutor();
        try {
            process = new ProcessBuilder("logcat", "-d", "-t", "1500", "-v", "threadtime",
                    "OrcheRouteFreeTURN:V", "OrcheRouteEngine:V", "GoLog:V", "AndroidRuntime:E", "*:S")
                    .redirectErrorStream(true).start();
            final InputStream input = process.getInputStream();
            Future<String> result = reader.submit(() -> {
                try (InputStream stream = input; ByteArrayOutputStream out = new ByteArrayOutputStream()) {
                    byte[] buffer = new byte[4096];
                    while (out.size() < DiagnosticLog.MAX_CHARS) {
                        int count = stream.read(buffer, 0, Math.min(buffer.length, DiagnosticLog.MAX_CHARS - out.size()));
                        if (count < 0) break;
                        out.write(buffer, 0, count);
                    }
                    return new String(out.toByteArray(), StandardCharsets.UTF_8);
                }
            });
            systemLog = result.get(5, TimeUnit.SECONDS);
        } catch (Exception error) { systemLog = "Android log unavailable: " + error.getClass().getSimpleName(); }
        finally {
            if (process != null) process.destroy();
            reader.shutdownNow();
        }
        return DiagnosticLog.report(BuildConfig.VERSION_NAME,
                "Android " + android.os.Build.VERSION.RELEASE + " / " + android.os.Build.MANUFACTURER + " " + android.os.Build.MODEL,
                nativeLog, systemLog);
    }
}
