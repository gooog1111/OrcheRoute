import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

test("exports the OrcheRoute dashboard", async () => {
  const html = await readFile(new URL("../out/index.html", import.meta.url), "utf8");
  assert.match(html, /<html lang="ru" data-theme="matrix">/i);
  assert.match(html, /<title>OrcheRoute<\/title>/i);
  assert.match(html, /orcheroute\.ui\.theme/i);
  assert.doesNotMatch(html, />\s*WebUI\s*</i);
  assert.match(html, /Управление маршрутизацией и VPN на сервере/i);
});

test("dashboard server count belongs to the server list named below it", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  assert.match(dashboard, /const aliveNodes = activePool\?\.alive \?\? allAliveNodes/);
  assert.match(dashboard, /const totalNodes = activePool\?\.total \?\? allTotalNodes/);
  assert.match(dashboard, /: "Все списки серверов"/);
});

test("Android manual server switching reloads selection without opening a status dialog", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const androidList = settings.slice(settings.indexOf("function AndroidServerList("), settings.indexOf("function PoolNodes("));
  assert.match(androidList, /actions\.setManual\(node\.id\),[^\n]*\{ silentAndroidSelection: true \}/);
  const branch = settings.match(/if \(android && options\.silentAndroidSelection\) \{([\s\S]*?)\n    \}/)?.[1];
  assert.ok(branch, "the silent Android path must bypass the shared status dialog");
  assert.match(branch, /await operation\(\);\s*await onReload\(\);/);
  assert.match(branch, /setOperationView\(null\)/);
  assert.doesNotMatch(branch, /setOperationView\(\s*\{/);
  assert.match(branch, /setSelectionError\(errorText\(reason\)\)/);
  assert.match(settings, /selectionError && <div className="settings-feedback error" role="alert">/);
});

test("android persists a successful node switch and displays its date and time", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  assert.match(runtime, /repository\.confirmConnectedNode\(connectedNodeID, allowlistRouteOverride\)/);
  assert.match(runtime, /put\("last_switch", repository\.lastSwitch\(\)\)/);
  assert.match(repository, /put\("connected_node_key", connectionKey\)\.put\("last_switch", now\(\)\)/);
  assert.match(dashboard, /year: "numeric"/);
  assert.match(dashboard, /minute: "2-digit"/);
});

test("keeps API credentials out of the client bundle", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  assert.match(api, /\/api\$\{path\}/);
  assert.doesNotMatch(api, /api_token|Authorization:\s*["']Bearer/i);
  assert.match(api, /X-OrcheRoute-UI/);
});

test("pauses dashboard polling while settings are being edited", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  assert.match(dashboard, /if \(settingsOpen\) return;/);
  assert.match(dashboard, /platform\.dashboardPollMs/);
  assert.match(dashboard, /refresh, settingsOpen/);
});

test("embedded settings use the expanded workspace and hide web publication controls", async () => {
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(css, /settings-modal-wide[^}]*1480px/);
  assert.match(css, /height:\s*min\(1080px, calc\(100dvh - 32px\)\)/);
  assert.match(settings, /platform\.showAccessSettings\s*&&\s*\(\s*<Tab\s+active=\{activeTab === "access"\}/);
});

test("common UI receives platform differences from one capability module", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const platform = await readFile(new URL("../app/platform/runtime.ts", import.meta.url), "utf8");
  assert.doesNotMatch(dashboard, /isAndroidRuntime|OrcheRouteAndroid|window\.runtime/);
  assert.doesNotMatch(settings, /isAndroidRuntime|OrcheRouteAndroid|window\.runtime/);
  for (const capability of ["networkEditor", "showAccessSettings", "editServerLists", "appUpdater"]) {
    assert.match(platform, new RegExp(capability));
  }
  assert.match(platform, /const sharedCapabilities = \{[\s\S]*editServerLists: true,[\s\S]*controlWhitelistScan: true,[\s\S]*cancelLongOperations: true,[\s\S]*rebuildEmergencyOnSelection: false/);
  assert.doesNotMatch(platform, /kind: "android",[\s\S]*editServerLists:/);
});

test("exposes separate subscription refresh and cached server checks", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(api, /\/v1\/subscriptions\/check/);
  assert.match(settings, /Проверить серверы/);
  assert.match(settings, /subscription\.last_tested/);
  assert.match(settings, /subscription\.last_available/);
  assert.doesNotMatch(settings, /Только аварийный список серверов/);
});

test("uses an embedded subscription delete confirmation", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.doesNotMatch(settings, /window\.confirm/);
  assert.match(settings, /role="alertdialog"/);
  assert.match(settings, /actions\.deleteSubscription\(deleting\.id\)/);
});

test("Android keeps the prior selected server but disables automatic selection", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.match(settings, /platformCapabilities\(\)\.kind === "android"[\s\S]*<AndroidServerList/);
  assert.match(settings, /actions\.checkSubscription\(group\.id\)/);
  assert.match(repository, /migrateManualSelection\(\)/);
  assert.match(repository, /root\.put\("mode", "manual"\)/);
  assert.match(repository, /synchronized JSONObject activeNode\(\)[\s\S]*return selected == null \? null/);
  assert.match(runtime, /manual_selection_only/);
  assert.match(runtime, /single_server_list/);
});

test("android qualification checks the complete parsed set in ordered stages", async () => {
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.doesNotMatch(runtime, /sampleProxies/);
  assert.match(runtime, /Mobilecore\.qualifyNodes/);
  assert.match(runtime, /new QualificationObserver\(\)/);
  assert.match(runtime, /qualificationProgressMessage/);
  assert.match(runtime, /speed_candidates_per_source/);
  assert.doesNotMatch(runtime, /Mobilecore\.engineTestTCP/);
  assert.doesNotMatch(runtime, /Mobilecore\.engineTestProxiesMulti/);
  assert.doesNotMatch(runtime, /Mobilecore\.engineTestSpeedAdaptive/);
});

