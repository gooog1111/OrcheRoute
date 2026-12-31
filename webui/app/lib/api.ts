import { platformCapabilities } from "../platform/runtime";

export type ConnectionIdentity = {
  ip: string;
  country_code?: string;
  region?: string;
  flag?: string;
  updated_at?: number;
};

export type SystemTimeStatus = {
  unix: number;
  timezone: string;
  status: "checking" | "synchronized" | "unsynchronized" | "unavailable" | "invalid_date";
  ntp_enabled: boolean;
  synchronized: boolean;
  supported: boolean;
  checked_at: number;
  syncing: boolean;
  error?: string;
};

export type OrcheRouteStatus = {
  version: number;
  timestamp: number;
  updated_at: number;
  stale: boolean;
  connectivity: string;
  system_time?: SystemTimeStatus;
  service?: { enabled: boolean };
  wan: { interface: string; available: boolean | null; mode?: "normal" | "allowlist" | "offline" | "unknown"; identity?: ConnectionIdentity };
  network: {
    capture_mode: "interfaces" | "system" | string;
    direct_interface: string;
    vpn_underlay_interface: string;
  };
  proxy: {
    mode: "auto" | "manual" | "emergency";
    active_node: string | null;
    active_pool: "primary" | "emergency" | "whitelist" | null;
    failure_streak: number;
    last_switch: number;
    manual_until: number;
    identity?: ConnectionIdentity;
  };
  mobile?: {
    state: string;
    message: string;
    permission_granted: boolean;
    engine_ready: boolean;
  };
};

export type Pool = {
  id: "primary" | "emergency" | "whitelist";
  priority: number;
  total: number;
  alive: number;
  selected: boolean;
};

export type Node = {
  id: string;
  display_name: string;
  pool: "primary" | "emergency" | "whitelist";
  priority: number;
  alive: boolean;
  activation_required?: boolean;
  delay_ms: number | null;
  speed_mbps?: number;
  stability_ratio?: number;
  score?: number;
  country?: string;
  selected: boolean;
  source_id?: string | null;
  source_name?: string | null;
};

export type SavedHWID = { id: string; name: string; value: string };
export type SubscriptionHWIDs = { current: string; saved: SavedHWID[] };
export function getSubscriptionHWIDs() { return request<SubscriptionHWIDs>("/v1/subscription-hwid"); }

export type Subscription = {
  id: string;
  name: string;
  group: "primary" | "emergency";
  parser: string;
  hwid_mode?: "none" | "current" | "custom";
  hwid?: string;
  enabled: boolean;
  interval_seconds: number;
  last_status: string;
  last_links: number;
  last_error?: string | null;
  last_attempt?: number;
  last_success?: number;
  next_update?: number | null;
  last_tested?: number;
  last_available?: number;
  last_result?: string;
  builtin_default?: boolean;
  description?: string;
  repository?: string;
};

type AcceptedOperation = {
  accepted: boolean;
  already_running?: boolean;
  missing_or_disabled?: boolean;
};

function requireAccepted(result: AcceptedOperation): AcceptedOperation {
  if (result.accepted) return result;
  if (result.already_running) throw new Error("Проверка или обновление уже выполняется.");
  if (result.missing_or_disabled) throw new Error("Подписка выключена или больше не существует.");
  throw new Error("Контроллер не запустил проверку подписки.");
}

export type NetworkRole = { interface: string; gateway: string | null; source: string | null };
export type CaptureConfig = {
  mode: "interfaces" | "system";
  interfaces: string[];
  bypass_local: boolean;
  bypass_cidrs: string[];
  management_cidrs: string[];
  dns_hijack: boolean;
  strict_route: boolean;
};
export type NetworkProfile = {
  version: 1;
  revision: number;
  updated_at: number;
  roles: { direct: NetworkRole; vpn_underlay: NetworkRole };
  capture: CaptureConfig;
  dns: DnsConfig;
};
export type NetworkState = {
  desired: NetworkProfile;
  active: NetworkProfile;
  in_sync: boolean;
  apply: { status?: string; revision?: number; updated_at?: number; error?: string; rolled_back?: boolean; message?: string };
};

