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
        String out = DiagnosticLog.report("test", "Android test", raw, "state=connecting streams=0/20");
        for (String value : new String[]{"private-invite", "private", "token-value", "my password", "secret-value", secret,
                "obfuscation-secret", "bearer-secret", "session-secret", "11111111-2222-3333-4444-555555555555"}) {
            if (out.contains(value)) throw new AssertionError("Secret leaked: " + value);
        }
        if (!out.contains("timeout=15s") || !out.contains("streams=0/20")) throw new AssertionError("Diagnostic details lost");
        String large = DiagnosticLog.report("test", "Android", "entry\n".repeat(100000), "last failure");
        if (large.length() > DiagnosticLog.MAX_CHARS || !large.contains("last failure")) throw new AssertionError("Unbounded log or missing tail");
        System.out.println("DiagnosticLogTest passed");
    }
}