test("android connectivity monitor binds DNS and HTTP to a physical network", async () => {
  const monitor = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/ConnectivityMonitor.java", import.meta.url), "utf8");
  assert.match(monitor, /NET_CAPABILITY_NOT_VPN/);
  assert.match(monitor, /network\.openConnection/);
  assert.match(monitor, /Mobilecore\.connectivityTargets/);
  assert.match(monitor, /Mobilecore\.classifyConnectivity/);
  assert.match(monitor, /Mobilecore\.confirmConnectivity/);
  assert.match(monitor, /physical_network_available[\s\S]*underlay != null/);
  assert.match(monitor, /observed=[\s\S]*confirmed=[\s\S]*candidate=[\s\S]*streak=/);
  assert.doesNotMatch(monitor, /probeConnectivity/);
});

test("android qualification sockets use the physical network selected by the monitor", async () => {
  const vpnService = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.match(vpnService, /engineInit\(home\.getAbsolutePath\(\), fd -> protectAndBind\(\(int\) fd\)\)/);
  assert.match(vpnService, /Network network = MobileRuntime\.get\(this\)\.identityPhysicalNetwork\(\)/);
  assert.match(vpnService, /network\.bindSocket\(duplicate\.getFileDescriptor\(\)\)/);
  assert.match(vpnService, /if \(!protect\(fd\)\) return false/);
  assert.match(runtime, /initializeQualificationTransport\(\)/);
  assert.match(runtime, /engineInit\([\s\S]*fd -> bindPhysicalSocket\(\(int\) fd\)\)/);
  assert.match(runtime, /Network network = connectivityMonitor\.activePhysicalNetwork\(\)/);
  assert.match(runtime, /network\.bindSocket\(duplicate\.getFileDescriptor\(\)\)/);
});

test("Android manual checks target one subscription or the full list without changing VPN", async () => {
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  assert.match(runtime, /private JSONObject scheduleManualCheck\(String onlyId\)[\s\S]*return scheduleRefresh\(onlyId, true, null\)/);
  assert.match(runtime, /\/v1\/subscriptions\/check[\s\S]*scheduleManualCheck\(null\)/);
  assert.match(runtime, /subscriptionId = subscriptionId\(path, "\/check"\)[\s\S]*scheduleManualCheck\(subscriptionId\)/);
  assert.match(runtime, /onConnectivityChanged\([\s\S]*Network changes update socket binding only/);
  assert.match(runtime, /automaticFailoverEnabled\(\) \{ return false; \}/);
  assert.match(repository, /for \(int i = 0; i < nodes\.length\(\); i\+\+\)/);
  assert.match(repository, /\.put\("total", nodes\.length\(\)\)/);
});

test("android whitelist health trusts qualification and requires repeated verified-TLS failures", async () => {
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const verifier = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/ProxyHealthVerifier.java", import.meta.url), "utf8");
  assert.match(service, /consecutiveWhitelistHealthFailures/);
  assert.match(service, /proxyConnectedAtElapsedMs < 45_000/);
  assert.match(service, /runtime\.proxyHealthURLs\(\)/);
  assert.match(service, /runtime\.verifyActiveProxyTransport\(\)/);
  assert.match(service, /Active whitelist proxy passed verified TLS check/);
  assert.match(service, /if \(restrictedNetwork\) \{[\s\S]*probeAllowlistProxy\(runtime\);[\s\S]*return;/);
  assert.match(verifier, /Mobilecore\.engineVerifyProxyTLS/);
	assert.match(verifier, /ALLOWLIST_HEALTH_TIMEOUT_MS = 8_000/);
  assert.match(service, /int failures = \+\+consecutiveWhitelistHealthFailures/);
  assert.match(service, /if \(failures < 3\)[\s\S]*Keeping whitelist node after inconclusive transport round/);
  assert.match(service, /Proxy health failed in/);
  assert.match(service, /consecutiveWhitelistHealthFailures = 0;[\s\S]*runtime\.onRestrictedNetworkDetected\(\)/);
});

test("android status polling never claims VPN ownership", async () => {
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  assert.doesNotMatch(runtime, /VpnService\.prepare/);
  assert.match(runtime, /permission_granted", vpnPermissionGranted/);
  assert.match(activity, /VpnService\.prepare\(this\)/);
});

test("android settings expose a signed GitHub release updater without transport explanation", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const updater = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/AppUpdater.java", import.meta.url), "utf8");
  assert.doesNotMatch(settings, /Один транспорт для исходящих соединений/);
  assert.doesNotMatch(settings, />\s*Проверить версию\s*</);
  assert.doesNotMatch(settings, /Ядро обновляется с приложением/);
  assert.doesNotMatch(settings, /Mihomo встроен в приложение и обновляется вместе с новой подписанной APK/);
  assert.match(settings, /<span>Последняя версия<\/span>/);
  assert.match(settings, /<strong>\{versionState\}<\/strong>/);
  assert.match(settings, /Обновление OrcheRoute/);
	assert.match(updater, /releases\/latest\/download\/android-update\.json/);
  assert.match(updater, /SHA-256 загруженного APK не совпадает/);
  assert.match(updater, /Сертификат подписи APK не совпадает/);
});

test("android updater ignores the old beta preference and accepts stable releases only", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const updater = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/AppUpdater.java", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  assert.doesNotMatch(settings, /Beta-версии|setBetaChannel|app-update-channel/);
  assert.doesNotMatch(activity, /setAppUpdateBetaEnabled/);
  assert.doesNotMatch(updater, /android-beta|BETA_MANIFEST_URL/);
  assert.ok(updater.includes("remove(BETA_ENABLED).apply()"));
  assert.ok(updater.includes("readJSON(STABLE_MANIFEST_URL)"));
  assert.ok(updater.includes('manifest.optBoolean("prerelease", false)'));
});

test("android checks stable updates on launch and prompts on the dashboard", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const updater = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/AppUpdater.java", import.meta.url), "utf8");
  assert.ok(updater.includes("remove(BETA_ENABLED).apply();"));
  assert.match(updater, /check\(\);/);
  assert.match(dashboard, /getAndroidAppUpdateStatus/);
  assert.match(dashboard, /latest_version_code/);
  assert.match(dashboard, /Доступно обновление OrcheRoute/);
  assert.match(dashboard, /Скачать и установить/);
  assert.doesNotMatch(dashboard, /Это тестовая версия/);
  assert.match(dashboard, /Позже/);
});