export type DnsConfig = {
  direct: string[];
  proxy: string[];
  vpn_underlay: string[];
  bootstrap: string[];
  cache_algorithm: "arc" | "lru";
  prefer_h3: boolean;
  use_hosts: boolean;
  ipv6: boolean;
};

export type RouteState = {
  revision: number;
  default: "proxy" | "direct" | "block";
  lists: { direct: string[]; proxy: string[]; block: string[] };
  stats: Record<string, { compiled_rules?: number; entries?: number }>;
};

export type InterfaceInfo = {
  name: string;
  kind: string;
  state: string;
  loopback: boolean;
  addresses: { family: string; cidr: string; scope: string }[];
};

export type WebAccess = {
  username: string;
  management_cidrs: string[];
  addresses: {
    interface: string;
    address: string;
    cidr: string;
    scope: string;
    http_url: string;
    https_url: string | null;
    certificate_matches: boolean;
  }[];
  https: {
    mode: "auto" | "custom" | "disabled";
    enabled: boolean;
    canonical_url: string | null;
    certificate_name: string | null;
    cert_path: string;
    key_path: string;
    local_ca_available: boolean;
    ca_download_url: string | null;
    error: string | null;
  };
};

export type QualificationPolicy = {
  version: 1;
  defaults: { opening_filter_mode?: "off" | "require" | "exclude"; opening_filter_url?: string; worker_limit?: number; excluded_countries: string[]; min_speed_mbps: number; stability_ratio: number; tcp_timeout_ms: number; url_timeout_ms: number; geo_timeout_ms: number; speed_timeout_ms: number; url_test_urls: string[]; allowlist_probe_url: string; open_internet_probe_url: string; allowlist_use_emergency_subscriptions: boolean };
  pools: Record<"primary" | "emergency", { url_limit: number; speed_candidates: number; speed_candidates_per_source: number; keep: number; excluded_countries?: string[] | null; min_speed_mbps?: number | null; stability_ratio?: number | null }>;
};

export type QualificationReport = {
  input: number;
  tcp_alive: number;
  url_alive: number;
  speed_tested: number;
  geo_enabled?: boolean;
  geo_passed?: number;
  qualified: number;
  retained: number;
  baseline_mbps?: number;
  baseline_ratio?: number;
  threshold_mbps?: number;
  threshold_source?: "wan_baseline" | "configured_fallback";
  outcomes?: Record<string, number>;
  sources?: Record<string, {
    input: number;
    tcp_alive: number;
    url_alive: number;
    speed_tested: number;
    geo_passed?: number;
    qualified: number;
    retained: number;
    outcomes?: Record<string, number>;
  }>;
};
export type QualificationState = { policy: QualificationPolicy; effective: Record<string, unknown>; reports: Record<string, QualificationReport | null> };

export type WorkerCalibration = {
  status: "idle" | "running" | "success" | "error";
  recommended: number;
  samples: { workers: number; probes_per_second: number; response_p95_ms: number; passed: boolean }[];
};

export type ComponentStatus = {
  mihomo: {
    installed: boolean;
    version: string;
    installed_version: string;
    latest_version: string | null;
    update_available: boolean;
    checked_at: number;
    release_url?: string | null;
  };
  geoip: { installed: boolean; updated_at: number; size: number };
  geosite: { installed: boolean; updated_at: number; size: number };
  auto_update: boolean;
  interval_hours: number;
  next_geo_update?: number | null;
  geo_source: "metacubex" | "runetfreedom" | "loyalsoldier" | "custom";
  geoip_url?: string;
  geosite_url?: string;
  geo_sources: { id: string; name: string; description: string; geoip_url: string; geosite_url: string }[];
  installed_geo_source?: { id?: string; name?: string; updated_at?: number };
  catalog?: { geoip?: string[]; geosite?: string[] };
};

export type DashboardData = {
  liveSelectedNodes?: Node[];
  status: OrcheRouteStatus;
  pools: Pool[];
  nodes: Node[];
  subscriptions: Subscription[];
  network: NetworkState | null;
  interfaces: InterfaceInfo[];
  qualification: QualificationState | null;
  dns: { active: DnsConfig; in_sync: boolean } | null;
  routes: RouteState | null;
  components: ComponentStatus | null;
  operations: OperationSnapshot | null;
  access: WebAccess | null;
  appUpdate: AndroidAppUpdateStatus | null;
	callServer: CallServerState | null;
};

