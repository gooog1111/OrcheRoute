package online.gooog1111.orcheroute;

public final class DiagnosticLogTest {
    public static void main(String[] args) {
        String secret = "abcdefghijklmnopqrstuvwxyz1234567890ABCDEFGH=";
        String raw = "session: connect timeout: no stream connected within the deadline (timeout=15s)\n"
                + "https://vk.com/call/join/private-invite\nhttps:\\/\\/example.test/subscription/private\n"
                + "vless://11111111-2222-3333-4444-555555555555@host:443\n"
                + "{\"access_token\":\"token-value\",\"password\":\"my password\",\"secret\":\"secret-value\"}\n"
                + "PrivateKey = " + secret + "\n-obf-key obfuscation-secret\nAuthorization: Bearer bearer-secret\n"
                + "Cookie: sid=session-secret\n11111111-2222-3333-4444-555555555555\n" + secret;
        String out = DiagnosticLog.report("test", "Android test", raw + "\nstate=connecting streams=0/20");
        for (String value : new String[]{"private-invite", "private", "token-value", "my password", "secret-value", secret,
                "obfuscation-secret", "bearer-secret", "session-secret", "11111111-2222-3333-4444-555555555555"}) {
            if (out.contains(value)) throw new AssertionError("Secret leaked: " + value);
        }
        if (!out.contains("timeout=15s") || !out.contains("streams=0/20")) throw new AssertionError("Diagnostic details lost");
        String large = DiagnosticLog.report("test", "Android", "entry\n".repeat(100000) + "last failure");
        if (large.length() > DiagnosticLog.MAX_CHARS || !large.contains("last failure")) throw new AssertionError("Unbounded log or missing tail");
        DiagnosticLog.Recording recording = new DiagnosticLog.Recording(1_700_000_000_500L);
        recording.systemLine("1700000000.499  123  124 I GoLog: stale message");
        recording.systemLine("1700000000.505  123  124 I GoLog: new message");
        recording.systemLine("1700000000.506  123  124 I OrcheRouteEngine: ss://sensitive-profile");
        recording.systemLine("1700000000.507  123  124 I GoLog: PrivateKey=unlabeled-raw-material");
        recording.event("Телемост/Mihomo traffic B/s: rx=0 tx=0");
        recording.stop();
        recording.event("after stop");
        recording.systemLine("1700000001.001  123  124 I GoLog: after stop");
        String snapshot = recording.snapshot();
        if (!snapshot.contains("new message") || !snapshot.contains("Телемост/Mihomo")) throw new AssertionError("Missing new diagnostics");
        for (String value : new String[]{"stale message", "sensitive-profile", "unlabeled-raw-material", "after stop"}) {
            if (snapshot.contains(value)) throw new AssertionError("Unexpected entry: " + value);
        }
        DiagnosticLog.Recording ring = new DiagnosticLog.Recording(0L);
        ring.event("oldest");
        for (int i = 0; i < 300; i++) ring.event("sample ".repeat(480));
        ring.event("latest");
        String bounded = ring.snapshot();
        if (bounded.length() > DiagnosticLog.MAX_CHARS || bounded.contains("oldest") || !bounded.contains("latest")) {
            throw new AssertionError("Incorrect rolling buffer");
        }
        System.out.println("DiagnosticLogTest passed");
    }
}
