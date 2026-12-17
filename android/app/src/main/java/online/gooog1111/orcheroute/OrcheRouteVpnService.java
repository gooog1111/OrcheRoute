package online.gooog1111.orcheroute;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.Context;
import android.content.BroadcastReceiver;
import android.content.Intent;
import android.content.IntentFilter;
import android.net.ConnectivityManager;
import android.net.LinkProperties;
import android.net.NetworkCapabilities;
import android.net.NetworkRequest;
import android.net.VpnService;
import android.net.Network;
import android.os.Build;
import android.os.IBinder;
import android.os.ParcelFileDescriptor;
import android.os.SystemClock;
import android.util.Log;

import org.json.JSONObject;

import java.io.File;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.ScheduledFuture;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.TreeSet;

import freeturnbridge.EventSink;
import freeturnbridge.Freeturnbridge;
import mobilecore.Mobilecore;

/**
 * Owns Android's VPN permission and future TUN descriptor. No TUN is created
 * until the native Mihomo bridge is present, preventing accidental blackholes.
 */
public final class OrcheRouteVpnService extends VpnService {
    static final String ACTION_START = "online.gooog1111.orcheroute.START";
    static final String ACTION_STOP = "online.gooog1111.orcheroute.STOP";
    static final String ACTION_RELOAD = "online.gooog1111.orcheroute.RELOAD";
    static final String ACTION_STOP_ERROR = "online.gooog1111.orcheroute.STOP_ERROR";
	static final String ACTION_PAUSE_NETWORK = "online.gooog1111.orcheroute.PAUSE_NETWORK";
    private static final String CHANNEL_ID = "orcheroute_vpn";
    private static final int NOTIFICATION_ID = 1042;
    private static final String DIRECT_TEST_CONFIG = """
            mode: rule
            log-level: info
            ipv6: false
            find-process-mode: off
            dns:
              enable: true
              ipv6: false
              enhanced-mode: fake-ip
              fake-ip-range: 198.18.0.1/16
              nameserver:
                - 1.1.1.1
                - 8.8.8.8
            rules:
              - MATCH,DIRECT
            """;

    private final ExecutorService worker = Executors.newSingleThreadExecutor();
    private final ScheduledExecutorService healthWorker = Executors.newSingleThreadScheduledExecutor();
    private final ScheduledExecutorService trafficWorker = Executors.newSingleThreadScheduledExecutor();
    private final ScheduledExecutorService identityWorker = Executors.newSingleThreadScheduledExecutor();
    private final Object tunnelLock = new Object();
    private ParcelFileDescriptor vpnInterface;
    private volatile boolean connected;
    private volatile boolean starting;
    private volatile boolean stopping;
    private volatile int consecutiveWhitelistHealthFailures;
    private volatile long proxyConnectedAtElapsedMs;
    private ScheduledFuture<?> healthMonitor;
    private ScheduledFuture<?> trafficMonitor;
    private ScheduledFuture<?> identityMonitor;
    private volatile String notificationNode = "";
    private volatile boolean freeTURNActive;
    private volatile boolean telemostActive;
    private final AtomicBoolean telemostFailureReported = new AtomicBoolean(false);
    private volatile boolean packetTunnelActive;
    private final AtomicBoolean freeTurnRecoveryTriggered = new AtomicBoolean(false);
    private final FreeTurnUnderlayPolicy underlayPolicy = new FreeTurnUnderlayPolicy();
    private ConnectivityManager underlayManager;
    private boolean underlayCallbackRegistered;
    private boolean wakeReceiverRegistered;
    private final ConnectivityManager.NetworkCallback underlayCallback = new ConnectivityManager.NetworkCallback() {
        @Override public void onAvailable(Network network) { queueUnderlayCheck(false); }
        @Override public void onLost(Network network) { queueUnderlayCheck(false); }
        @Override public void onCapabilitiesChanged(Network network, NetworkCapabilities caps) { queueUnderlayCheck(false); }
        @Override public void onLinkPropertiesChanged(Network network, LinkProperties properties) { queueUnderlayCheck(false); }
    };
    private final BroadcastReceiver wakeReceiver = new BroadcastReceiver() {
        @Override public void onReceive(Context context, Intent intent) { queueUnderlayCheck(true); }
    };

