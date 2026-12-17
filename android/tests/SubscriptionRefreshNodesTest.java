package online.gooog1111.orcheroute;

import org.json.JSONArray;
import org.json.JSONObject;

public final class SubscriptionRefreshNodesTest {
    public static void main(String[] args) throws Exception {
        JSONObject subscription = new JSONObject().put("id", "sub").put("name", "Source");
        JSONObject kept = proxy("SUB-a1a1a1a1a1a1 Kept", "vless");
        JSONObject added = proxy("SUB-b2b2b2b2b2b2 New", "trojan");
        JSONObject removed = proxy("SUB-c3c3c3c3c3c3 Removed", "vless");
        JSONObject oldCall = proxy("SUB-d4d4d4d4d4d4 Telemost", "telemost").put("server", "old.invalid");
        JSONObject newCall = proxy(oldCall.getString("name"), "telemost").put("server", "new.invalid");
        JSONObject other = tested("other", proxy("OTHER-e5e5e5e5e5e5 Other", "vless"));
        JSONArray original = new JSONArray().put(tested("sub", removed)).put(other)
                .put(tested("sub", kept)).put(tested("sub", oldCall));
        JSONArray downloaded = new JSONArray().put(added).put(kept).put(newCall).put(kept);
        JSONArray result = MobileRepository.replaceDownloadedNodes(original, subscription, downloaded);

        require(result.length() == 4, "keep all distinct downloaded nodes and the other subscription");
        require(result.getJSONObject(0) == other, "do not rewrite other subscriptions");
        JSONObject fresh = result.getJSONObject(1);
        require(fresh.getString("id").equals(added.getString("name")) && !fresh.getBoolean("alive")
                && fresh.getLong("last_tested_at") == 0 && !fresh.has("score"), "new server starts untested");
        JSONObject unchanged = result.getJSONObject(2);
        require(unchanged.getString("id").equals(kept.getString("name")) && unchanged.getBoolean("alive")
                && unchanged.getInt("delay_ms") == 47 && unchanged.getInt("score") == 80
                && unchanged.getLong("last_tested_at") == 123, "preserve prior results for the same server");
        JSONObject call = result.getJSONObject(3);
        require(!call.getBoolean("alive") && call.getBoolean("activation_required")
                && call.getJSONObject("proxy").getString("server").equals("new.invalid"), "a changed call gateway needs activation");
        require(original.getJSONObject(3).getBoolean("alive"), "do not mutate the prior snapshot");
        String retiredURL = "https://raw.githubusercontent.com/ebrasha/free-v2ray-public-list/refs/heads/main/V2Ray-Config-By-EbraSha.txt";
        require(MobileRepository.isRetiredDefault(new JSONObject().put("id", "ebrasha-public").put("secret", retiredURL)),
                "remove the old built-in subscription on upgrade");
        require(!MobileRepository.isRetiredDefault(new JSONObject().put("id", "custom").put("secret", retiredURL)),
                "preserve a manually added subscription even with the same link");
        require(!MobileRepository.isRetiredDefault(new JSONObject().put("id", "ebrasha-public").put("secret", "https://example.invalid/custom")),
                "preserve a subscription with a replaced link");
        require(!MobileRepository.isRetiredDefault(null), "migration is safe on a clean installation and on repeat");
        System.out.println("PASS subscription refresh retains prior results and lists new profiles without testing");
    }

    private static JSONObject proxy(String name, String type) {
        return new JSONObject().put("name", name).put("type", type);
    }

    private static JSONObject tested(String source, JSONObject proxy) {
        return new JSONObject().put("id", proxy.getString("name")).put("source_id", source)
                .put("proxy", proxy).put("alive", true).put("delay_ms", 47).put("score", 80)
                .put("last_tested_at", 123);
    }

    private static void require(boolean valid, String caption) {
        if (!valid) throw new AssertionError(caption);
    }
}