export type CallServerClient = {
	allow_lan?: boolean | null;
	id: string;
	name: string;
	enabled: boolean;
	created_at: number;
	expires_at?: number;
	traffic_limit_bytes?: number;
	traffic_used_bytes: number;
	traffic_rx_bytes: number;
	traffic_tx_bytes: number;
	last_seen_at?: number;
	available: boolean;
};

export type CallServerConfig = {
	legacy_invitation?: boolean;
	version: 2;
	enabled: boolean;
	listen_address: string;
	public_endpoint?: string;
	backend_address: string;
	invitation_configured: boolean;
	invitation_count: number;
	subscription_base_url?: string;
	ordinary_enabled: boolean;
	vless_listen_address: string;
	trojan_listen_address: string;
	hysteria2_listen_address: string;
	fake_sni: string;
	allow_lan: boolean;
	clients: CallServerClient[];
};

export type CallServerState = {
	config: CallServerConfig;
	telemost?: TelemostStatus;
	status: { active: boolean; listen_address?: string; backend_address?: string; clients: number; started_at?: number; last_error?: string };
	capabilities: { transport: string; profile: string; backend: string; beta: boolean };
};

export type TelemostStatus = {
	enabled: boolean;
	room_configured: boolean;
	joined: boolean;
	error?: string;
};

export type CallServerAutoConfigResult = {
	configured: boolean;
	config: CallServerConfig;
	source: string;
	public_ip: string;
	tcp_port: string;
	warnings: string[];
};

export type OperationSnapshot = {
  subscription_update: {
    status: "idle" | "queued" | "running" | "cancelling" | "cancelled" | "success" | "warning" | "error";
    phase: string;
    message?: string;
    current?: number;
    total?: number;
    error?: string;
    failures?: string[];
    pools?: Record<string, {
      sources?: number;
      fetched?: number;
      accepted?: number;
      rejected?: number;
      reason?: string;
    }>;
    updated_at: number;
    active: boolean;
    allowlist_scan?: boolean;
    connectivity?: "normal" | "allowlist" | "offline" | "unknown";
  };
  network_apply: {
    status?: string;
    revision?: number;
    error?: string;
    rolled_back?: boolean;
    updated_at?: number;
    message?: string;
    active?: boolean;
  };
  component_update: {
    status: "idle" | "queued" | "running" | "success" | "error";
    phase: string;
    message?: string;
    error?: string;
    current?: number;
    total?: number;
    updated_at: number;
    active: boolean;
  };
};

type RequestOptions = RequestInit & { body?: string };

type AndroidRuntimeResponse = {
  status: number;
  body: unknown;
};

type AndroidRuntimeBridge = {
  request(method: string, path: string, body: string): string;
  scanQr?: () => void;
  openTextFile?: () => void;
  saveTextFile?: (filename: string, content: string) => void;
  saveDiagnosticLog?: () => void;
  diagnosticLogState?: () => number;
  setDiagnosticLogRecording?: (enabled: boolean) => void;
  hideKeyboard?: () => void;
  appUpdateStatus?: () => string;
  checkAppUpdate?: () => boolean;
  installAppUpdate?: () => boolean;
};

export type AndroidAppUpdateStatus = {
  state: "idle" | "checking" | "current" | "available" | "downloading" | "permission" | "installer" | "error";
  message: string;
  current_version: string;
  current_version_code?: number;
  latest_version?: string;
  latest_version_code?: number;
  current?: number;
  total?: number;
  error?: string;
  active: boolean;
	supported?: boolean;
	update_available?: boolean;
};

function androidBridge() {
  return typeof window !== "undefined"
    ? (window as Window & { OrcheRouteAndroid?: AndroidRuntimeBridge }).OrcheRouteAndroid
    : undefined;
}

export function canScanQr() {
  return typeof androidBridge()?.scanQr === "function";
}

export function scanQr() {
  const bridge = androidBridge();
  if (typeof bridge?.scanQr !== "function") throw new Error("qr_scanner_unavailable");
  bridge.scanQr();
}

export function canOpenTextFile() {
  return typeof androidBridge()?.openTextFile === "function";
}

export function openTextFile() {
  const bridge = androidBridge();
  if (typeof bridge?.openTextFile !== "function") return false;
  bridge.openTextFile();
  return true;
}