test("stable release does not override the chosen theme", async () => {
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  const rain = await readFile(new URL("../app/ui/MatrixRain.tsx", import.meta.url), "utf8");
  const layout = await readFile(new URL("../app/layout.tsx", import.meta.url), "utf8");
  assert.match(css, /:root[\s\S]*--accent: #45f3c2/);
  assert.doesNotMatch(css + rain + layout, /data-release-channel|releaseBranding|favicon-beta/);
});

test("android delegates network and DNS validation to the shared Go validator", async () => {
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  assert.match(repository, /Mobilecore\.validateMobileNetworkProfile/);
  assert.match(repository, /Mobilecore\.validateMobileDNSProfile/);
  assert.doesNotMatch(repository, /"wifi"\.equals\(value\)/);
  assert.doesNotMatch(repository, /new String\[\]\{"direct", "proxy", "vpn_underlay", "bootstrap"\}/);
});

test("android and linux use the shared failover controller", async () => {
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const server = await readFile(new URL("../../internal/serverruntime/controller.go", import.meta.url), "utf8");
  assert.match(repository, /Mobilecore\.failoverStep/);
  assert.match(server, /controller\.Step/);
  assert.doesNotMatch(service, /healthFailureStreak/);
  assert.doesNotMatch(repository, /failoverActiveNode/);
  assert.doesNotMatch(repository, /preferPrimaryIfAvailable/);
});

test("shared stable version feeds the WebUI and Android native shell", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const nextConfig = await readFile(new URL("../next.config.ts", import.meta.url), "utf8");
  const gradle = await readFile(new URL("../../android/app/build.gradle", import.meta.url), "utf8");
  const manifest = await readFile(new URL("../../android/app/src/main/AndroidManifest.xml", import.meta.url), "utf8");
  const icon = await readFile(new URL("../../android/app/src/main/res/drawable/ic_launcher.xml", import.meta.url), "utf8");
  const release = JSON.parse(await readFile(new URL("../../release.json", import.meta.url), "utf8"));
  const debianControl = await readFile(new URL("../../packaging/debian/control", import.meta.url), "utf8");
  const builder = await readFile(new URL("../../cmd/orcheroute-build/main.go", import.meta.url), "utf8");
  assert.doesNotMatch(dashboard, /releaseBranding|BETA-КАНАЛ/);
  assert.match(nextConfig, /\.\.\/release\.json/);
  assert.ok(nextConfig.includes('release.channel !== "stable"'));
  assert.equal(release.channel, "stable");
  assert.match(gradle, /rootProject\.file\("\.\.\/release\.json"\)/);
  assert.match(gradle, /canonicalWebAssets[\s\S]*\.\.\/webui\/out/);
  assert.doesNotMatch(gradle, /generatedWebAssets\.isPresent/);
  assert.match(gradle, /\.\.\/dist\/verify\/android[\s\S]*mobilecore\.aar/);
  assert.doesNotMatch(gradle, /libs\/mobilecore\.aar/);
  assert.ok(gradle.includes('orcheRouteRelease.channel != "stable"'));
  assert.ok(gradle.includes('resValue "string", "app_name", "OrcheRoute"'));
  assert.match(manifest, /android:label="@string\/app_name"/);
  assert.match(icon, /@color\/launcher_accent/);
  assert.equal(debianControl.match(/^Version:\s*(.+)$/m)?.[1], release.version);
  assert.match(builder, /include shared Server WebUI/);
  assert.match(builder, /filepath\.Join\(b\.dist, "linux-server"\)/);
  assert.match(builder, /-PorcherouteWebAssets=/);
  assert.doesNotMatch(builder, /syncDesktopWeb|windowsDesktop|linuxDesktop/);
});

