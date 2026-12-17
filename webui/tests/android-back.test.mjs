import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { androidBackEvent, androidBackPriority as priority, createAndroidBackStack } from "../app/lib/android-back.mjs";

test("Android Back dismisses one layer before returning home", () => {
  const stack = createAndroidBackStack();
  const handled = [];
  const closeSettings = stack.register(priority.settings, () => { handled.push("settings"); closeSettings(); });
  const closePicker = stack.register(priority.dialog, () => { handled.push("picker"); closePicker(); });
  const closeStatus = stack.register(priority.operation, () => { handled.push("status"); closeStatus(); });
  assert.equal(stack.handle(), true);
  assert.deepEqual(handled, ["status"]);
  assert.equal(stack.handle(), true);
  assert.equal(stack.handle(), true);
  assert.equal(stack.handle(), false);
  assert.deepEqual(handled, ["status", "picker", "settings"]);
});

test("last opened dialog wins and removing a dialog twice is harmless", () => {
  const stack = createAndroidBackStack();
  let closed = "";
  const editor = stack.register(priority.dialog, () => { closed = "editor"; });
  const confirm = stack.register(priority.dialog, () => { closed = "confirm"; });
  stack.handle();
  assert.equal(closed, "confirm");
  confirm();
  confirm();
  stack.handle();
  assert.equal(closed, "editor");
  editor();
  assert.equal(stack.handle(), false);
});

test("Android calls the page Back handler before using WebView history", async () => {
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  assert.ok(activity.includes(`new Event('${androidBackEvent}', {cancelable: true})`));
  const backCallback = activity.slice(activity.indexOf("public void handleOnBackPressed()"), activity.indexOf("webView.loadUrl("));
  assert.match(backCallback, /vkCaptchaDialog\.close\(true\);[\s\S]*evaluateJavascript[\s\S]*!"false"\.equals\(handled\)[\s\S]*page\.goBack\(\)/);
});

test("Android status is a modal and dismissing it does not cancel the operation", async () => {
  const panel = await readFile(new URL("../app/ui/OperationPanel.tsx", import.meta.url), "utf8");
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(panel, /showModal\(\)/);
  assert.match(panel, /useAndroidBack\(true, androidBackPriority\.operation, onDismiss\)/);
  assert.match(panel, /onCancel=\{\(event\) => \{ event\.preventDefault\(\); onDismiss\(\); \}\}/);
  assert.match(dashboard, /useAndroidBack\(android && settingsOpen[\s\S]*modal=\{android\}/);
  assert.match(settings, /dismissAndroidStatus = \(\) => \{\s*if \(operationView\) setOperationHidden\(true\)/);
  assert.match(settings, /onClick: \(\) => void cancelSubscriptionOperation\(\)/);
});