export function saveTextFile(filename: string, content: string) {
  const bridge = androidBridge();
  if (typeof bridge?.saveTextFile !== "function") return false;
  bridge.saveTextFile(filename, content);
  return true;
}

export function saveDiagnosticLog() {
  const bridge = androidBridge();
  if (typeof bridge?.saveDiagnosticLog !== "function") return false;
  bridge.saveDiagnosticLog();
  return true;
}

export function getDiagnosticLogState() {
  const bridge = androidBridge();
  if (typeof bridge?.diagnosticLogState !== "function" || typeof bridge.setDiagnosticLogRecording !== "function") return null;
  const state = bridge.diagnosticLogState();
  return { recording: Boolean(state & 1), hasLog: Boolean(state & 2) };
}

export function setDiagnosticLogRecording(enabled: boolean) {
  androidBridge()?.setDiagnosticLogRecording?.(enabled);
  return getDiagnosticLogState();
}

export function dismissAndroidKeyboard() {
  const bridge = androidBridge();
  if (typeof bridge?.hideKeyboard !== "function") return false;
  bridge.hideKeyboard();
  return true;
}

export function getAndroidAppUpdateStatus(): AndroidAppUpdateStatus | null {
  const bridge = androidBridge();
  if (typeof bridge?.appUpdateStatus !== "function") return null;
  try {
    return JSON.parse(bridge.appUpdateStatus()) as AndroidAppUpdateStatus;
  } catch {
    return null;
  }
}

export function checkAndroidAppUpdate() {
  const bridge = androidBridge();
  return typeof bridge?.checkAppUpdate === "function" && bridge.checkAppUpdate();
}

export function installAndroidAppUpdate() {
  const bridge = androidBridge();
  return typeof bridge?.installAppUpdate === "function" && bridge.installAppUpdate();
}

export function getServerAppUpdateStatus() { return request<AndroidAppUpdateStatus>("/v1/app-update"); }
export function getServerSystemTime() { return request<SystemTimeStatus>("/v1/system/time"); }

async function request<T>(path: string, options: RequestOptions = {}): Promise<T> {
  const android = androidBridge();
  if (android && typeof android.request === "function") {
    const method = options.method ?? "GET";
    const raw = android.request(method, path, options.body ?? "");
    let result: AndroidRuntimeResponse;
    try {
      result = JSON.parse(raw) as AndroidRuntimeResponse;
    } catch {
      throw new Error("mobile_runtime_invalid_response");
    }
    if (result.status < 200 || result.status >= 300) {
      const payload = result.body as { error?: string; message?: string } | null;
      throw new Error(payload?.message ?? payload?.error ?? `HTTP ${result.status}`);
    }
    return result.body as T;
  }

  const response = await fetch(`/api${path}`, {
    ...options,
    headers: {
      Accept: "application/json",
      ...(options.body || (options.method && options.method !== "GET" && options.method !== "HEAD") ? { "Content-Type": "application/json" } : {}),
      ...(options.method && options.method !== "GET" ? { "X-OrcheRoute-UI": "1" } : {}),
      ...options.headers,
    },
    cache: "no-store",
  });

  const payload = await response.json().catch(() => ({}));
  if (!response.ok) {
    const reason = typeof payload.error === "string" ? payload.error : `HTTP ${response.status}`;
    throw new Error(reason);
  }
  return payload as T;
}

