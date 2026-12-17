package online.gooog1111.orcheroute;

import java.time.Instant;
import java.util.ArrayDeque;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Bounded, shareable diagnostics; never export raw configuration or credentials. */
final class DiagnosticLog {
    static final int MAX_CHARS = 256 * 1024;
    private static final int MAX_ENTRY_CHARS = 4096;
    private static final Pattern URL = Pattern.compile("(?i)\\b[a-z][a-z0-9+.-]*://[^\\s\\\"'<>]+");
    private static final Pattern HEADER = Pattern.compile("(?im)(authorization|(?:set-)?cookie)\\s*[:=][^\\r\\n]*");
    private static final Pattern SECRET = Pattern.compile("(?i)([\\\"']?[a-z0-9_-]*(?:token|key|secret|password|passwd|uuid|clientid|sid|session_id|credential)[a-z0-9_-]*[\\\"']?\\s*[:=]\\s*)(?:\\\"[^\\\"]*\\\"|'[^']*'|[^\\s,;}]+)");
    private static final Pattern ARG_SECRET = Pattern.compile("(?i)(--?[a-z0-9_-]*(?:token|key|secret|password)[a-z0-9_-]*\\s+)[^\\s]+");
    private static final Pattern UUID = Pattern.compile("(?i)\\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\\b");
    private static final Pattern LONG_TOKEN = Pattern.compile("[A-Za-z0-9_+/=-]{40,}");
    private static final Pattern LOGCAT_TIME = Pattern.compile("^\\s*(\\d{10})\\.(\\d{3})\\d*\\s");
    private static final Pattern PRIVATE_MATERIAL = Pattern.compile("(?i)\\b(?:private[_ -]?key|pre[_ -]?shared[_ -]?key)\\b|(?:^|\\s)(?:proxies|proxy-groups|cached_links|invitation_urls)\\s*:");

    static String sanitize(String text) {
        String value = text == null ? "" : text.replace("\\/", "/");
        value = URL.matcher(value).replaceAll("[URL]");
        value = HEADER.matcher(value).replaceAll("$1: [REDACTED]");
        value = SECRET.matcher(value).replaceAll("$1[REDACTED]");
        value = ARG_SECRET.matcher(value).replaceAll("$1[REDACTED]");
        value = UUID.matcher(value).replaceAll("[UUID]");
        return LONG_TOKEN.matcher(value).replaceAll("[TOKEN]");
    }

    static String report(String version, String device, String recorded) {
        String header = "OrcheRoute " + version + "\n" + device + "\n"
                + Instant.now() + "\n\n";
        String logs = sanitize(recorded);
        int available = MAX_CHARS - header.length();
        if (logs.length() > available) logs = "[Earlier entries omitted]\n" + logs.substring(logs.length() - available + 32);
        return header + logs;
    }

    static final class Recording {
        private final long startedAt;
        private final ArrayDeque<String> entries = new ArrayDeque<>();
        private int size;
        private boolean omitted;
        private boolean active = true;

        Recording(long startedAt) {
            this.startedAt = startedAt;
            event("Запись начата");
        }

        synchronized void event(String message) {
            if (active) append(Instant.now() + " [OrcheRoute] " + message);
        }

        synchronized void systemLine(String line) {
            if (!active || line.length() > MAX_ENTRY_CHARS) return;
            Matcher timestamp = LOGCAT_TIME.matcher(line);
            if (!timestamp.find()) return;
            long millis = Long.parseLong(timestamp.group(1)) * 1000 + Long.parseLong(timestamp.group(2));
            if (millis >= startedAt) append(line);
        }

        synchronized void stop() {
            if (!active) return;
            event("Запись остановлена");
            active = false;
        }

        synchronized String snapshot() {
            return (omitted ? "[Ранние записи вытеснены]\n" : "") + String.join("", entries);
        }

        private void append(String line) {
            if (line.length() > MAX_ENTRY_CHARS || PRIVATE_MATERIAL.matcher(line).find()) return;
            String safe = sanitize(line) + "\n";
            while (size + safe.length() > MAX_CHARS - 512 && !entries.isEmpty()) {
                size -= entries.removeFirst().length();
                omitted = true;
            }
            entries.addLast(safe);
            size += safe.length();
        }
    }
}
