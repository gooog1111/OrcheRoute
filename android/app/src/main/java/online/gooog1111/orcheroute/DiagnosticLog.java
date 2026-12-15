package online.gooog1111.orcheroute;

import java.util.regex.Pattern;

/** Bounded, shareable diagnostics; never export raw configuration or credentials. */
final class DiagnosticLog {
    static final int MAX_CHARS = 256 * 1024;
    private static final Pattern URL = Pattern.compile("(?i)(?:https?|vless|trojan|hysteria2|hy2|freeturn|vkcall|orcheroute)://[^\\s\\\"'<>]+");
    private static final Pattern HEADER = Pattern.compile("(?im)(authorization|(?:set-)?cookie)\\s*[:=][^\\r\\n]*");
    private static final Pattern SECRET = Pattern.compile("(?i)([\\\"']?[a-z0-9_-]*(?:token|key|secret|password|passwd|uuid|clientid|sid|session_id|credential)[a-z0-9_-]*[\\\"']?\\s*[:=]\\s*)(?:\\\"[^\\\"]*\\\"|'[^']*'|[^\\s,;}]+)");
    private static final Pattern ARG_SECRET = Pattern.compile("(?i)(--?[a-z0-9_-]*(?:token|key|secret|password)[a-z0-9_-]*\\s+)[^\\s]+");
    private static final Pattern UUID = Pattern.compile("(?i)\\b[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\\b");
    private static final Pattern LONG_TOKEN = Pattern.compile("[A-Za-z0-9_+/=-]{40,}");

    static String sanitize(String text) {
        String value = text == null ? "" : text.replace("\\/", "/");
        value = URL.matcher(value).replaceAll("[URL]");
        value = HEADER.matcher(value).replaceAll("$1: [REDACTED]");
        value = SECRET.matcher(value).replaceAll("$1[REDACTED]");
        value = ARG_SECRET.matcher(value).replaceAll("$1[REDACTED]");
        value = UUID.matcher(value).replaceAll("[UUID]");
        return LONG_TOKEN.matcher(value).replaceAll("[TOKEN]");
    }

    static String report(String version, String device, String nativeLog, String systemLog) {
        String header = "OrcheRoute " + version + "\n" + device + "\n"
                + java.time.Instant.now() + "\n\n";
        String logs = sanitize("=== VK / FreeTURN ===\n" + nativeLog + "\n\n=== Android ===\n" + systemLog);
        int available = MAX_CHARS - header.length();
        if (logs.length() > available) logs = "[Earlier entries omitted]\n" + logs.substring(logs.length() - available + 32);
        return header + logs;
    }
}
