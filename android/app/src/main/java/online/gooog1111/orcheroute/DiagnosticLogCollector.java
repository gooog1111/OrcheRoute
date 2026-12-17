package online.gooog1111.orcheroute;

import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;

/** Opt-in diagnostics shared by the activity, the runtime and the VPN service in this process. */
final class DiagnosticLogCollector {
    private static volatile Session active;
    private static Session last;

    static boolean isRecording() { return active != null; }

    static synchronized boolean hasLog() { return last != null; }

    static synchronized boolean setRecording(boolean enabled) {
        if (enabled == (active != null)) return enabled;
        if (enabled) {
            Session session = new Session();
            active = last = session;
            new Thread(session::readAppLogs, "orcheroute-diagnostics").start();
        } else {
            Session session = active;
            active = null;
            session.recording.stop();
            if (session.process != null) session.process.destroy();
        }
        return isRecording();
    }

    static void event(String message) {
        Session session = active;
        if (session != null) session.recording.event(message);
    }

    static void apiAction(String method, String path) {
        if (!isRecording() || path == null) return;
        switch (method) {
            case "POST": case "PUT": case "PATCH": case "DELETE": break;
            default: return;
        }
        // Keep only fixed route categories; never capture a URL, ID, body or response.
        String scope = "other";
        for (String name : new String[]{"service", "control", "subscriptions", "nodes", "pools",
                "subscription-hwid", "network", "routes", "dns", "components", "qualification"}) {
            if (path.equals("/v1/" + name) || path.startsWith("/v1/" + name + "/")) {
                scope = name;
                break;
            }
        }
        event("API " + method + " " + scope);
    }

    static void traffic(String transport, long download, long upload, long downloadTotal, long uploadTotal) {
        Session session = active;
        if (session != null) session.traffic(transport, download, upload, downloadTotal, uploadTotal);
    }

    static String collect() {
        Session session;
        synchronized (DiagnosticLogCollector.class) { session = last; }
        if (session == null) throw new IllegalStateException("diagnostic_recording_missing");
        return DiagnosticLog.report(BuildConfig.VERSION_NAME,
                "Android " + android.os.Build.VERSION.RELEASE + " / " + android.os.Build.MANUFACTURER + " " + android.os.Build.MODEL,
                session.recording.snapshot());
    }

    private static final class Session {
        private final DiagnosticLog.Recording recording = new DiagnosticLog.Recording(System.currentTimeMillis());
        private Process process; // guarded by DiagnosticLogCollector.class
        private long lastTraffic = -10_000L;
        private String lastTransport = "";

        private synchronized void traffic(String transport, long download, long upload, long downloadTotal, long uploadTotal) {
            long now = android.os.SystemClock.elapsedRealtime();
            if (transport.equals(lastTransport) && now - lastTraffic < 10_000L) return;
            lastTransport = transport;
            lastTraffic = now;
            recording.event(transport + " traffic B/s: rx=" + download + " tx=" + upload
                    + " totals: rx=" + downloadTotal + " tx=" + uploadTotal);
        }

        private void readAppLogs() {
            Process child = null;
            try {
                child = new ProcessBuilder("logcat", "--pid=" + android.os.Process.myPid(),
                        "-v", "threadtime", "-v", "epoch", "-T", "1")
                        .redirectErrorStream(true).start();
                synchronized (DiagnosticLogCollector.class) {
                    if (active != this) return;
                    process = child;
                }
                try (BufferedReader reader = new BufferedReader(new InputStreamReader(child.getInputStream(), StandardCharsets.UTF_8))) {
                    for (String line; active == this && (line = reader.readLine()) != null; ) recording.systemLine(line);
                }
                if (active == this) recording.event("Системный поток журнала недоступен; внутренние события продолжают записываться.");
            } catch (Exception error) {
                if (active == this) recording.event("Системный поток журнала недоступен: " + error.getClass().getSimpleName());
            } finally {
                if (child != null) child.destroy();
                synchronized (DiagnosticLogCollector.class) { process = null; }
            }
        }
    }
}
