import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

test("Android diagnostics export uses native collection and the system document picker", async () => {
  const ui = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const bridge = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const collector = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/DiagnosticLogCollector.java", import.meta.url), "utf8");
  assert.match(ui, /embedded && \([\s\S]{0,250}saveDiagnosticLog\(\)[\s\S]{0,80}Сохранить лог/);
  assert.match(bridge, /bridge\.saveDiagnosticLog\(\)/);
  assert.match(activity, /@JavascriptInterface\s+public void saveDiagnosticLog/);
  assert.match(activity, /Intent\.ACTION_CREATE_DOCUMENT/);
  assert.match(activity, /DiagnosticLogCollector\.collect\(\)/);
  assert.match(collector, /Freeturnbridge\.dumpLogs\(\)/);
  assert.match(collector, /result\.get\(5, TimeUnit\.SECONDS\)/);
  assert.match(collector, /DiagnosticLog\.report\(/);
  assert.doesNotMatch(collector, /repository|runtime\.env|\.request\(/);
});