test("android locks portrait mode and settings save only changed drafts", async () => {
  const manifest = await readFile(new URL("../../android/app/src/main/AndroidManifest.xml", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(manifest, /android:screenOrientation="portrait"/);
  assert.match(settings, /disabled=\{busy \|\| !policy \|\| !policyChanged \|\| !validTestURLs\}/);
  assert.match(settings, /disabled=\{busy \|\| !transportChanged\}/);
  assert.match(settings, /disabled=\{busy \|\| !dnsChanged\}/);
  assert.match(settings, /disabled=\{busy \|\| !profileChanged\}/);
  assert.match(settings, /disabled=\{busy \|\| !routes \|\| !routesChanged\}/);
});

test("mobile dashboard centers power controls and places switch time on its own line", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(dashboard, /Переключение<time>\{formatTime/);
  assert.match(css, /\.metric-card small time \{ display: block/);
  assert.match(css, /grid-template-rows: auto minmax\(0, 1fr\) auto/);
  assert.match(css, /\.power-stage \{ align-self: center; justify-self: center/);
});

test("android dashboard follows live VPN state and shows direct and proxy identities", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const platform = await readFile(new URL("../app/platform/runtime.ts", import.meta.url), "utf8");
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.match(dashboard, /proxy_ok: "Подключено"/);
  assert.match(dashboard, /enabled \? "OrcheRoute включён"/);
  assert.doesNotMatch(dashboard, /Соединение под контролем/);
  assert.doesNotMatch(dashboard, /Автоматика продолжит/);
  assert.match(dashboard, /<span>Direct<\/span>/);
  assert.match(dashboard, /<span>Proxy<\/span>/);
  assert.match(dashboard, /className="connected-server"/);
  assert.match(dashboard, /activeServerName/);
  assert.match(dashboard, /activeNode\?\.display_name \|\| data\?\.status\.proxy\.active_node/);
  assert.match(dashboard, /platform\.kind !== "android" && data\?\.status\.wan\.mode === "allowlist"/);
  assert.match(dashboard, /platform\.dashboardPollMs/);
  assert.match(platform, /kind: "android"[\s\S]*dashboardPollMs: 1000[\s\S]*liveDashboard: true/);
  assert.match(api, /loadLiveDashboard/);
  assert.match(service, /network == null \? url\.openConnection\(\) : network\.openConnection\(url\)/);
  assert.match(service, /Mobilecore\.parseConnectionIdentity/);
  assert.match(runtime, /\.put\("identity", new JSONObject\(directIdentity\.toString\(\)\)\)/);
  assert.match(runtime, /\.put\("identity", new JSONObject\(proxyIdentity\.toString\(\)\)\)/);
});

test("android uses OrcheRoute notification glyph and user-facing server-list terminology", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const icon = await readFile(new URL("../../android/app/src/main/res/drawable/ic_notification.xml", import.meta.url), "utf8");
  assert.match(service, /setSmallIcon\(R\.drawable\.ic_notification\)/);
  assert.doesNotMatch(service, /stat_sys_warning/);
  assert.match(icon, /M4,14h4v6H4zM10,4h4v16h-4zM16,9h4v11h-4z/);
  assert.doesNotMatch(icon, /M0,0h24v24/);
  assert.doesNotMatch(`${dashboard}\n${settings}\n${runtime}`, /пул/iu);
  assert.match(settings, /Встроенный аварийный список серверов/);
  assert.doesNotMatch(settings, /subscription\.description/);
  assert.doesNotMatch(repository, /addDefault\("ebrasha-public"/);
  assert.match(repository, /if \(isRetiredDefault\(findSubscription\("ebrasha-public"\)\)\) delete\("ebrasha-public"\)/);
  assert.match(repository, /addDefault\("default-au1rxx", "Au1rxx"/);
  assert.match(repository, /existing\.put\("name", name\).*\.put\("description", description\)/s);
  assert.doesNotMatch(repository, /Обновляемый универсальный аварийный список/);
  assert.doesNotMatch(repository, /Умеренный V2Ray\/Base64-набор/);
});

test("qualification UI exposes connectivity anchors and emergency per-source top", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const styles = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.match(settings, /Доступно при белых списках/);
  assert.match(settings, /Доступно в обычном интернете/);
  assert.match(settings, /Speed-test аварийной подписки/);
  assert.match(settings, /speed_candidates_per_source/);
  assert.match(settings, /activeTab === "qualification"/);
  assert.match(settings, /label="Квалификация"/);
  assert.match(settings, /tcp_timeout_ms/);
  assert.match(settings, /url_timeout_ms/);
  assert.match(settings, /geo_timeout_ms/);
  assert.match(settings, /speed_timeout_ms/);
  assert.match(settings, /url_test_urls/);
  assert.match(settings, /allowlist_use_emergency_subscriptions/);
  assert.match(settings, /Контрольные ссылки/);
  assert.match(settings, /Добавить ссылку/);
  assert.match(settings, /Удалить URL-test/);
  assert.match(runtime, /Mobilecore\.qualifyNodes/);
  assert.match(runtime, /effectivePolicy\.put\("skip_speed", true\)/);
  assert.match(settings, /nodes\.slice\(0, 5\)/);
  assert.match(settings, /className={`node-list-toggle/);
  assert.match(settings, /aria-expanded={expanded}/);
  assert.doesNotMatch(settings, /settings-nav-swipe-hint/);
  assert.match(settings, /settings-nav-edge left/);
  assert.match(settings, /settings-nav-edge right/);
  assert.match(settings, /scrollNavigation\(-1\)/);
  assert.match(settings, /scrollNavigation\(1\)/);
  assert.match(settings, /querySelector<HTMLElement>\("button\.active"\)/);
  assert.match(settings, /right - nav\.clientWidth/);
  assert.match(styles, /\.settings-nav-edge\.left/);
  assert.match(styles, /\.settings-nav-edge\.right/);
  assert.match(styles, /grid-template-columns: 30px minmax\(0, 1fr\) 30px/);
  assert.match(styles, /\.settings-nav-edge:disabled/);
  assert.match(settings, /const baseOperation: OperationView \| null/);
  assert.match(settings, /const displayedOperation = android[\s\S]*: operationView \?\? baseOperation/);
  assert.match(styles, /overflow-x: auto/);
});

test("android exposes selectable geo sources and applies the selected source", async () => {
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  assert.match(runtime, /Mobilecore\.geoSources\(\)/);
  assert.match(runtime, /Mobilecore\.geoCatalog/);
  assert.match(runtime, /Mobilecore\.resolveGeoSource/);
  assert.match(runtime, /Mobilecore\.updateGeoFromSource/);
  assert.match(runtime, /installed_geo_source/);
});

test("geo source, schedule, and update action share one settings card", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(settings, /editor-card geo-settings-card[\s\S]*geo-source-list[\s\S]*Расписание обновления[\s\S]*Обновить геобазы/);
  assert.doesNotMatch(settings, /editor-card component-schedule/);
  assert.match(settings, /if \(geoSettingsChanged\)[\s\S]*updateComponents\("geo"\)/);
});

test("android subscription export uses the system file picker", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  assert.match(api, /saveTextFile\?:/);
  assert.match(activity, /Intent\.ACTION_CREATE_DOCUMENT/);
  assert.match(activity, /openOutputStream/);
});

test("android subscription import uses the system document picker", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  assert.match(api, /openTextFile\?:/);
  assert.match(settings, /orcheroute:file-open/);
  assert.match(activity, /Intent\.ACTION_OPEN_DOCUMENT/);
  assert.match(activity, /dispatchFileOpenResult/);
  assert.doesNotMatch(settings, /Поле не скрыто/);
});

test("android keeps focused settings fields above the software keyboard", async () => {
  const manifest = await readFile(new URL("../../android/app/src/main/AndroidManifest.xml", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(manifest, /android:windowSoftInputMode="adjustResize"/);
  assert.match(activity, /WindowInsetsCompat\.Type\.ime\(\)/);
  assert.match(activity, /Math\.max\(safe\.bottom, keyboard\.bottom\)/);
  assert.match(settings, /addEventListener\("focusin", revealFocusedField\)/);
  assert.match(settings, /scrollIntoView\(\{ block: "center"/);
});

test("android dismisses the IME before opening compact dropdowns", async () => {
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const styles = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(activity, /public void hideKeyboard\(\)/);
  assert.match(activity, /WindowInsetsCompat\.Type\.ime\(\)/);
  assert.match(api, /export function dismissAndroidKeyboard/);
  assert.match(settings, /select, \.picker-trigger, \.protocol-menu > summary/);
  assert.match(settings, /active\.blur\(\);[\s\S]*dismissAndroidKeyboard\(\)/);
  assert.doesNotMatch(settings, /autoFocus\s*\n\s*value=\{query\}/);
  assert.match(styles, /\.route-option-list \{ min-height: 0; max-height: none; grid-auto-rows: minmax\(37px, auto\); \}/);
});

test("Android subscription refresh saves all parsed nodes before any qualification", async () => {
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  assert.match(runtime, /if \(!checkOnly\) \{\s*ensureRefreshContinues\(allowlistScan\);\s*repository\.saveDownloadedSubscription\(id, proxies, links\);\s*success\+\+;\s*continue;\s*\}/);
  assert.ok(runtime.indexOf("repository.saveDownloadedSubscription(id, proxies, links)") < runtime.indexOf("Mobilecore.qualifyNodes("));
  assert.match(repository, /replaceDownloadedNodes\(root\.getJSONArray\("nodes"\), subscription, proxies\)/);
});

test("subscription parser is automatic and zero available nodes is a completed test", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  assert.match(settings, /looksLikeBlackTemple/);
  assert.match(settings, /\^blacktemple:/);
  assert.match(settings, /scheme=blacktemple/);
  assert.doesNotMatch(settings, /argonaft1/);
  assert.doesNotMatch(settings, /name\.trim\(\).*black/);
  assert.doesNotMatch(settings, /<option value="blacktemple">/);
  assert.doesNotMatch(settings, /<option value="standard">/);
  assert.match(runtime, /report\.optInt\("url_alive"\) == 0 \? "url_unavailable"/);
  assert.match(runtime, /repository\.refreshUnavailable\(id, links, reason, proxies\.length\(\), !checkOnly\)/);
  assert.match(repository, /if \(fetched\) subscription\.put\("last_success", now\(\)\)/);
  assert.match(repository, /node\.put\("alive", false\)/);
  assert.match(repository, /last_result", aliveCount == 0 \? "no_available_servers"/);
  assert.doesNotMatch(repository, /normalizedName/);
  assert.doesNotMatch(repository, /last_status", "error"\)\.put\("last_error", "Ни один проверенный сервер/);
});

test("android QR results use the common subscription importer", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(api, /scanQr\?: \(\) => void/);
  assert.match(settings, /orcheroute:qr-scan/);
  assert.match(settings, /setSecret\(\(current\)/);
  assert.match(settings, /Сканировать QR/);
});

test("removes verbose dashboard and settings explanations", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const content = `${dashboard}\n${settings}`;
  for (const removed of [
    "OrcheRoute · API v",
    "Автоматический режим удерживает рабочий узел до отказа",
    "DNS-защита включена",
    "Безопасное обновление Mihomo",
    "Обновление загружает новые данные и сохраняет прежние серверы",
  ]) assert.doesNotMatch(content, new RegExp(removed));
});

test("mobile dashboard contains long status and server names", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const styles = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(dashboard, /className="connected-server" title=\{activeServerName\}/);
  assert.match(styles, /\.hero-copy \{ width: 100%; min-width: 0;/);
  assert.match(styles, /\.connected-server strong \{ min-width: 0; flex: 1 1 auto;[\s\S]*text-overflow: ellipsis/);
  assert.match(styles, /\.hero-copy h1 \{ width: 100%;[\s\S]*overflow-wrap: anywhere/);
});

test("checked subscription nodes are shown by rating without retesting other sources", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  assert.match(api, /score\?: number/);
  assert.match(settings, /\(right\.score \?\? 0\) - \(left\.score \?\? 0\)/);
  assert.match(settings, /★\$\{Math\.round\(node\.score\)\}/);
  assert.match(settings, /проверены и добавлены в список по рейтингу/);
});

test("subscription cards show actual and next refresh timestamps", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const mobileRepository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const serverAPI = await readFile(new URL("../../internal/serverruntime/api.go", import.meta.url), "utf8");
  assert.match(settings, /Обновлена:[\s\S]*subscription\.last_success/);
  assert.match(settings, /Следующее обновление:[\s\S]*subscription\.next_update/);
  assert.match(mobileRepository, /Mobilecore\.nextSubscriptionUpdate/);
  assert.match(serverAPI, /subscriptions\.NextUpdate/);
});

test("shared UI exposes and persists all seven appearance themes", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const layout = await readFile(new URL("../app/layout.tsx", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const theme = await readFile(new URL("../app/ui/theme.ts", import.meta.url), "utf8");
  const backdrop = await readFile(new URL("../app/ui/ThemeBackdrop.tsx", import.meta.url), "utf8");
  for (const id of ["matrix", "hello-kitty", "liquid-glass", "windows-95", "rick-morty", "dark", "light"]) {
    assert.match(theme, new RegExp(`id: "${id}"`));
  }
  assert.match(theme, /name: "Матрица"/);
  assert.match(dashboard, /localStorage\.getItem\(themeStorageKey\)/);
  assert.match(dashboard, /document\.documentElement\.dataset\.theme = theme/);
  assert.match(dashboard, /localStorage\.setItem\(themeStorageKey, theme\)/);
  assert.match(layout, /localStorage\.getItem/);
  assert.match(layout, /document\.documentElement\.dataset\.theme=value/);
  assert.match(layout, /suppressHydrationWarning/);
  assert.match(settings, /role="radiogroup"/);
  assert.match(settings, /"appearance"/);
  assert.match(settings, /label="Оформление"/);
  assert.match(settings, /activeTab === "appearance"/);
  assert.match(settings, /onTheme\(item\.id\)/);
  assert.match(backdrop, /<MatrixRain(?: key=\{visibleEpoch\})? \/>/);
  assert.match(backdrop, /theme === "rick-morty"/);
});

test("Linux keeps restricted-network selection while Android selects from its single list", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const mobileRepository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const serverAPI = await readFile(new URL("../../internal/serverruntime/api.go", import.meta.url), "utf8");
  assert.doesNotMatch(settings, /disabled=\{[^}]*pool === "whitelist"/);
  assert.match(settings, /Сервер \$\{node\.display_name\} выбран для белых списков/);
  const manualSelection = mobileRepository.match(/synchronized JSONObject select\(String id\)[\s\S]*?(?=synchronized void setAuto)/)?.[0];
  assert.ok(manualSelection);
  assert.match(manualSelection, /findNode\(id\)/);
  assert.match(manualSelection, /"selected_node", id\)\.put\("mode", "manual"\)/);
  assert.doesNotMatch(manualSelection, /findWhitelistNode|whitelistTransitionLocked|optBoolean\("alive"/);
  assert.match(serverAPI, /selected\.Pool == whitelist\.Pool[\s\S]*Operation: "select"/);
});

test("theme bootstrap does not flash Matrix and rain resumes without catch-up", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const rain = await readFile(new URL("../app/ui/MatrixRain.tsx", import.meta.url), "utf8");
  assert.match(dashboard, /useLayoutEffect/);
  assert.match(dashboard, /const \[themeReady, setThemeReady\]/);
  assert.match(dashboard, /themeReady && !settingsOpen/);
  assert.match(dashboard, /if \(!themeReady\) return/);
  assert.doesNotMatch(dashboard, /requestAnimationFrame\(\(\) => setTheme/);
  assert.match(rain, /if \(document\.hidden\) \{[\s\S]*cancelAnimationFrame\(frame\)/);
  assert.match(rain, /lastFrame = window\.performance\.now\(\)/);
  assert.match(rain, /if \(!running\) return/);
  const backdrop = await readFile(new URL("../app/ui/ThemeBackdrop.tsx", import.meta.url), "utf8");
  assert.match(backdrop, /document\.addEventListener\("visibilitychange"/);
  assert.match(backdrop, /setVisibleEpoch\(\(value\) => value \+ 1\)/);
  assert.match(backdrop, /if \(!visible\) return/);
});

test("light skins keep diagnostics and power controls readable", async () => {
  const styles = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(styles, /\.pool-audit[^}]+background: var\(--surface-soft\)/);
  assert.match(styles, /data-theme="light"[^}]+\.power-button\.is-on/);
  assert.match(styles, /data-theme="windows-95"[^}]+\.power-halo::before,[\s\S]+display: none/);
  assert.match(styles, /data-theme="windows-95"[^}]+\.hero-copy[\s\S]+color: #fff/);
  assert.match(styles, /data-theme="rick-morty"/);
  assert.match(styles, /\.power-halo \.power-portal/);
  assert.match(styles, /\.operation-panel[^}]+background: var\(--surface\)/);
  assert.match(styles, /\.picker-dialog[^}]+background: var\(--surface\)/);
  assert.doesNotMatch(styles, /\.form-field > span[^}]+color: #c6cbce/);
  for (const asset of ["flowers.svg", "standing.svg", "sitting.svg", "logo.svg"]) {
    assert.match(styles, new RegExp(`/themes/hello-kitty/${asset.replace(".", "\\.")}`));
    await readFile(new URL(`../public/themes/hello-kitty/${asset}`, import.meta.url));
  }
});

test("inbound VPN uses the managed Call Server instead of external WireGuard tools", async () => {
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  const backend = await readFile(new URL("../../internal/callserver/backend_xray_linux.go", import.meta.url), "utf8");
  assert.match(panel, /callServerError\(state\.status\.last_error\)/);
  assert.match(panel, /OrcheRoute VPN Server/);
  assert.doesNotMatch(panel, /wireguard-tools|iptables/);
  assert.match(backend, /xraycore\.StartInstance/);
});

test("inbound VPN subscription copy works outside the secure Clipboard API", async () => {
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  const clipboard = await readFile(new URL("../app/lib/clipboard.ts", import.meta.url), "utf8");
  assert.match(panel, /copyText\(await loadSubscriptionURL\(\)\)/);
  assert.match(panel, /Показать ссылку/);
  assert.match(panel, /target="_blank"/);
  assert.match(panel, /Скопировано/);
  assert.match(panel, /Ошибка копирования/);
  assert.match(clipboard, /window\.isSecureContext/);
  assert.match(clipboard, /document\.execCommand\("copy"\)/);
  assert.match(clipboard, /setSelectionRange\(0, field\.value\.length\)/);
});

test("FreeTURN profiles join normal and restricted server lists and are qualified by activation", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const runtime = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRuntime.java", import.meta.url), "utf8");
  const repository = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MobileRepository.java", import.meta.url), "utf8");
  const activation = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/TelemostClient.java", import.meta.url), "utf8");
  assert.doesNotMatch(api, /beginVkCallProfile|testCallServer/);
  assert.ok(settings.includes("^orcheroute:\\/\\/(?:call|telemost)\\/"));
  assert.match(settings, /proxyLinkPattern\.test\(value\) \|\| callProfilePattern\.test\(value\)/);
  assert.doesNotMatch(settings, /Подключить профиль/);
  assert.doesNotMatch(settings, /if \(callProfile\) \{\s*setScanError/);
  assert.match(runtime, /TelemostClient\.requiresActivation\(proxy\)/);
  assert.match(activation, /"freeturn"\.equals\(type\) \|\| "telemost"\.equals\(type\)/);
  assert.match(runtime, /restrictedScan\) repository\.replaceWhitelistSource\(id, new JSONArray\(\), new JSONArray\(\), freeturn\)/);
  assert.match(runtime, /replaceWhitelistSource\(id, qualified, finalTests, freeturn\)/);
  assert.match(runtime, /if \(isFreeTURNNode\(node\)\)/);
  assert.match(activity, /requestVpnPermissionForReload/);
  assert.match(repository, /"activation_required", true/);
  assert.match(settings, /node\.activation_required/);
  assert.match(activity, /showFreeTURNCaptcha/);
  assert.doesNotMatch(activity, /beginVkCallProfile|continueVKCallCredentials/);
});

test("android VK CAPTCHA can remain above other applications with explicit permission", async () => {
  const manifest = await readFile(new URL("../../android/app/src/main/AndroidManifest.xml", import.meta.url), "utf8");
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const captcha = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/VkCaptchaDialog.java", import.meta.url), "utf8");
  assert.match(manifest, /android\.permission\.SYSTEM_ALERT_WINDOW/);
  assert.match(activity, /Settings\.ACTION_MANAGE_OVERLAY_PERMISSION/);
  assert.match(activity, /Settings\.canDrawOverlays\(this\)/);
  assert.match(captcha, /WindowManager\.LayoutParams\.TYPE_APPLICATION_OVERLAY/);
  assert.match(captcha, /if \(!systemOverlay\)/);
});

test("android keeps FreeTURN alive after a retryable CAPTCHA page error", async () => {
  const activity = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/MainActivity.java", import.meta.url), "utf8");
  const errorHandler = activity.match(/public void onError\(String message\) \{([\s\S]*?)\r?\n\s*\}\r?\n\s*\}\);/);
  assert.ok(errorHandler, "CAPTCHA error callback is missing");
  assert.match(errorHandler[1], /CAPTCHA page error/);
  assert.doesNotMatch(errorHandler[1], /stopWithError|onEngineError/);
});

test("android coalesces reload while FreeTURN startup or CAPTCHA is active", async () => {
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  const reloadHandler = service.match(/if \(ACTION_RELOAD\.equals\(action\)\) \{([\s\S]*?)\n\s*\}/);
  assert.ok(reloadHandler, "VPN reload handler is missing");
  assert.match(reloadHandler[1], /if \(starting\)/);
  assert.match(reloadHandler[1], /reload coalesced while startup is active/);
  assert.doesNotMatch(reloadHandler[1], /stopping = true/);
  assert.doesNotMatch(service, /reloadPending/);
});

test("android waits for the AWG handshake before reporting a packet tunnel connected", async () => {
  const service = await readFile(new URL("../../android/app/src/main/java/online/gooog1111/orcheroute/OrcheRouteVpnService.java", import.meta.url), "utf8");
  assert.match(service, /Freeturnbridge\.tunnelStatsJSON\(\)/);
  assert.match(service, /handshakeAge >= 0/);
  assert.match(service, /FreeTURN подключён · ожидаем AWG/);
  assert.match(service, /AWG-сервер не отвечает/);
});

test("call server accepts a domain and exports a FreeTURN profile QR", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  assert.match(api, /call-server\/auto-configure/);
  assert.doesNotMatch(api, /call-server\/test/);
  assert.match(panel, /Построить тракт/);
  assert.match(panel, /IP позже можно заменить доменным именем/);
  assert.match(panel, /Публичный адрес FreeTURN/);
  assert.match(panel, /Публичный IP или доменное имя и UDP-порт/);
  assert.match(panel, /placeholder="Необязательно"/);
  assert.match(panel, /Файл и QR работают без домена/);
  assert.match(panel, /QRCode\.toDataURL\(await loadSubscriptionURL\(\)/);
  assert.match(panel, /Показать QR/);
  assert.doesNotMatch(panel, /Обычные протоколы|обычные VPN-протоколы/);
});

test("call server labels the packet path as UDP and embedded AWG", async () => {
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  assert.match(panel, /FreeTURN UDP → встроенный AWG/);
  assert.match(panel, /Публичный FreeTURN UDP/);
  assert.match(panel, /Локальный AWG UDP/);
  assert.doesNotMatch(panel, /Локальный VLESS/);
  assert.doesNotMatch(panel, /Слушать FreeTURN TCP/);
});

test("server settings render separate WorkSpace and Telemost tiles with their own live status", async () => {
  const { createRequire } = await import("node:module");
  const { runInNewContext } = await import("node:vm");
  const { default: ts } = await import("typescript");
  const { createElement } = await import("react");
  const { renderToStaticMarkup } = await import("react-dom/server");
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  const result = ts.transpileModule(panel, {
    compilerOptions: { jsx: ts.JsxEmit.ReactJSX, module: ts.ModuleKind.CommonJS, esModuleInterop: true },
  });
  const exported = {};
  const require = createRequire(import.meta.url);
  runInNewContext(result.outputText, {
    exports: exported,
    require: (path) => path.startsWith("../lib/") ? {} : require(path),
  });
  const render = (config, status, telemost) => renderToStaticMarkup(createElement(exported.CallServerPanel, {
    state: { config: { clients: [], ...config }, status, telemost },
    busy: false, onReload: async () => {}, run: async () => false,
  }));
  const statusOf = (html, name) => html.match(new RegExp(`<section[^>]*aria-label="${name}"[^>]*>[\\s\\S]*?role="status">([^<]+)</span>`))?.[1];
  const active = render({ enabled: true, invitation_configured: true }, { active: true }, { joined: false, enabled: true });
  assert.match(active, /class="call-transport-grid"/);
  assert.equal(statusOf(active, "VK WorkSpace"), "Готов к подключениям");
  assert.equal(statusOf(active, "Яндекс Телемост"), "Подключается");
  const failed = render({ enabled: false, invitation_configured: true },
    { active: false, last_error: "call_server_no_active_clients" }, { joined: true, enabled: true });
  assert.equal(statusOf(failed, "VK WorkSpace"), "Не запущен");
  assert.equal(statusOf(failed, "Яндекс Телемост"), "В звонке");
  assert.match(failed, /Нет ни одного активного клиента\./);
  const inactive = render({ enabled: false, invitation_configured: false }, { active: false }, { joined: false, enabled: false });
  assert.equal(statusOf(inactive, "VK WorkSpace"), "Не настроен");
  assert.equal(statusOf(inactive, "Яндекс Телемост"), "Выключен");
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(css, /\.call-transport-grid\s*\{[^}]*repeat\(auto-fit,\s*minmax\(min\(100%, 300px\), 1fr\)\)/);
});

test("call server accepts additional WorkSpace links and marks legacy profiles for migration", async () => {
  const api = await readFile(new URL("../app/lib/api.ts", import.meta.url), "utf8");
  const panel = await readFile(new URL("../app/ui/CallServerPanel.tsx", import.meta.url), "utf8");
  assert.match(api, /invitation_count/);
  assert.match(api, /invitation_urls/);
  assert.match(panel, /Дополнительные ссылки WorkSpace/);
  assert.match(panel, /config\.legacy_invitation/);
  assert.doesNotMatch(panel, /Войти через VK ID/);
  assert.match(panel, /Сохранено ссылок/);
});
import "./mobile-connection.test.mjs";
import "./captcha-click.test.mjs";
import "./android-memory.test.mjs";
import "./android-back.test.mjs";
import "./diagnostic-log.test.mjs";
test("Rick and Morty use bundled character art outside the power button", async () => {
  const dashboard = await readFile(new URL("../app/ui/Dashboard.tsx", import.meta.url), "utf8");
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  const asset = "themes/rick-morty/characters.svg";
  const original = await readFile(new URL(`../public/${asset}`, import.meta.url), "utf8");
  assert.equal(await readFile(new URL(`../out/${asset}`, import.meta.url), "utf8"), original);
  assert.match(original, /<title>Рик и Морти/);
  assert.match(dashboard, /<\/button>[\s\S]*?<div className="power-details">[\s\S]*?themeReady && theme === "rick-morty" && <div className="rm-character-art" aria-hidden="true"/);
  assert.match(css, /\.rm-character-art \{[^}]*characters\.svg[^}]*pointer-events: none/);
  assert.match(css, /@media \(max-width: 760px\)[\s\S]*?\.rm-character-art \{ width: clamp\(140px, 44vw, 208px\)/);
});

test("Linux worker calibration suggests a draft without automatically saving it", async () => {
  const settings = await readFile(new URL("../app/ui/SettingsModal.tsx", import.meta.url), "utf8");
  const panel = settings.slice(settings.indexOf("function QualificationWorkers("), settings.indexOf("function QualificationForm("));
  assert.match(panel, /<option value=\{0\}>Авто<\/option>/);
  assert.match(panel, /actions\.workerCalibration\(true\)/);
  assert.match(panel, /onChange\(test\.recommended\)/);
  assert.doesNotMatch(panel, /updateQualification/);
  assert.match(settings, /!androidManual && <QualificationWorkers/);
  assert.match(settings, /!androidManual && \{ worker_limit: workerLimit \}/);
});

test("reduced motion stops animations instead of accelerating infinite loops", async () => {
  const css = await readFile(new URL("../app/globals.css", import.meta.url), "utf8");
  assert.match(css, /prefers-reduced-motion: reduce\)[^}]*animation: none !important/);
  assert.doesNotMatch(css, /animation-duration: \.01ms/);
});