export async function loadDashboard(): Promise<DashboardData> {
  const [status, pools, nodes, subscriptions, network, interfaces, qualification, dns, routes, components, operations, access, appUpdate, callServer] = await Promise.all([
    request<OrcheRouteStatus>("/v1/status"),
    request<{ pools: Pool[] }>("/v1/pools").catch(() => ({ pools: [] })),
    request<{ nodes: Node[] }>("/v1/nodes").catch(() => ({ nodes: [] })),
    request<{ subscriptions: Subscription[] }>("/v1/subscriptions").catch(() => ({ subscriptions: [] })),
    request<NetworkState>("/v1/network/profile").catch(() => null),
    request<{ interfaces: InterfaceInfo[] }>("/v1/network/interfaces").catch(() => ({ interfaces: [] })),
    request<QualificationState>("/v1/qualification").catch(() => null),
    request<{ active: DnsConfig; in_sync: boolean }>("/v1/dns").catch(() => null),
    request<RouteState>("/v1/routes").catch(() => null),
    request<ComponentStatus>("/v1/components").catch(() => null),
    request<OperationSnapshot>("/v1/operations").catch(() => null),
    platformCapabilities().showAccessSettings ? request<WebAccess>("/v1/web/access").catch(() => null) : Promise.resolve(null),
    platformCapabilities().appUpdater === "android" ? Promise.resolve(getAndroidAppUpdateStatus()) : request<AndroidAppUpdateStatus>("/v1/app-update").catch(() => null),
	platformCapabilities().kind === "server" ? request<CallServerState>("/v1/call-server").catch(() => null) : Promise.resolve(null),
  ]);
  return {
    status,
    pools: pools.pools,
    nodes: nodes.nodes,
    subscriptions: subscriptions.subscriptions,
    network,
    interfaces: interfaces.interfaces,
    qualification,
    dns,
    routes,
    components,
    operations,
    access,
    appUpdate,
	callServer,
  };
}

export async function loadLiveDashboard(current: DashboardData): Promise<DashboardData> {
  if (platformCapabilities().kind === "server") {
    const [live, operations] = await Promise.all([
      request<{ status: OrcheRouteStatus; pools: Pool[]; selected_nodes: Node[] }>("/v1/dashboard/live"),
      loadOperations().catch(() => current.operations),
    ]);
    return { ...current, status: live.status, pools: live.pools, liveSelectedNodes: live.selected_nodes, operations };
  }
  const [status, pools, nodes, operations] = await Promise.all([
    request<OrcheRouteStatus>("/v1/status"),
    request<{ pools: Pool[] }>("/v1/pools").catch(() => ({ pools: current.pools })),
    request<{ nodes: Node[] }>("/v1/nodes").catch(() => ({ nodes: current.nodes })),
    request<OperationSnapshot>("/v1/operations").catch(() => current.operations),
  ]);
  return { ...current, status, pools: pools.pools, nodes: nodes.nodes, operations };
}

export function loadOperations(): Promise<OperationSnapshot> {
  return request<OperationSnapshot>("/v1/operations");
}

