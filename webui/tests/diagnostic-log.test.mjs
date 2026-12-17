import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

test("Android diagnostics export uses native collection and the system document picker", async () => {
  const ui = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const bridge = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const collector = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/DiagnosticLogCollector.java", import.meta.url), "utf8");
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  assert.match(ui, /Собирать лог[\s\S]{0,600}saveDiagnosticLog\(\)[\s\S]{0,80}Сохранить лог/);
  assert.match(ui, /setDiagnostics\(setDiagnosticLogRecording\(event\.target\.checked\)\)/);
  assert.match(bridge, /bridge\.saveDiagnosticLog\(\)/);
  assert.match(bridge, /setDiagnosticLogRecording\?\.\(enabled\)/);
  assert.match(activity, /@JavascriptInterface\s+public void saveDiagnosticLog/);
  assert.match(activity, /Intent\.ACTION_CREATE_DOCUMENT/);
  assert.match(activity, /DiagnosticLogCollector\.collect\(\)/);
  assert.match(collector, /"--pid=" \+ android\.os\.Process\.myPid\(\)/);
  assert.match(collector, /active = null;\s*session\.recording\.stop\(\);\s*if \(session\.process != null\) session\.process\.destroy\(\)/);
  assert.match(collector, /DiagnosticLog\.report\(/);
  assert.doesNotMatch(collector, /repository|runtime\.env|\.request\(|dumpLogs\(/);
  assert.match(service, /traffic\(telemostActive \? "Телемост\/Mihomo" : "Mihomo"/);
});