    @Override public void onCreate() {
        super.onCreate();
        underlayManager = getSystemService(ConnectivityManager.class);
        try {
            underlayManager.registerNetworkCallback(new NetworkRequest.Builder()
                    .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
                    .addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(), underlayCallback);
            underlayCallbackRegistered = true;
        } catch (RuntimeException error) { Log.w("OrcheRouteFreeTURN", "underlay callback unavailable; polling remains active", error); }
        IntentFilter filter = new IntentFilter(Intent.ACTION_USER_PRESENT);
        if (Build.VERSION.SDK_INT >= 33) registerReceiver(wakeReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        else registerReceiver(wakeReceiver, filter);
        wakeReceiverRegistered = true;
    }

    private void queueUnderlayCheck(boolean afterUnlock) {
        try { trafficWorker.execute(() -> checkFreeTURNUnderlay(afterUnlock)); }
        catch (java.util.concurrent.RejectedExecutionException ignored) { /* Service destroyed. */ }
    }

    private String physicalNetworkKey() {
        Network network = MobileRuntime.get(this).identityPhysicalNetwork();
        if (network == null) return "";
        LinkProperties properties = underlayManager.getLinkProperties(network);
        TreeSet<String> addresses = new TreeSet<>();
        if (properties != null) properties.getLinkAddresses().forEach(address -> addresses.add(address.toString()));
        return network.getNetworkHandle() + ":" + (properties == null ? "" : properties.getInterfaceName()) + ":" + addresses;
    }

    private void checkFreeTURNUnderlay(boolean afterUnlock) {
        synchronized (tunnelLock) {
            if (!connected || starting || stopping || !freeTURNActive) return;
            try {
                String network = physicalNetworkKey();
                if (underlayPolicy.observe(network, SystemClock.elapsedRealtime())) {
                    // Rebuild allocations, not the TUN, profile, or VPN on/off intent.
                    Freeturnbridge.reconnect();
                    Log.i("OrcheRouteFreeTURN", "physical network changed; reconnect requested");
                } else if (afterUnlock && !network.isEmpty()) {
                    // The native wake probe checks incoming liveness before
                    // recycling stale allocations (even if Android kept netId).
                    Freeturnbridge.wake();
                    Log.i("OrcheRouteFreeTURN", "unlock; native liveness check requested");
                }
            } catch (Throwable error) { Log.w("OrcheRouteFreeTURN", "underlay recovery failed", error); }
        }
    }

    static void start(Context context) {
        Intent intent = new Intent(context, OrcheRouteVpnService.class).setAction(ACTION_START);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) context.startForegroundService(intent);
        else context.startService(intent);
    }

    static void stop(Context context) {
        context.startService(new Intent(context, OrcheRouteVpnService.class).setAction(ACTION_STOP));
    }

    static void stopWithError(Context context) {
        context.startService(new Intent(context, OrcheRouteVpnService.class).setAction(ACTION_STOP_ERROR));
    }