export const actions = {
  workerCalibration(start = false) {
    return request<WorkerCalibration>("/v1/qualification/workers/test", start ? { method: "POST", body: "{}" } : undefined);
  },
  saveSubscriptionHWIDs(saved: SavedHWID[]) {
    return request<SubscriptionHWIDs>("/v1/subscription-hwid", { method: "PUT", body: JSON.stringify({ saved }) });
  },
  syncSystemTime() {
    return request<{ accepted: boolean }>("/v1/system/time/sync", { method: "POST", body: "{}" });
  },
	autoConfigureCallServer(browserOrigin: string) {
		return request<CallServerAutoConfigResult>("/v1/call-server/auto-configure", { method: "POST", body: JSON.stringify({ browser_origin: browserOrigin }) });
	},
	saveCallServer(config: Omit<CallServerConfig, "clients" | "invitation_configured" | "invitation_count" | "legacy_invitation"> & { invitation_url?: string; invitation_urls?: string[] }) {
		return request<{ saved: boolean; config: CallServerConfig }>("/v1/call-server", { method: "PUT", body: JSON.stringify(config) });
	},
	saveTelemost(enabled: boolean, room?: string) {
		return request<TelemostStatus>("/v1/call-server/telemost", { method: "PUT", body: JSON.stringify({ enabled, room }) });
	},
	setCallServerEnabled(enabled: boolean) {
		return request<{ status: CallServerState["status"] }>(`/v1/call-server/${enabled ? "apply" : "disable"}`, { method: "POST", body: "{}" });
	},
	createCallServerClient(payload: { name: string; expires_at?: number; traffic_limit_bytes?: number }) {
		return request<{ client: CallServerClient; subscription_path: string; subscription_url: string }>("/v1/call-server/clients", { method: "POST", body: JSON.stringify(payload) });
	},
	updateCallServerClient(id: string, payload: { name: string; enabled: boolean; expires_at?: number; traffic_limit_bytes?: number; reset_traffic?: boolean; rotate_token?: boolean; allow_lan?: boolean | null }) {
		return request<{ updated: boolean; client: CallServerClient }>(`/v1/call-server/clients/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(payload) });
	},
	deleteCallServerClient(id: string) {
		return request<{ deleted: boolean }>(`/v1/call-server/clients/${encodeURIComponent(id)}`, { method: "DELETE", body: "{}" });
	},
	callServerSubscription(id: string) {
		return request<{ subscription_path: string; subscription_url: string }>(`/v1/call-server/clients/${encodeURIComponent(id)}/subscription`);
	},
	callServerProfile(id: string) {
		return request<{ profile: string }>(`/v1/call-server/clients/${encodeURIComponent(id)}/profile`);
	},
  setEnabled(enabled: boolean) {
    return request<{ accepted: boolean; enabled: boolean }>(
      `/v1/service/${enabled ? "enable" : "disable"}`,
      { method: "POST", body: "{}" },
    );
  },
  reconnectSelected() {
    return request<{ accepted: boolean }>("/v1/service/reconnect", { method: "POST", body: "{}" });
  },
  setAuto() {
    return request<{ accepted: boolean }>("/v1/control/auto", { method: "POST", body: "{}" });
  },
  setEmergency() {
    return request<{ accepted: boolean }>("/v1/control/emergency", { method: "POST", body: "{}" });
  },
  setManual(nodeId: string) {
    return request<{ accepted: boolean }>("/v1/control/manual", {
      method: "POST",
      body: JSON.stringify({ node_id: nodeId, lock_seconds: 0 }),
    });
  },
  refreshSubscriptions() {
    return request<AcceptedOperation>("/v1/subscriptions/refresh", { method: "POST", body: "{}" }).then(requireAccepted);
  },
  checkServers() {
    return request<AcceptedOperation>("/v1/subscriptions/check", { method: "POST", body: "{}" }).then(requireAccepted);
  },
  cancelSubscriptionUpdate() {
    return request<{ accepted: boolean; active: boolean }>("/v1/operations/subscription-update/cancel", { method: "POST", body: "{}" });
  },
  scanWhitelistPool() {
    return request<AcceptedOperation>("/v1/whitelist/scan", { method: "POST", body: "{}" }).then(requireAccepted);
  },
  refreshSubscription(id: string) {
    return request<AcceptedOperation>(`/v1/subscriptions/${encodeURIComponent(id)}/refresh`, { method: "POST", body: "{}" }).then(requireAccepted);
  },
  checkSubscription(id: string) {
    return request<AcceptedOperation>(`/v1/subscriptions/${encodeURIComponent(id)}/check`, { method: "POST", body: "{}" }).then(requireAccepted);
  },
  revealSubscriptionSecret(id: string) {
    return request<{ id: string; secret: string }>(`/v1/subscriptions/${encodeURIComponent(id)}/secret`, { method: "POST", body: "{}" });
  },
  exportSubscription(id: string) {
    return request<{ id: string; name: string; parser: string; secret: string; links: string[] }>(`/v1/subscriptions/${encodeURIComponent(id)}/export`, { method: "POST", body: "{}" });
  },
  updateComponents(component: "check" | "geo" | "core" | "all") {
    return request<{ accepted: boolean }>("/v1/components/update", { method: "POST", body: JSON.stringify({ component }) });
  },
  checkAppUpdate() { return request<{accepted:boolean}>("/v1/app-update/check", {method:"POST", body:"{}"}); },
  installAppUpdate() { return request<{accepted:boolean}>("/v1/app-update/install", {method:"POST", body:"{}"}); },
  updateComponentSettings(payload: { geo_auto_update: boolean; geo_interval_hours: number; geo_source: string; geoip_url?: string; geosite_url?: string }) {
    return request<{ updated: boolean }>("/v1/components/settings", {
      method: "PUT",
      body: JSON.stringify(payload),
    });
  },
  updateQualification(defaults: QualificationPolicy["defaults"], pools?: Partial<QualificationPolicy["pools"]>) {
    return request<{ updated: boolean; policy: QualificationPolicy }>("/v1/qualification/policy", {
      method: "PUT",
      body: JSON.stringify({ defaults, ...(pools ? { pools } : {}) }),
    });
  },
  updateWebAccess(username: string, password: string) {
    return request<{ updated: boolean; username: string; reauthentication_required: boolean }>("/v1/web/access", {
      method: "PUT",
      body: JSON.stringify({ section: "credentials", username, password }),
    });
  },
  updateWebTls(payload: { mode: "auto" | "custom" | "disabled"; cert_path?: string; key_path?: string; certificate_name?: string }) {
    return request<{ updated: boolean; restart_required: boolean }>("/v1/web/access", {
      method: "PUT",
      body: JSON.stringify({ section: "tls", ...payload }),
    });
  },
  validateNetwork(profile: NetworkProfile) {
    return request<{ profile: NetworkProfile }>("/v1/network/validate", { method: "POST", body: JSON.stringify({ profile }) });
  },
  saveNetwork(revision: number, profile: NetworkProfile) {
    return request<{ updated: boolean; desired: NetworkProfile }>("/v1/network/profile", { method: "PUT", body: JSON.stringify({ revision, profile }) });
  },
  applyNetwork(revision: number, confirmSystemCapture = false) {
    return request<{ accepted: boolean; revision: number }>("/v1/network/apply", { method: "POST", body: JSON.stringify({ revision, confirm_system_capture: confirmSystemCapture }) });
  },
  validateDns(dns: DnsConfig) {
    return request<{ config: DnsConfig }>("/v1/dns/validate", { method: "POST", body: JSON.stringify({ dns }) });
  },
  saveDns(revision: number, dns: DnsConfig) {
    return request<{ updated: boolean; network_revision: number }>("/v1/dns", { method: "PUT", body: JSON.stringify({ revision, dns }) });
  },
  validateRoutes(defaultAction: RouteState["default"], lists: RouteState["lists"]) {
    return request<{ valid: boolean }>("/v1/routes/validate", { method: "POST", body: JSON.stringify({ default: defaultAction, lists }) });
  },
  saveRoutes(revision: number, defaultAction: RouteState["default"], lists: RouteState["lists"]) {
    return request<{ updated: boolean; applied: boolean; apply_pending?: boolean; routes: RouteState }>("/v1/routes", { method: "PUT", body: JSON.stringify({ revision, default: defaultAction, lists }) });
  },
  createSubscription(payload: { name: string; group: "primary" | "emergency"; parser: string; secret: string; enabled: boolean; interval_seconds: number; hwid_mode?: string; hwid?: string }) {
    return request<{ subscription: Subscription }>("/v1/subscriptions", { method: "POST", body: JSON.stringify(payload) });
  },
  importSubscriptions(subscriptions: { name: string; group: "primary" | "emergency"; parser: string; secret: string; enabled: boolean; interval_seconds: number; hwid_mode?: string; hwid?: string }[]) {
    return request<{ created: Subscription[]; skipped: { name: string; reason: string }[]; refresh_scheduled: boolean }>("/v1/subscriptions/import", { method: "POST", body: JSON.stringify({ subscriptions }) });
  },
  updateSubscription(id: string, payload: Partial<{ name: string; group: "primary" | "emergency"; parser: string; secret: string; enabled: boolean; interval_seconds: number; hwid_mode?: string; hwid?: string }>) {
    return request<{ subscription: Subscription }>(`/v1/subscriptions/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(payload) });
  },
  updateDefaultEmergency(enabledIds: string[]) {
    return request<{ updated: boolean; refresh_scheduled: boolean }>("/v1/subscriptions/default-emergency", {
      method: "PUT",
      body: JSON.stringify({ enabled_ids: enabledIds }),
    });
  },
  deleteSubscription(id: string) {
    return request<{ deleted: boolean }>(`/v1/subscriptions/${encodeURIComponent(id)}`, { method: "DELETE", body: "{}" });
  },
  deleteNode(id: string) {
    return request<{
      deleted: boolean;
      node: { id: string; pool: Node["pool"]; was_selected: boolean; remaining: number };
    }>(`/v1/nodes/${encodeURIComponent(id)}`, { method: "DELETE", body: "{}" });
  },
  clearPool(pool: Node["pool"]) {
    return request<{ cleared: boolean; pool: Node["pool"]; remaining: number }>(
      `/v1/pools/${encodeURIComponent(pool)}`,
      { method: "DELETE", body: "{}" },
    );
  },
};