    static void reload(Context context) {
        Intent intent = new Intent(context, OrcheRouteVpnService.class).setAction(ACTION_RELOAD);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) context.startForegroundService(intent);
        else context.startService(intent);
    }

	static void pauseForNetwork(Context context) {
		Intent intent = new Intent(context, OrcheRouteVpnService.class).setAction(ACTION_PAUSE_NETWORK);
		if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) context.startForegroundService(intent);
		else context.startService(intent);
	}

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String action = intent == null ? ACTION_START : intent.getAction();
        if (ACTION_STOP.equals(action)) {
            stopping = true;
            stopTunnel();
			stopFreeTURN();
            MobileRuntime.get(this).onDisabled();
            stopForeground(true);
            stopSelfResult(startId);
            return START_NOT_STICKY;
        }
        if (ACTION_STOP_ERROR.equals(action)) {
			stopping = true; stopTunnel(); stopFreeTURN(); stopForeground(true); stopSelfResult(startId);
            return START_NOT_STICKY;
        }
		if (ACTION_PAUSE_NETWORK.equals(action)) {
			createChannel();
			startForeground(NOTIFICATION_ID, notification("Ожидаем доступную сеть…"));
			stopping = true;
			worker.execute(() -> {
				stopTunnel();
				starting = false;
				stopping = false;
			});
			return START_STICKY;
		}

        createChannel();
        startForeground(NOTIFICATION_ID, notification("Запускаем VPN…"));
        if (ACTION_RELOAD.equals(action)) {
            if (starting) {
                Log.i("OrcheRouteEngine", "reload coalesced while startup is active");
                return START_STICKY;
            }
            stopping = true;
            worker.execute(() -> {
                stopTunnel();
                stopping = false;
                starting = true;
                startEngine();
            });
            return START_STICKY;
        }
        if (connected) {
            return START_STICKY;
        }
        if (!connected && !starting) {
            starting = true;
            stopping = false;
            worker.execute(this::startEngine);
        }
        return START_STICKY;
    }

    private void startEngine() {
        ParcelFileDescriptor descriptor = null;
        try {
            Log.i("OrcheRouteEngine", "start requested");
            File home = new File(getFilesDir(), "mihomo");
            if (!home.isDirectory() && !home.mkdirs()) throw new IllegalStateException("Не удалось создать каталог Mihomo");
            MobileRuntime runtime = MobileRuntime.get(this);
            underlayPolicy.reset(physicalNetworkKey());
            Network[] underlying = runtime.selectedUnderlyingNetworks();
            if (underlying != null && underlying.length == 0) throw new IllegalStateException("Выбранный транспорт сейчас недоступен");
            MobileRuntime.EngineProfile profile = runtime.engineProfile();
            Log.i("OrcheRouteEngine", "profile selected proxy=" + profile.proxy() + " telemost=" + profile.telemost);
            boolean packetTunnel = profile.packetTunnel();
            String engineConfig = profile.config;
			if (profile.telemost) {
                String adapterState = TelemostClient.start(profile.freeTURNProfile, this::protectAndBind, () -> stopping);
                engineConfig = runtime.telemostEngineConfig(profile.freeTURNProfile, adapterState);
			}
			if (profile.freeTURN() && !packetTunnel) startFreeTURN(profile.freeTURNProfile);
            if (!packetTunnel) {
                requireOk(Mobilecore.engineInit(home.getAbsolutePath(), fd -> protectAndBind((int) fd)));
                Log.i("OrcheRouteEngine", "native engine initialized");
                requireOk(Mobilecore.engineLoadConfig(profile.proxy() ? engineConfig : DIRECT_TEST_CONFIG));
                Log.i("OrcheRouteEngine", "configuration loaded");
            }
            if (stopping) return;

            Builder builder = (packetTunnel ? packetTunnelBuilder(profile.freeTURNProfile) : new Builder())
                    .setSession("OrcheRoute")
                    .setBlocking(false)
                    .setConfigureIntent(contentIntent());
            String tunGateway = "172.19.0.1/30";
            if (!packetTunnel) {
                builder.setMtu(9000)
                        .addAddress("172.19.0.1", 30)
                        .addRoute("0.0.0.0", 0)
                        .addDnsServer("172.19.0.2");
                if (runtime.ipv6Enabled()) {
                    builder.addAddress("fd00:6f72:6368::1", 126).addRoute("::", 0);
                    tunGateway += ",fd00:6f72:6368::1/126";
                }
            }
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) builder.setMetered(false);
            descriptor = builder.establish();
            if (descriptor == null) throw new IllegalStateException("Android отклонил создание TUN");
            // There is no VPN NetworkAgent before establish(). Samsung and
            // some other Android builds return false when an underlying
            // network is assigned too early. In automatic mode Android's
            // default network tracking is already the desired behaviour.
            if (underlying != null && !setUnderlyingNetworks(underlying)) {
                throw new IllegalStateException("Android не применил выбранный транспорт");
            }
            ParcelFileDescriptor engineDescriptor = ParcelFileDescriptor.dup(descriptor.getFileDescriptor());
            int engineFd = engineDescriptor.detachFd();
            if (packetTunnel) startFreeTURNTunnel(profile.freeTURNProfile, engineFd);
            synchronized (tunnelLock) {
                if (stopping) {
                    if (packetTunnel) stopFreeTURN();
                    else ParcelFileDescriptor.adoptFd(engineFd).close();
                    return;
                }
                vpnInterface = descriptor;
                descriptor = null;
                if (!packetTunnel) requireOk(Mobilecore.engineStartTun(engineFd, "gvisor", tunGateway, "172.19.0.2"));
                packetTunnelActive = packetTunnel;
                telemostFailureReported.set(false);
                telemostActive = profile.telemost;
                connected = true;
                consecutiveWhitelistHealthFailures = 0;
                proxyConnectedAtElapsedMs = SystemClock.elapsedRealtime();
            }
            Log.i("OrcheRouteEngine", "TUN started");
            DiagnosticLogCollector.event(profile.telemost ? "Телемост: VPN-интерфейс запущен" : "VPN-интерфейс запущен");
            if (profile.proxy()) MobileRuntime.get(this).onProxyConnected(profile.nodeName, profile.nodeID);
            else MobileRuntime.get(this).onDirectTestConnected();
            notificationNode = profile.proxy() ? profile.nodeName : "DIRECT";
            startTrafficMonitor();
            startIdentityMonitor();
            NotificationManager manager = getSystemService(NotificationManager.class);
            manager.notify(NOTIFICATION_ID, notification(profile.proxy()
                    ? "VPN работает · " + profile.nodeName
                    : "VPN работает · DIRECT"));
        } catch (Throwable error) {
            Log.e("OrcheRouteEngine", "start failed", error);
            if (descriptor != null) {
                try { descriptor.close(); } catch (Exception ignored) { }
            }
            stopTunnel();
            MobileRuntime runtime = MobileRuntime.get(this);
            runtime.onEngineError(error.getMessage());
            showWaiting("Не удалось подключить выбранный сервер");
        } finally {
            starting = false;
        }
    }

    private static void requireOk(String result) throws Exception {
        JSONObject payload = new JSONObject(result);
        if (payload.optBoolean("ok", false)) return;
        JSONObject error = payload.optJSONObject("error");
        throw new IllegalStateException(error == null ? "Ошибка Mihomo" : error.optString("error", "Ошибка Mihomo"));
    }

	private void showWaiting(String text) {
		NotificationManager manager = getSystemService(NotificationManager.class);
		manager.notify(NOTIFICATION_ID, notification(text));
	}

    @Override
    public void onRevoke() {
        stopping = true;
        stopTunnel();
		stopFreeTURN();
        MobileRuntime.get(this).onDisabled();
        stopSelf();
        super.onRevoke();
    }

    @Override
    public void onDestroy() {
        try { if (underlayCallbackRegistered) underlayManager.unregisterNetworkCallback(underlayCallback); }
        catch (RuntimeException error) { Log.w("OrcheRouteFreeTURN", "underlay callback cleanup failed", error); }
        try { if (wakeReceiverRegistered) unregisterReceiver(wakeReceiver); }
        catch (RuntimeException error) { Log.w("OrcheRouteFreeTURN", "wake receiver cleanup failed", error); }
        // stopTunnel clears connected. Report unexpected destruction before
        // cleanup, without changing the user's saved manual start/stop intent.
        if (!stopping && (connected || starting)) {
            MobileRuntime.get(this).onTransportError("VPN-служба остановлена системой. Повторите подключение вручную.");
        }
        stopping = true;
        stopTunnel();
		stopFreeTURN();
        worker.shutdownNow();
        healthWorker.shutdownNow();
        trafficWorker.shutdownNow();
        identityWorker.shutdownNow();
        connected = false;
        stopForeground(true);
        super.onDestroy();
    }

    private void stopTunnel() {
        stopHealthMonitor();
        stopTrafficMonitor();
        stopIdentityMonitor();
        synchronized (tunnelLock) {
            closeVpnInterface();
			if (!packetTunnelActive) Mobilecore.engineStopTun();
			stopFreeTURN();
            TelemostClient.stop();
            telemostActive = false;
            setUnderlyingNetworks(null);
            connected = false;
            consecutiveWhitelistHealthFailures = 0;
            proxyConnectedAtElapsedMs = 0;
            notificationNode = "";
			packetTunnelActive = false;
			freeTurnRecoveryTriggered.set(false);
        }
    }

    private Builder packetTunnelBuilder(String encodedProfile) throws Exception {
        JSONObject params = new JSONObject(Freeturnbridge.tunnelParamsJSON(encodedProfile));
        Builder builder = new Builder().setMtu(params.optInt("mtu", 1280));
        addPrefixes(builder, params.optString("addresses"), false);
        addPrefixes(builder, params.optString("allowed_ips"), true);
        for (String dns : params.optString("dns").split(",")) {
            dns = dns.trim();
            if (!dns.isEmpty()) builder.addDnsServer(dns);
        }
        return builder;
    }

    private static void addPrefixes(Builder builder, String value, boolean route) {
        for (String item : value.split(",")) {
            item = item.trim();
            if (item.isEmpty()) continue;
            int separator = item.lastIndexOf('/');
            if (separator <= 0 || separator == item.length() - 1) {
                throw new IllegalArgumentException("Некорректный адрес туннеля: " + item);
            }
            String address = item.substring(0, separator);
            int prefix = Integer.parseInt(item.substring(separator + 1));
            if (route) builder.addRoute(address, prefix);
            else builder.addAddress(address, prefix);
        }
    }

	private void startFreeTURN(String encodedProfile) throws Exception {
		startFreeTURN(encodedProfile, 0);
	}

	private void startFreeTURNTunnel(String encodedProfile, int tunFD) throws Exception {
		startFreeTURN(encodedProfile, tunFD);
	}

	private void startFreeTURN(String encodedProfile, int tunFD) throws Exception {
		stopFreeTURN();
		File state = new File(getFilesDir(), "freeturn");
		if (!state.isDirectory() && !state.mkdirs()) throw new IllegalStateException("Не удалось создать каталог FreeTURN");
		Freeturnbridge.setStateDir(state.getAbsolutePath());
		Freeturnbridge.setProtect(fd -> protectAndBind((int) fd));
		Freeturnbridge.setEventSink(new EventSink() {
			@Override public void onCaptcha(String url) { MainActivity.showFreeTURNCaptcha(OrcheRouteVpnService.this, url); }
			@Override public void onLog(String level, String message, long unixMillis) {
				Log.println("error".equals(level) ? Log.ERROR : Log.INFO, "OrcheRouteFreeTURN", message);
			}
			@Override public void onState(String state, long streams, long total, String error) {
				Log.i("OrcheRouteFreeTURN", "state=" + state + " streams=" + streams + "/" + total + " error=" + error);
				reportFreeTURNState(state, streams, error);
			}
		});
		String config = Freeturnbridge.configFromOrcheRouteProfile(encodedProfile, "127.0.0.1:19000");
		String validation = Freeturnbridge.validateConfig(config);
		if (validation != null && !validation.isEmpty()) throw new IllegalStateException(validation);
		if (tunFD > 0) Freeturnbridge.startTunnel(config, tunFD);
		else Freeturnbridge.start(config);
		freeTURNActive = true;
		long deadline = SystemClock.elapsedRealtime() + TimeUnit.MINUTES.toMillis(3);
		long handshakeDeadline = 0;
		long nextTunnelLog = 0;
		while (!stopping && SystemClock.elapsedRealtime() < deadline) {
			JSONObject statePayload = new JSONObject(Freeturnbridge.stateJSON());
			String phase = statePayload.optString("state");
			if ("connected".equals(phase) && statePayload.optLong("streams") > 0) {
				if (tunFD <= 0) return;
				long now = SystemClock.elapsedRealtime();
				if (handshakeDeadline == 0) handshakeDeadline = now + TimeUnit.SECONDS.toMillis(45);
				JSONObject tunnel = new JSONObject(Freeturnbridge.tunnelStatsJSON());
				long handshakeAge = tunnel.optLong("handshake_age_sec", -1);
				if (now >= nextTunnelLog) {
					Log.i("OrcheRouteFreeTURN", "AWG handshake_age=" + handshakeAge
							+ " rx=" + tunnel.optLong("rx_bytes") + " tx=" + tunnel.optLong("tx_bytes"));
					nextTunnelLog = now + TimeUnit.SECONDS.toMillis(2);
				}
				if (handshakeAge >= 0) return;
				if (now >= handshakeDeadline) {
					throw new IllegalStateException("FreeTURN подключён, но AWG-сервер не отвечает. Проверьте сервер и UDP-порт.");
				}
				showWaiting("FreeTURN подключён · ожидаем AWG…");
				Thread.sleep(250);
				continue;
			}
			if ("error".equals(phase)) throw new IllegalStateException(statePayload.optString("error", "FreeTURN не подключился"));
			showWaiting("captcha".equals(phase) ? "Подтвердите проверку WorkSpace…" : "Подключаем FreeTURN…");
			Thread.sleep(250);
		}
		throw new IllegalStateException(stopping ? "Запуск FreeTURN отменён" : "FreeTURN не подключился за отведённое время");
	}

	private void stopFreeTURN() {
		try { Freeturnbridge.stop(); } catch (Throwable error) { Log.w("OrcheRouteFreeTURN", "stop failed", error); }
		try { Freeturnbridge.setEventSink(null); } catch (Throwable ignored) { }
		try { Freeturnbridge.setProtect(null); } catch (Throwable ignored) { }
		freeTURNActive = false;
		MainActivity.showFreeTURNCaptcha(this, "");
	}

    private void reportFreeTURNState(String state, long streams, String error) {
        if (!connected || stopping) return;
        if ("connected".equals(state) && streams > 0
                && freeTurnRecoveryTriggered.compareAndSet(true, false)) {
            MobileRuntime.get(this).onTransportRestored();
            showWaiting("VPN работает · " + notificationNode);
        }
        // Keep the TUN and manual selection, but do not describe a zero-stream
        // reconnect/CAPTCHA wait as working traffic. One surviving stream wins.
        if (FreeTurnFailurePolicy.shouldReportUnavailable(state, streams, connected, stopping)
                && freeTurnRecoveryTriggered.compareAndSet(false, true)) {
            MobileRuntime.get(this).onTransportError(error == null || error.isBlank()
                    ? "FreeTURN ожидает восстановление соединения" : error);
            showWaiting("FreeTURN: нет рабочих потоков · Перезапустить");
        }
    }

    /**
     * Keeps every Mihomo outbound socket outside the Android TUN and on the
     * physical network selected by the connectivity monitor. Protecting the
     * descriptor alone is insufficient while Wi-Fi is the system default: a
     * cellular qualification would otherwise produce Wi-Fi false positives.
     */
    private boolean protectAndBind(int fd) {
        if (!protect(fd)) return false;
        Network network = MobileRuntime.get(this).identityPhysicalNetwork();
        if (network == null) return false;
        try (ParcelFileDescriptor duplicate = ParcelFileDescriptor.fromFd(fd)) {
            network.bindSocket(duplicate.getFileDescriptor());
            return true;
        } catch (Exception error) {
            Log.w("OrcheRouteEngine", "Unable to bind outbound socket to selected physical network", error);
            return false;
        }
    }

    private void startTrafficMonitor() {
        stopTrafficMonitor();
        trafficMonitor = trafficWorker.scheduleWithFixedDelay(this::updateTrafficNotification, 1, 1, TimeUnit.SECONDS);
    }

    private void stopTrafficMonitor() {
        ScheduledFuture<?> monitor = trafficMonitor;
        trafficMonitor = null;
        if (monitor != null) monitor.cancel(false);
    }

    private void updateTrafficNotification() {
        if (!connected || stopping) return;
        if (telemostActive) {
            try {
                String transportState = TelemostClient.currentStatus();
                if ("failed".equals(transportState) || "stopped".equals(transportState)) {
                    if (telemostFailureReported.compareAndSet(false, true)) {
                        DiagnosticLogCollector.event("Телемост: канал остановился, state=" + transportState);
                        MobileRuntime.get(this).onTransportError("Связь с Телемостом потеряна. Повторите подключение.");
                        showWaiting("Связь с Телемостом потеряна");
                    }
                    return;
                }
            } catch (Exception ignored) { }
        }
        checkFreeTURNUnderlay(false);
        try {
            long download;
            long upload;
            if (packetTunnelActive) {
                JSONObject traffic = new JSONObject(Freeturnbridge.stateJSON());
                reportFreeTURNState(traffic.optString("state"), traffic.optLong("streams"), traffic.optString("error"));
                if (freeTurnRecoveryTriggered.get()) return;
                download = traffic.optLong("rx_rate");
                upload = traffic.optLong("tx_rate");
                DiagnosticLogCollector.traffic("FreeTURN", download, upload, traffic.optLong("rx_total"), traffic.optLong("tx_total"));
            } else {
                JSONObject payload = new JSONObject(Mobilecore.engineTraffic());
                if (!payload.optBoolean("ok")) return;
                JSONObject traffic = payload.getJSONObject("result");
                download = traffic.optLong("download_bps");
                upload = traffic.optLong("upload_bps");
                DiagnosticLogCollector.traffic(telemostActive ? "Телемост/Mihomo" : "Mihomo", download, upload,
                        traffic.optLong("download_total"), traffic.optLong("upload_total"));
            }
            String text = "↓ " + formatRate(download) + " · ↑ " + formatRate(upload);
            getSystemService(NotificationManager.class).notify(NOTIFICATION_ID, notification(text));
        } catch (Throwable ignored) { }
    }

    private static String formatRate(long bytes) {
        if (bytes < 1024) return bytes + " Б/с";
        if (bytes < 1024L * 1024L) return String.format(java.util.Locale.ROOT, "%.1f КБ/с", bytes / 1024.0);
        if (bytes < 1024L * 1024L * 1024L) return String.format(java.util.Locale.ROOT, "%.1f МБ/с", bytes / (1024.0 * 1024.0));
        return String.format(java.util.Locale.ROOT, "%.2f ГБ/с", bytes / (1024.0 * 1024.0 * 1024.0));
    }

    private void startIdentityMonitor() {
        stopIdentityMonitor();
        identityMonitor = identityWorker.scheduleWithFixedDelay(this::updateConnectionIdentities, 2, 30, TimeUnit.SECONDS);
    }

    private void stopIdentityMonitor() {
        ScheduledFuture<?> monitor = identityMonitor;
        identityMonitor = null;
        if (monitor != null) monitor.cancel(false);
    }

    private void updateConnectionIdentities() {
        if (!connected || stopping) return;
        MobileRuntime runtime = MobileRuntime.get(this);
        JSONObject direct = probeIdentity(runtime.identityPhysicalNetwork());
        if (direct != null) {
            try { runtime.updateConnectionIdentity("direct", direct); } catch (Throwable ignored) { }
        }
        JSONObject proxy = probeIdentity(null);
        if (proxy != null) {
            try { runtime.updateConnectionIdentity("proxy", proxy); } catch (Throwable ignored) { }
        }
    }

    private static JSONObject probeIdentity(Network network) {
        HttpURLConnection connection = null;
        try {
            URL url = new URL("https://www.cloudflare.com/cdn-cgi/trace");
            connection = (HttpURLConnection) (network == null ? url.openConnection() : network.openConnection(url));
            connection.setConnectTimeout(5000);
            connection.setReadTimeout(5000);
            connection.setUseCaches(false);
            connection.setInstanceFollowRedirects(false);
            connection.setRequestProperty("Cache-Control", "no-cache, no-store");
            connection.setRequestProperty("User-Agent", "OrcheRoute Android identity monitor");
            if (connection.getResponseCode() != HttpURLConnection.HTTP_OK) return null;
            StringBuilder trace = new StringBuilder();
            try (BufferedReader reader = new BufferedReader(new InputStreamReader(connection.getInputStream(), StandardCharsets.UTF_8))) {
                String line;
                while ((line = reader.readLine()) != null && trace.length() < 8192) trace.append(line).append('\n');
            }
            JSONObject envelope = new JSONObject(Mobilecore.parseConnectionIdentity(trace.toString()));
            return envelope.optBoolean("ok") ? envelope.optJSONObject("result") : null;
        } catch (Throwable error) {
            Log.d("OrcheRouteIdentity", (network == null ? "proxy" : "direct") + " identity unavailable", error);
            return null;
        } finally {
            if (connection != null) connection.disconnect();
        }
    }

    private void startHealthMonitor() {
        stopHealthMonitor();
        healthMonitor = healthWorker.scheduleWithFixedDelay(this::probeActiveProxy, 8, 15, TimeUnit.SECONDS);
    }

    private void stopHealthMonitor() {
        ScheduledFuture<?> monitor = healthMonitor;
        healthMonitor = null;
        if (monitor != null) monitor.cancel(false);
    }

    private void probeActiveProxy() {
        if (!connected || stopping) return;
        MobileRuntime runtime = MobileRuntime.get(this);
        if (!runtime.automaticFailoverEnabled()) {
            return;
        }
        HttpURLConnection connection = null;
        try {
			String networkMode = runtime.connectivityState();
			boolean restrictedNetwork = "allowlist".equals(networkMode);
			if (restrictedNetwork) {
				boolean changed = runtime.enterAllowlistMode();
				if (changed) return;
			}
			if ("normal".equals(networkMode) && runtime.leaveAllowlistMode()) {
				if (connected && !stopping) reload(this);
				return;
			}
			if (restrictedNetwork && SystemClock.elapsedRealtime() - proxyConnectedAtElapsedMs < 45_000) {
				Log.d("OrcheRouteHealth", "Trusting recently qualified whitelist node during startup grace period");
				return;
			}
			if (restrictedNetwork) {
				probeAllowlistProxy(runtime);
				return;
			}
			Throwable lastError = null;
			boolean healthy = false;
			for (String probeURL : runtime.proxyHealthURLs()) {
				if (probeURL == null || probeURL.isBlank()) continue;
				try {
					connection = (HttpURLConnection) new URL(probeURL).openConnection();
					connection.setConnectTimeout(3000);
					connection.setReadTimeout(3000);
					connection.setInstanceFollowRedirects(false);
					int status = connection.getResponseCode();
					if (status >= 200 && status < 400) {
						healthy = true;
						break;
					}
					lastError = new IllegalStateException(probeURL + " returned HTTP " + status);
				} catch (Throwable probeError) {
					lastError = probeError;
				} finally {
					if (connection != null) connection.disconnect();
					connection = null;
				}
			}
            if (healthy) {
				consecutiveWhitelistHealthFailures = 0;
				if ("select".equals(runtime.onProxyHealth(true)) && connected && !stopping) reload(this);
                return;
            }
			throw lastError == null ? new IllegalStateException("No health-check URL succeeded") : lastError;
        } catch (Throwable error) {
			String networkMode = runtime.connectivityState();
			Log.w("OrcheRouteHealth", "Proxy health failed in " + networkMode + ": " + error.getMessage());
			if ("offline".equals(networkMode)) {
				consecutiveWhitelistHealthFailures = 0;
				runtime.onUnderlyingOfflineDetected();
				return;
			}
			if ("allowlist".equals(networkMode)) {
				probeAllowlistProxy(runtime);
				return;
			}
			consecutiveWhitelistHealthFailures = 0;
			if ("select".equals(runtime.onProxyHealth(false)) && connected && !stopping) reload(this);
        } finally {
            if (connection != null) connection.disconnect();
        }
    }

	private void probeAllowlistProxy(MobileRuntime runtime) {
		try {
			if (runtime.verifyActiveProxyTransport()) {
				consecutiveWhitelistHealthFailures = 0;
				runtime.onProxyHealth(true);
				Log.i("OrcheRouteHealth", "Active whitelist proxy passed verified TLS check");
				return;
			}
		} catch (Throwable verificationError) {
			Log.w("OrcheRouteHealth", "Active whitelist proxy TLS check failed: " + verificationError.getMessage());
		}
		int failures = ++consecutiveWhitelistHealthFailures;
		if (failures < 3) {
			Log.w("OrcheRouteHealth", "Keeping whitelist node after inconclusive transport round " + failures + "/3");
			return;
		}
		consecutiveWhitelistHealthFailures = 0;
		runtime.onProxyHealth(false);
		runtime.onRestrictedNetworkDetected();
		try {
			String next = runtime.failoverWhitelistNode();
			if (!next.isEmpty() && connected && !stopping) reload(this);
		} catch (Throwable failoverError) {
			runtime.onEngineError(failoverError.getMessage());
		}
	}

    private void closeVpnInterface() {
        ParcelFileDescriptor descriptor = vpnInterface;
        vpnInterface = null;
        if (descriptor != null) {
            try { descriptor.close(); } catch (Exception ignored) { }
        }
    }

    @Override
    public IBinder onBind(Intent intent) {
        return super.onBind(intent);
    }

    private void createChannel() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return;
        NotificationChannel channel = new NotificationChannel(
                CHANNEL_ID,
                "OrcheRoute VPN",
                NotificationManager.IMPORTANCE_LOW
        );
        channel.setDescription("Состояние VPN OrcheRoute");
        getSystemService(NotificationManager.class).createNotificationChannel(channel);
    }

    private Notification notification(String text) {
        Notification.Builder builder = Build.VERSION.SDK_INT >= Build.VERSION_CODES.O
                ? new Notification.Builder(this, CHANNEL_ID)
                : new Notification.Builder(this);
        return builder
                .setSmallIcon(R.drawable.ic_notification)
                .setContentTitle(notificationNode.isEmpty() ? "OrcheRoute" : "OrcheRoute · " + notificationNode)
                .setContentText(text)
                .setContentIntent(contentIntent())
                .setCategory(Notification.CATEGORY_SERVICE)
                .setVisibility(Notification.VISIBILITY_PUBLIC)
                .setOnlyAlertOnce(true)
                .setShowWhen(false)
                .addAction(new Notification.Action.Builder(
                        android.R.drawable.ic_popup_sync,
                        "Перезапустить",
                        restartIntent()
                ).build())
                .addAction(new Notification.Action.Builder(
                        android.R.drawable.ic_menu_close_clear_cancel,
                        "Выключить",
                        stopIntent()
                ).build())
                .setOngoing(true)
                .build();
    }

    private PendingIntent contentIntent() {
        Intent launch = new Intent(this, MainActivity.class);
        int flags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) flags |= PendingIntent.FLAG_IMMUTABLE;
        return PendingIntent.getActivity(this, 0, launch, flags);
    }

    private PendingIntent stopIntent() {
        Intent stop = new Intent(this, OrcheRouteVpnService.class).setAction(ACTION_STOP);
        int flags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) flags |= PendingIntent.FLAG_IMMUTABLE;
        return PendingIntent.getService(this, 1, stop, flags);
    }

    private PendingIntent restartIntent() {
        // Reuse the same reload path as the application: restart only the
        // selected transport, without changing subscriptions or selection.
        Intent restart = new Intent(this, OrcheRouteVpnService.class).setAction(ACTION_RELOAD);
        int flags = PendingIntent.FLAG_UPDATE_CURRENT | PendingIntent.FLAG_IMMUTABLE;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            return PendingIntent.getForegroundService(this, 2, restart, flags);
        }
        return PendingIntent.getService(this, 2, restart, flags);
    }
}
