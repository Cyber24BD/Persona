package com.wails.app;

import android.Manifest;
import android.annotation.SuppressLint;
import android.content.BroadcastReceiver;
import android.content.ClipData;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.database.Cursor;
import android.graphics.Color;
import android.net.ConnectivityManager;
import android.net.Network;
import android.net.NetworkCapabilities;
import android.net.Uri;
import android.os.BatteryManager;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.os.PowerManager;
import android.os.StatFs;
import android.provider.OpenableColumns;
import android.speech.RecognitionListener;
import android.speech.RecognizerIntent;
import android.speech.SpeechRecognizer;
import android.util.Log;
import android.view.View;
import android.webkit.ConsoleMessage;
import android.webkit.PermissionRequest;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient;
import android.webkit.WebChromeClient.FileChooserParams;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceResponse;
import android.webkit.WebSettings;
import android.webkit.WebView;
import android.webkit.WebViewClient;

import androidx.activity.OnBackPressedCallback;
import androidx.annotation.NonNull;
import androidx.annotation.Nullable;
import androidx.appcompat.app.AppCompatActivity;
import androidx.core.content.ContextCompat;
import androidx.core.graphics.Insets;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.webkit.JavaScriptReplyProxy;
import androidx.webkit.ScriptHandler;
import androidx.webkit.WebMessageCompat;
import androidx.webkit.WebViewAssetLoader;
import androidx.webkit.WebViewCompat;
import androidx.webkit.WebViewFeature;

import org.json.JSONArray;
import org.json.JSONObject;

import java.io.ByteArrayInputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.RejectedExecutionException;
import java.util.concurrent.ThreadPoolExecutor;
import java.util.concurrent.TimeUnit;

/**
 * MainActivity hosts the WebView and manages the Wails application lifecycle.
 * It uses WebViewAssetLoader to serve assets from the Go library without
 * requiring a network server. The JS/native bridge is exposed through
 * WebViewCompat's WebMessageListener (scoped to the app origin) with a
 * document-start shim, instead of addJavascriptInterface.
 */
public class MainActivity extends AppCompatActivity {
    private static final String TAG = "WailsActivity";
    private static final boolean DEBUG = BuildConfig.DEBUG;
    private static final String WAILS_SCHEME = "https";
    private static final String WAILS_HOST = "wails.localhost";
    private static final String WAILS_ORIGIN = "https://wails.localhost";
    private static final String BRIDGE_OBJECT_NAME = "wailsNative";
    private static final int FILE_PICKER_REQUEST = 7001;
    private static final int WEBVIEW_FILE_CHOOSER_REQUEST = 7004;
    private static final int SPEECH_PERMISSION_REQUEST = 7005;
    private static final int AUDIO_CAPTURE_PERMISSION_REQUEST = 7006;

    // Android native speech recognition (Quick Capture voice input).
    private static final String VOICE_RESULT_EVENT = "android:VoiceResult";
    private static final int MAX_VOICE_TRANSCRIPT_CHARS = 10000;
    private static final int MAX_VOICE_ENVELOPE_CHARS = 4096;
    private static final int MAX_VOICE_ERROR_CHARS = 300;

    // Shared Android content / widget routing
    static final String EXTRA_PERSONA_ACTION = "persona_action";
    private static final String WIDGET_ACTION_EVENT = "android:WidgetAction";
    private static final String SHARE_RECEIVED_EVENT = "android:ShareReceived";
    private static final String PENDING_SHARE_FILE = "pending_share.json";
    private static final int MAX_SHARE_ITEMS = 20;
    private static final int MAX_SHARE_TEXT_CHARS = 50000;
    private static final int MAX_SHARE_TOTAL_CHARS = 200000;
    private static final int MAX_SHARE_SUBJECT_CHARS = 500;

    private static final int BRIDGE_CORE_THREADS = 2;
    private static final int BRIDGE_MAX_THREADS = 4;
    private static final int BRIDGE_QUEUE_CAPACITY = 256;
    private static final int MAX_BRIDGE_ID_CHARS = 128;
    private static final int MAX_LEGACY_PAYLOAD_CHARS = 1024 * 1024;
    private static final int MAX_RUNTIME_PAYLOAD_CHARS = 64 * 1024 * 1024;
    private static final int MAX_BRIDGE_ENVELOPE_CHARS =
            MAX_RUNTIME_PAYLOAD_CHARS + MAX_LEGACY_PAYLOAD_CHARS;

    private static final int MAX_WEBVIEW_PICK_COUNT = 32;
    private static final int MAX_PICKER_URIS = 32;
    private static final long MAX_PICKED_FILE_BYTES = 2L * 1024 * 1024 * 1024;
    private static final long MIN_FREE_CACHE_BYTES = 16L * 1024 * 1024;
    private static final long PICKER_CACHE_MAX_AGE_MS = 24L * 60 * 60 * 1000;
    private static final int MAX_PICKED_FILE_NAME_CHARS = 120;

    // Native copy of app UI preferences: keeps status/navigation bars and the
    // root background matched to Persona's own light/dark theme (not the phone's).
    private static final String NATIVE_PREFS = "persona_native";
    private static final String PREF_APP_DARK = "app_dark";
    private static final String PREF_WEB_CACHE_VERSION = "web_cache_version_code";

    private final Handler mainHandler = new Handler(Looper.getMainLooper());

    private WebView webView;
    private WailsBridge bridge;
    private boolean pageLoaded = false;
    private boolean pendingShareEvent = false;
    private String pendingWidgetAction = null;
    private boolean activityResumed = false;
    private final Object shareFileLock = new Object();
    // Battery: system-event receivers are registered only while the activity is
    // in the foreground (onStart) and torn down in onStop, so background battery/
    // network/screen broadcasts don't wake the app.
    private boolean systemReceiversRegistered = false;
    private WebViewAssetLoader assetLoader;
    private ScriptHandler bridgeScriptHandler;
    private ThreadPoolExecutor bridgeExecutor;

    // The Go-side dialog ID of the in-flight file picker (-1 when idle)
    private int pendingFilePickerCallbackID = -1;

    // In-flight callback for an HTML <input type="file"> chooser opened by the
    // WebView's WebChromeClient (null when idle).
    private ValueCallback<Uri[]> webViewFileChooserCallback;

    // Speech recognition state (always touched on the main thread).
    private SpeechRecognizer speechRecognizer;
    private boolean speechActive = false;
    private boolean pendingVoiceStart = false;
    private boolean activityDestroyed = false;

    // Pending WebView microphone permission request waiting for the app's
    // RECORD_AUDIO runtime permission decision.
    private PermissionRequest pendingAudioPermissionRequest;

    // System-event sources (battery/power, screen lock, network). Registered in
    // onStart, torn down in onStop. Each forwards a "system:*" event to JS via
    // the bridge.
    private BroadcastReceiver batteryReceiver;
    private BroadcastReceiver screenReceiver;
    private BroadcastReceiver powerSaveReceiver;
    private ConnectivityManager connectivityManager;
    private ConnectivityManager.NetworkCallback networkCallback;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);

        // Android 15+ enforces edge-to-edge for apps targeting API 35. Draw
        // behind the transparent system bars and pad the root container for the
        // status bar, navigation bar, display cutout and IME so the WebView
        // content (including the mobile bottom navigation) is never obscured.
        // Persona's app theme is independent of the phone's dark mode (default
        // light), so never let the system's night resources paint the status
        // bar area black: apply the saved app theme right away, and let the
        // frontend keep it in sync through the bridge.
        WindowCompat.setDecorFitsSystemWindows(getWindow(), false);
        getWindow().setStatusBarColor(Color.TRANSPARENT);
        getWindow().setNavigationBarColor(Color.TRANSPARENT);
        SharedPreferences prefs = getSharedPreferences(NATIVE_PREFS, MODE_PRIVATE);
        applyNativeTheme(prefs.getBoolean(PREF_APP_DARK, false));
        final View root = findViewById(R.id.main_container);
        ViewCompat.setOnApplyWindowInsetsListener(root, (v, windowInsets) -> {
            Insets bars = windowInsets.getInsets(
                    WindowInsetsCompat.Type.systemBars() | WindowInsetsCompat.Type.displayCutout());
            Insets ime = windowInsets.getInsets(WindowInsetsCompat.Type.ime());
            v.setPadding(bars.left, bars.top, bars.right, Math.max(bars.bottom, ime.bottom));
            return WindowInsetsCompat.CONSUMED;
        });
        ViewCompat.requestApplyInsets(root);

        bridgeExecutor = new ThreadPoolExecutor(
                BRIDGE_CORE_THREADS,
                BRIDGE_MAX_THREADS,
                30L,
                TimeUnit.SECONDS,
                new ArrayBlockingQueue<>(BRIDGE_QUEUE_CAPACITY),
                r -> {
                    Thread t = new Thread(r, "wails-bridge");
                    t.setDaemon(true);
                    return t;
                },
                new ThreadPoolExecutor.AbortPolicy());

        // Initialize the native Go library
        bridge = new WailsBridge(this);
        bridge.initialize();

        // Remove stale picker copies and legacy capture cache from previous runs.
        cleanupStalePickerCache();
        deleteRecursively(new File(getCacheDir(), "captures"));

        // Set up WebView
        setupWebView();
        clearWebCacheAfterUpdate();

        // Load the application
        loadApplication();

        // Cold-start share intents and widget actions are queued until the
        // WebView page (and its JS event listeners) has finished loading.
        handleIncomingIntent(getIntent());

        // Route system/hardware back through the shared UI first so open modals,
        // drawers, editors and detail views close instead of exiting the app.
        getOnBackPressedDispatcher().addCallback(this, new OnBackPressedCallback(true) {
            @Override
            public void handleOnBackPressed() {
                dispatchBackToUi();
            }
        });
    }

    /**
     * Apply Persona's app theme to the native system bars and root backdrop.
     * Called at startup with the saved preference and whenever the frontend
     * toggles light/dark, so the phone's own dark mode can never turn the
     * status bar area black while the app UI is light (or the reverse).
     */
    private void applyNativeTheme(boolean dark) {
        try {
            int bg = Color.parseColor(dark ? "#111214" : "#F6F5F1");
            WindowCompat.setDecorFitsSystemWindows(getWindow(), false);
            getWindow().setStatusBarColor(Color.TRANSPARENT);
            getWindow().setNavigationBarColor(Color.TRANSPARENT);
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                getWindow().setStatusBarContrastEnforced(false);
                getWindow().setNavigationBarContrastEnforced(false);
            }
            WindowCompat.getInsetsController(getWindow(), getWindow().getDecorView())
                    .setAppearanceLightStatusBars(!dark);
            WindowCompat.getInsetsController(getWindow(), getWindow().getDecorView())
                    .setAppearanceLightNavigationBars(!dark);
            View root = findViewById(R.id.main_container);
            if (root != null) root.setBackgroundColor(bg);
            getWindow().getDecorView().setBackgroundColor(bg);
            if (webView != null) webView.setBackgroundColor(bg);
        } catch (Exception e) {
            if (DEBUG) Log.w(TAG, "Failed to apply native theme");
        }
    }

    /**
     * After an APK update, drop the WebView HTTP cache once so remote covers,
     * favicons and embedded images are fetched fresh instead of showing the
     * previous version's cached pictures. Local app data/localStorage stays.
     */
    private void clearWebCacheAfterUpdate() {
        try {
            SharedPreferences prefs = getSharedPreferences(NATIVE_PREFS, MODE_PRIVATE);
            long previous = prefs.getLong(PREF_WEB_CACHE_VERSION, 0L);
            long current = BuildConfig.VERSION_CODE;
            if (previous != 0L && previous != current && webView != null) {
                webView.clearCache(true);
            }
            prefs.edit().putLong(PREF_WEB_CACHE_VERSION, current).apply();
        } catch (Exception e) {
            if (DEBUG) Log.w(TAG, "Cache cleanup skipped");
        }
    }

    private void dispatchBackToUi() {
        if (webView == null) {
            finish();
            return;
        }
        String script = "(function(){var e=new Event('persona:back',{cancelable:true});"
                + "return window.dispatchEvent(e)?'0':'1';})()";
        webView.evaluateJavascript(script, value -> {
            boolean handled = value != null && value.contains("1");
            if (handled) return;
            if (webView != null && webView.canGoBack()) {
                webView.goBack();
            } else {
                finish();
            }
        });
    }

    @Override
    protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        handleIncomingIntent(intent);
    }

    /**
     * Route Android share-sheet text and widget taps to the shared Svelte UI.
     * Share payloads are persisted to the Persona data dir so they survive a
     * cold start or a locked app; widget actions are queued until page load.
     */
    private void handleIncomingIntent(@Nullable Intent intent) {
        if (intent == null) {
            return;
        }
        String widgetAction = sanitizeWidgetAction(intent.getStringExtra(EXTRA_PERSONA_ACTION));
        if (!widgetAction.isEmpty()) {
            if (pageLoaded && activityResumed) {
                emitWidgetAction(widgetAction);
            } else {
                pendingWidgetAction = widgetAction;
            }
            intent.removeExtra(EXTRA_PERSONA_ACTION);
        }
        String action = intent.getAction();
        if (Intent.ACTION_SEND.equals(action) || Intent.ACTION_SEND_MULTIPLE.equals(action)) {
            String payload = buildSharePayload(intent);
            if (payload != null) {
                writePendingShare(payload);
                if (pageLoaded && activityResumed) {
                    emitShareReceived();
                } else {
                    pendingShareEvent = true;
                }
            }
            intent.removeExtra(Intent.EXTRA_TEXT);
        }
    }

    private static String sanitizeWidgetAction(@Nullable String raw) {
        if (raw == null) {
            return "";
        }
        String value = raw.trim();
        if ("quick_capture".equals(value) || "open_today".equals(value) || "open_habits".equals(value)) {
            return value;
        }
        return "";
    }

    private void emitWidgetAction(String action) {
        if (bridge == null || action == null || action.isEmpty()) {
            return;
        }
        try {
            JSONObject payload = new JSONObject();
            payload.put("action", action);
            bridge.emitEvent(WIDGET_ACTION_EVENT, payload.toString());
        } catch (Exception ignored) {
        }
    }

    private void emitShareReceived() {
        if (bridge != null) {
            bridge.emitEvent(SHARE_RECEIVED_EVENT, "{}");
        }
    }

    private void flushPendingIntentEvents() {
        if (!pageLoaded || !activityResumed) {
            return;
        }
        if (pendingShareEvent) {
            pendingShareEvent = false;
            emitShareReceived();
        }
        if (pendingWidgetAction != null) {
            String action = pendingWidgetAction;
            pendingWidgetAction = null;
            emitWidgetAction(action);
        }
    }

    @Nullable
    private String buildSharePayload(Intent intent) {
        String type = intent.getType();
        if (type != null && !type.isEmpty() && !type.startsWith("text/")) {
            return null;
        }
        List<String> texts = new ArrayList<>();
        int totalChars = 0;
        if (Intent.ACTION_SEND_MULTIPLE.equals(intent.getAction())) {
            ArrayList<CharSequence> list = null;
            try {
                list = intent.getCharSequenceArrayListExtra(Intent.EXTRA_TEXT);
            } catch (Exception ignored) {
            }
            if (list == null) {
                try {
                    ArrayList<String> raw = intent.getStringArrayListExtra(Intent.EXTRA_TEXT);
                    if (raw != null) {
                        list = new ArrayList<>();
                        for (String s : raw) {
                            list.add(s);
                        }
                    }
                } catch (Exception ignored) {
                }
            }
            if (list != null) {
                for (CharSequence item : list) {
                    if (texts.size() >= MAX_SHARE_ITEMS) {
                        break;
                    }
                    String cleaned = cleanSharedText(item);
                    if (cleaned.isEmpty()) {
                        continue;
                    }
                    totalChars += cleaned.length();
                    if (totalChars > MAX_SHARE_TOTAL_CHARS) {
                        break;
                    }
                    texts.add(cleaned);
                }
            }
        }
        if (texts.isEmpty()) {
            String cleaned = cleanSharedText(intent.getCharSequenceExtra(Intent.EXTRA_TEXT));
            if (!cleaned.isEmpty()) {
                texts.add(cleaned);
            }
        }
        if (texts.isEmpty()) {
            ClipData clip = intent.getClipData();
            if (clip != null) {
                int count = Math.min(clip.getItemCount(), MAX_SHARE_ITEMS);
                for (int i = 0; i < count; i++) {
                    ClipData.Item item = clip.getItemAt(i);
                    if (item == null) {
                        continue;
                    }
                    String cleaned = cleanSharedText(item.getText());
                    if (cleaned.isEmpty() && item.getUri() != null) {
                        cleaned = cleanSharedText(item.getUri().toString());
                    }
                    if (cleaned.isEmpty()) {
                        continue;
                    }
                    totalChars += cleaned.length();
                    if (totalChars > MAX_SHARE_TOTAL_CHARS) {
                        break;
                    }
                    texts.add(cleaned);
                }
            }
        }
        if (texts.isEmpty()) {
            return null;
        }
        String subject = "";
        CharSequence subjectExtra = intent.getCharSequenceExtra(Intent.EXTRA_SUBJECT);
        if (subjectExtra != null) {
            subject = cleanSharedText(subjectExtra);
            if (subject.length() > MAX_SHARE_SUBJECT_CHARS) {
                subject = subject.substring(0, MAX_SHARE_SUBJECT_CHARS);
            }
        }
        try {
            JSONObject payload = new JSONObject();
            JSONArray arr = new JSONArray();
            for (String text : texts) {
                arr.put(text);
            }
            payload.put("texts", arr);
            if (!subject.isEmpty()) {
                payload.put("subject", subject);
            }
            payload.put("receivedAt", System.currentTimeMillis());
            return payload.toString();
        } catch (Exception e) {
            return null;
        }
    }

    private static String cleanSharedText(@Nullable CharSequence raw) {
        if (raw == null) {
            return "";
        }
        String text = raw.toString().replace("\u0000", "");
        text = text.trim();
        if (text.length() > MAX_SHARE_TEXT_CHARS) {
            text = text.substring(0, MAX_SHARE_TEXT_CHARS) + "…";
        }
        return text;
    }

    /** Persist shared text for AppService.ConsumeSharedContent(). */
    private void writePendingShare(String json) {
        synchronized (shareFileLock) {
            try {
                File dir = new File(getFilesDir(), "Persona");
                if (!dir.exists() && !dir.mkdirs()) {
                    return;
                }
                File target = new File(dir, PENDING_SHARE_FILE);
                File temp = new File(dir, "pending_share.tmp");
                try (FileOutputStream out = new FileOutputStream(temp)) {
                    out.write(json.getBytes(StandardCharsets.UTF_8));
                    out.getFD().sync();
                }
                if (target.exists()) {
                    //noinspection ResultOfMethodCallIgnored
                    target.delete();
                }
                if (!temp.renameTo(target)) {
                    try (FileOutputStream out = new FileOutputStream(target)) {
                        out.write(json.getBytes(StandardCharsets.UTF_8));
                    }
                    //noinspection ResultOfMethodCallIgnored
                    temp.delete();
                }
            } catch (Exception e) {
                if (DEBUG) Log.w(TAG, "Could not queue shared content");
            }
        }
    }

    private void emitWidgetDataChanged() {
        if (bridge == null) {
            return;
        }
        try {
            for (String module : new String[]{"todos", "habits"}) {
                JSONObject payload = new JSONObject();
                payload.put("module", module);
                payload.put("action", "widget_sync");
                payload.put("ids", new JSONArray());
                bridge.emitEvent("persona:changed", payload.toString());
            }
        } catch (Exception ignored) {
        }
    }

    @SuppressLint("SetJavaScriptEnabled")
    private void setupWebView() {
        webView = findViewById(R.id.webview);
        bridge.setWebView(webView);

        // Configure WebView settings
        WebSettings settings = webView.getSettings();
        settings.setJavaScriptEnabled(true);
        settings.setDomStorageEnabled(true);
        settings.setDatabaseEnabled(false);
        settings.setAllowFileAccess(false);
        settings.setAllowContentAccess(false);
        settings.setAllowFileAccessFromFileURLs(false);
        settings.setAllowUniversalAccessFromFileURLs(false);
        settings.setJavaScriptCanOpenWindowsAutomatically(false);
        settings.setSupportMultipleWindows(false);
        settings.setGeolocationEnabled(false);
        settings.setMediaPlaybackRequiresUserGesture(false);
        settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            settings.setSafeBrowsingEnabled(true);
        }

        // Enable debugging in debug builds only
        if (DEBUG) {
            WebView.setWebContentsDebuggingEnabled(true);
        }

        // Set up asset loader for serving local assets
        assetLoader = new WebViewAssetLoader.Builder()
                .setDomain(WAILS_HOST)
                .addPathHandler("/", new WailsPathHandler(bridge))
                .build();

        // Set up WebView client to intercept requests and constrain navigation
        webView.setWebViewClient(new WebViewClient() {
            @Nullable
            @Override
            public WebResourceResponse shouldInterceptRequest(WebView view, WebResourceRequest request) {
                if (request == null || request.getUrl() == null) {
                    return super.shouldInterceptRequest(view, request);
                }
                Uri url = request.getUrl();
                if (!isWailsRequestUri(url)) {
                    return super.shouldInterceptRequest(view, request);
                }
                if (!isSameOriginRequest(request)) {
                    return forbiddenResponse();
                }

                // For wails API calls (runtime, capabilities, etc.) pass the
                // full URL including the query string, because
                // WebViewAssetLoader.PathHandler strips query params.
                String path = url.getPath();
                if (path != null && path.startsWith("/wails/")) {
                    String fullPath = path;
                    String query = url.getQuery();
                    if (query != null && !query.isEmpty()) {
                        fullPath = path + "?" + query;
                    }
                    byte[] data = bridge.serveAsset(fullPath, request.getMethod(), "{}");
                    if (data != null && data.length > 0) {
                        InputStream inputStream = new ByteArrayInputStream(data);
                        Map<String, String> headers = new HashMap<>();
                        headers.put("Cache-Control", "no-store");
                        headers.put("X-Content-Type-Options", "nosniff");

                        int status = 200;
                        String reason = "OK";
                        if (data.length > 12) {
                            String prefix = new String(data, 0, Math.min(data.length, 32),
                                    StandardCharsets.UTF_8);
                            if (prefix.contains("\"ok\":false")) {
                                status = 500;
                                reason = "Internal Error";
                            }
                        }
                        return new WebResourceResponse(
                                "application/json",
                                "UTF-8",
                                status,
                                reason,
                                headers,
                                inputStream
                        );
                    }
                    return new WebResourceResponse(
                            "application/json",
                            "UTF-8",
                            500,
                            "Internal Error",
                            noStoreHeaders(),
                            new ByteArrayInputStream("{}".getBytes(StandardCharsets.UTF_8))
                    );
                }

                // For regular assets, use the asset loader
                return assetLoader.shouldInterceptRequest(url);
            }

            @Override
            public boolean shouldOverrideUrlLoading(WebView view, WebResourceRequest request) {
                if (request == null || request.getUrl() == null) {
                    return true;
                }
                return handleNavigation(request.getUrl(), request.isForMainFrame());
            }

            @SuppressWarnings("deprecation")
            @Override
            public boolean shouldOverrideUrlLoading(WebView view, String url) {
                if (url == null) {
                    return true;
                }
                return handleNavigation(Uri.parse(url), true);
            }

            @Override
            public void onPageFinished(WebView view, String url) {
                super.onPageFinished(view, url);
                if (url == null || !isWailsAppPageUri(Uri.parse(url))) {
                    return;
                }
                if (DEBUG) Log.d(TAG, "Page loaded");
                bridge.onPageFinished(url);
                // Now that JS listeners are mounted, push a snapshot of the
                // current battery / network / theme so the UI starts populated.
                emitSystemSnapshot();
                pageLoaded = true;
                flushPendingIntentEvents();
            }
        });

        // A WebChromeClient is required for HTML <input type="file"> elements to
        // work; without onShowFileChooser the WebView silently ignores clicks on
        // file inputs.
        webView.setWebChromeClient(new WebChromeClient() {
            @Override
            public boolean onConsoleMessage(ConsoleMessage msg) {
                if (DEBUG) {
                    // Never log message content: it may include user data or tokens.
                    Log.d(TAG, "[WebView] " + msg.messageLevel()
                            + " (" + msg.sourceId() + ":" + msg.lineNumber() + ")");
                }
                return true;
            }

            @Override
            public boolean onShowFileChooser(WebView view,
                                             ValueCallback<Uri[]> filePathCallback,
                                             FileChooserParams fileChooserParams) {
                // Cancel any previous, still-pending chooser before starting a new one.
                if (webViewFileChooserCallback != null) {
                    webViewFileChooserCallback.onReceiveValue(null);
                }
                webViewFileChooserCallback = filePathCallback;

                if (fileChooserParams == null) {
                    webViewFileChooserCallback = null;
                    filePathCallback.onReceiveValue(null);
                    return false;
                }
                Intent intent = fileChooserParams.createIntent();
                try {
                    startActivityForResult(intent, WEBVIEW_FILE_CHOOSER_REQUEST);
                } catch (Exception e) {
                    webViewFileChooserCallback = null;
                    filePathCallback.onReceiveValue(null);
                    return false;
                }
                return true;
            }

            @Override
            public void onPermissionRequest(final PermissionRequest request) {
                if (request == null) {
                    return;
                }
                mainHandler.post(() -> handleWebPermissionRequest(request));
            }
        });

        installSecureBridge();
    }

    /**
     * Grant WebView microphone capture only to the bundled app origin. Other
     * origins and all non-audio resources (camera, etc.) are denied. The app's
     * own RECORD_AUDIO runtime permission must be granted first.
     */
    private void handleWebPermissionRequest(@Nullable PermissionRequest request) {
        if (request == null) {
            return;
        }
        if (activityDestroyed || isFinishing() || isDestroyed()) {
            try { request.deny(); } catch (Exception ignored) { }
            return;
        }
        Uri origin = request.getOrigin();
        if (origin == null || !isWailsOriginUri(origin)) {
            try { request.deny(); } catch (Exception ignored) { }
            return;
        }
        String[] resources = request.getResources();
        boolean wantsAudio = false;
        if (resources != null) {
            for (String resource : resources) {
                if (PermissionRequest.RESOURCE_AUDIO_CAPTURE.equals(resource)) {
                    wantsAudio = true;
                    break;
                }
            }
        }
        if (!wantsAudio) {
            try { request.deny(); } catch (Exception ignored) { }
            return;
        }
        if (ContextCompat.checkSelfPermission(this, Manifest.permission.RECORD_AUDIO)
                == PackageManager.PERMISSION_GRANTED) {
            try {
                request.grant(new String[]{PermissionRequest.RESOURCE_AUDIO_CAPTURE});
            } catch (Exception ignored) {
                try { request.deny(); } catch (Exception ignored2) { }
            }
            return;
        }
        if (pendingAudioPermissionRequest != null) {
            try { pendingAudioPermissionRequest.deny(); } catch (Exception ignored) { }
        }
        pendingAudioPermissionRequest = request;
        try {
            requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, AUDIO_CAPTURE_PERMISSION_REQUEST);
        } catch (Exception e) {
            pendingAudioPermissionRequest = null;
            try { request.deny(); } catch (Exception ignored) { }
        }
    }

    /**
     * Install the JS bridge transit only when the WebView supports both
     * WebMessageListener and document-start scripts. If either is unsupported
     * the bridge stays unavailable; there is deliberately no addJavascriptInterface
     * fallback.
     */
    private void installSecureBridge() {
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)
                || !WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) {
            Log.e(TAG, "Secure WebView bridge unsupported by this WebView; native bridge disabled");
            return;
        }
        final Set<String> allowedOrigins = Collections.singleton(WAILS_ORIGIN);
        try {
            bridgeScriptHandler = WebViewCompat.addDocumentStartJavaScript(
                    webView, buildBridgeShimScript(), allowedOrigins);
            WebViewCompat.addWebMessageListener(
                    webView,
                    BRIDGE_OBJECT_NAME,
                    allowedOrigins,
                    new WebViewCompat.WebMessageListener() {
                        @Override
                        public void onPostMessage(WebView view,
                                                  WebMessageCompat message,
                                                  Uri sourceOrigin,
                                                  boolean isMainFrame,
                                                  JavaScriptReplyProxy replyProxy) {
                            handleBridgeMessage(view, message, sourceOrigin, isMainFrame, replyProxy);
                        }
                    });
        } catch (Exception e) {
            bridgeScriptHandler = null;
            Log.e(TAG, "Failed to install secure WebView bridge: " + e.getClass().getSimpleName());
        }
    }

    private void handleBridgeMessage(WebView view,
                                     WebMessageCompat message,
                                     Uri sourceOrigin,
                                     boolean isMainFrame,
                                     JavaScriptReplyProxy replyProxy) {
        if (view != webView || !isMainFrame || !isWailsOriginUri(sourceOrigin)) {
            return;
        }
        if (message == null || message.getType() != WebMessageCompat.TYPE_STRING) {
            return;
        }
        final String raw = message.getData();
        if (raw == null || raw.isEmpty() || raw.length() > MAX_BRIDGE_ENVELOPE_CHARS) {
            return;
        }

        String parsedType;
        String parsedId = "";
        String parsedPayload;
        try {
            JSONObject envelope = new JSONObject(raw);
            parsedType = envelope.optString("type", "");
            if ("personaVoice".equals(parsedType)) {
                if (raw.length() > MAX_VOICE_ENVELOPE_CHARS) {
                    return;
                }
                String action = envelope.optString("action", "");
                if (!"start".equals(action) && !"cancel".equals(action)) {
                    return;
                }
                parsedPayload = action;
            } else if ("personaTheme".equals(parsedType)) {
                if (raw.length() > 128) {
                    return;
                }
                parsedPayload = envelope.optBoolean("dark", false) ? "dark" : "light";
            } else if ("runtime".equals(parsedType)) {
                parsedId = envelope.optString("id", "");
                parsedPayload = envelope.optString("payload", "");
                if (parsedId.isEmpty() || parsedId.length() > MAX_BRIDGE_ID_CHARS) {
                    return;
                }
                if (parsedPayload.length() > MAX_RUNTIME_PAYLOAD_CHARS) {
                    postReply(replyProxy, parsedId, null, "request too large");
                    return;
                }
            } else if ("message".equals(parsedType)) {
                parsedPayload = envelope.optString("payload", "");
                if (parsedPayload.isEmpty() || parsedPayload.length() > MAX_LEGACY_PAYLOAD_CHARS) {
                    return;
                }
            } else {
                return;
            }
        } catch (Exception e) {
            if (DEBUG) Log.w(TAG, "Rejected malformed bridge message");
            return;
        }

        final String type = parsedType;
        final String id = parsedId;
        final String payload = parsedPayload;
        final JavaScriptReplyProxy reply = replyProxy;
        if ("personaVoice".equals(type)) {
            mainHandler.post(() -> handleVoiceAction(payload));
            return;
        }
        if ("personaTheme".equals(type)) {
            final boolean dark = "dark".equals(payload);
            mainHandler.post(() -> {
                getSharedPreferences(NATIVE_PREFS, MODE_PRIVATE)
                        .edit()
                        .putBoolean(PREF_APP_DARK, dark)
                        .apply();
                applyNativeTheme(dark);
            });
            return;
        }
        if (bridgeExecutor == null || bridgeExecutor.isShutdown()) {
            if ("runtime".equals(type)) {
                postReply(reply, id, null, "native bridge unavailable");
            }
            return;
        }
        try {
            bridgeExecutor.execute(() -> {
                if ("runtime".equals(type)) {
                    try {
                        String response = bridge.handleRuntimeCall(payload);
                        postReply(reply, id, response, null);
                    } catch (Exception e) {
                        postReply(reply, id, null, "native error");
                    }
                } else {
                    try {
                        bridge.handleMessage(payload);
                    } catch (Exception ignored) {
                    }
                }
            });
        } catch (RejectedExecutionException e) {
            if ("runtime".equals(type)) {
                postReply(reply, id, null, "native bridge busy");
            }
        }
    }

    private void postReply(@Nullable JavaScriptReplyProxy reply,
                           @NonNull String id,
                           @Nullable String response,
                           @Nullable String error) {
        if (reply == null) {
            return;
        }
        try {
            JSONObject msg = new JSONObject();
            msg.put("type", "callback");
            msg.put("id", id);
            if (error != null) {
                msg.put("response", JSONObject.NULL);
                msg.put("error", error);
            } else {
                msg.put("response", response != null ? response : "{}");
                msg.put("error", JSONObject.NULL);
            }
            final String serialized = msg.toString();
            mainHandler.post(() -> {
                try {
                    reply.postMessage(serialized);
                } catch (Exception ignored) {
                }
            });
        } catch (Exception ignored) {
        }
    }

    /**
     * Document-start shim defining window.wails before application scripts run.
     * It forwards messages through the origin-scoped window.wailsNative object
     * injected by WebViewCompat.addWebMessageListener.
     */
    private static String buildBridgeShimScript() {
        final String debug = BuildConfig.DEBUG ? "true" : "false";
        return String.join("\n",
                "(function () {",
                "  'use strict';",
                "  if (window.__personaWailsShimInstalled) { return; }",
                "  window.__personaWailsShimInstalled = true;",
                "  var DEBUG = " + debug + ";",
                "  var attachedTo = null;",
                "  var queued = [];",
                "  function attachListener() {",
                "    var nativeObj = window.wailsNative;",
                "    if (!nativeObj) { return null; }",
                "    if (attachedTo !== nativeObj) {",
                "      try {",
                "        nativeObj.onmessage = function (event) {",
                "          var data = event && event.data;",
                "          var msg;",
                "          try { msg = typeof data === 'string' ? JSON.parse(data) : data; } catch (e) { return; }",
                "          if (!msg || typeof msg !== 'object' || msg.type !== 'callback') { return; }",
                "          var cb = window._wailsAndroidCallback;",
                "          if (typeof cb !== 'function') { return; }",
                "          var id = typeof msg.id === 'string' ? msg.id : '';",
                "          var response = typeof msg.response === 'string' ? msg.response : null;",
                "          var error = typeof msg.error === 'string' ? msg.error : null;",
                "          try { cb(id, response, error); } catch (e) { if (DEBUG) { console.error('wails callback failed'); } }",
                "        };",
                "        attachedTo = nativeObj;",
                "      } catch (e) { return null; }",
                "    }",
                "    if (queued.length > 0) {",
                "      var pending = queued;",
                "      queued = [];",
                "      for (var i = 0; i < pending.length; i++) {",
                "        try { nativeObj.postMessage(pending[i]); } catch (e) { }",
                "      }",
                "    }",
                "    return nativeObj;",
                "  }",
                "  attachListener();",
                "  if (document.readyState === 'loading') {",
                "    document.addEventListener('DOMContentLoaded', attachListener, { once: true });",
                "  }",
                "  window.addEventListener('load', attachListener, { once: true });",
                "  function post(payload) {",
                "    var nativeObj = attachListener() || window.wailsNative;",
                "    var text;",
                "    try { text = JSON.stringify(payload); } catch (e) { return false; }",
                "    if (!nativeObj || typeof nativeObj.postMessage !== 'function') {",
                "      if (queued.length < 256) { queued.push(text); return true; }",
                "      return false;",
                "    }",
                "    try { nativeObj.postMessage(text); return true; } catch (e) { return false; }",
                "  }",
                "  window.wails = {",
                "    invoke: function (message) {",
                "      var text = typeof message === 'string' ? message : JSON.stringify(message);",
                "      post({ type: 'message', payload: String(text) });",
                "      return '{}';",
                "    },",
                "    invokeAsync: function (callbackId, payload) {",
                "      var id = String(callbackId);",
                "      var text = typeof payload === 'string' ? payload : JSON.stringify(payload);",
                "      var sent = post({ type: 'runtime', id: id, payload: String(text) });",
                "      if (!sent) {",
                "        setTimeout(function () {",
                "          if (typeof window._wailsAndroidCallback === 'function') {",
                "            window._wailsAndroidCallback(id, null, 'native bridge unavailable');",
                "          }",
                "        }, 0);",
                "      }",
                "    },",
                "    log: function (level, message) {",
                "      if (DEBUG && window.console && typeof window.console.log === 'function') {",
                "        window.console.log('[wails]', message);",
                "      }",
                "    },",
                "    platform: function () { return 'android'; },",
                "    isDebug: function () { return DEBUG; }",
                "  };",
                "  window.personaVoice = {",
                "    supported: true,",
                "    start: function () { post({ type: 'personaVoice', action: 'start' }); },",
                "    cancel: function () { post({ type: 'personaVoice', action: 'cancel' }); }",
                "  };",
                "  window.personaTheme = {",
                "    set: function (isDark) { post({ type: 'personaTheme', dark: !!isDark }); }",
                "  };",
                "})();");
    }

    // ---- Android native speech recognition --------------------------------

    private void handleVoiceAction(String action) {
        if ("cancel".equals(action)) {
            pendingVoiceStart = false;
            cancelSpeech(true);
            return;
        }
        if (!"start".equals(action)) {
            return;
        }
        if (activityDestroyed || isFinishing() || isDestroyed()) {
            emitVoiceEvent("error", "", "The app is closing");
            return;
        }
        if (speechActive || pendingVoiceStart) {
            emitVoiceEvent("error", "", "Voice recognition is already listening");
            return;
        }
        if (!SpeechRecognizer.isRecognitionAvailable(this)) {
            emitVoiceEvent("error", "", "Speech recognition is not available on this device");
            return;
        }
        if (ContextCompat.checkSelfPermission(this, Manifest.permission.RECORD_AUDIO)
                != PackageManager.PERMISSION_GRANTED) {
            pendingVoiceStart = true;
            try {
                requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO}, SPEECH_PERMISSION_REQUEST);
            } catch (Exception e) {
                pendingVoiceStart = false;
                emitVoiceEvent("error", "", "Microphone permission is required for voice input");
            }
            return;
        }
        startSpeechRecognizer();
    }

    private void startSpeechRecognizer() {
        if (activityDestroyed || isFinishing() || isDestroyed()) {
            emitVoiceEvent("error", "", "The app is closing");
            return;
        }
        cleanupSpeechRecognizer();
        if (!SpeechRecognizer.isRecognitionAvailable(this)) {
            emitVoiceEvent("error", "", "Speech recognition is not available on this device");
            return;
        }
        final SpeechRecognizer recognizer;
        try {
            recognizer = SpeechRecognizer.createSpeechRecognizer(this);
        } catch (Exception e) {
            emitVoiceEvent("error", "", "Could not start speech recognition");
            return;
        }
        if (recognizer == null) {
            emitVoiceEvent("error", "", "Could not start speech recognition");
            return;
        }
        speechRecognizer = recognizer;
        speechActive = true;
        recognizer.setRecognitionListener(new RecognitionListener() {
            private boolean isCurrent() {
                return speechActive && speechRecognizer == recognizer && !activityDestroyed;
            }

            @Override public void onReadyForSpeech(Bundle params) { }
            @Override public void onBeginningOfSpeech() { }
            @Override public void onRmsChanged(float rmsdB) { }
            @Override public void onBufferReceived(byte[] buffer) { }
            @Override public void onEndOfSpeech() { }

            @Override public void onError(int error) {
                if (!isCurrent()) return;
                finishSpeechError(speechErrorMessage(error));
            }

            @Override public void onResults(Bundle results) {
                if (!isCurrent()) return;
                String transcript = firstSpeechResult(results);
                if (transcript.isEmpty()) {
                    finishSpeechError("No speech was recognized. Try again.");
                    return;
                }
                cleanupSpeechRecognizer();
                // Never log transcript content.
                emitVoiceEvent("result", transcript, "");
                emitVoiceEvent("end", transcript, "");
            }

            @Override public void onPartialResults(Bundle partialResults) {
                if (!isCurrent()) return;
                String transcript = firstSpeechResult(partialResults);
                if (!transcript.isEmpty()) {
                    emitVoiceEvent("partial", transcript, "");
                }
            }

            @Override public void onEvent(int eventType, Bundle params) { }
        });

        Intent intent = new Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH);
        intent.putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM);
        String language = Locale.getDefault().toLanguageTag();
        if (language != null && !language.isEmpty()) {
            intent.putExtra(RecognizerIntent.EXTRA_LANGUAGE, language);
        }
        intent.putExtra(RecognizerIntent.EXTRA_MAX_RESULTS, 3);
        intent.putExtra(RecognizerIntent.EXTRA_PARTIAL_RESULTS, true);
        intent.putExtra(RecognizerIntent.EXTRA_CALLING_PACKAGE, getPackageName());
        try {
            recognizer.startListening(intent);
        } catch (Exception e) {
            finishSpeechError("Could not start speech recognition");
        }
    }

    private void finishSpeechError(String message) {
        cleanupSpeechRecognizer();
        emitVoiceEvent("error", "", message);
        emitVoiceEvent("end", "", "");
    }

    private void cleanupSpeechRecognizer() {
        speechActive = false;
        SpeechRecognizer recognizer = speechRecognizer;
        speechRecognizer = null;
        if (recognizer != null) {
            try { recognizer.cancel(); } catch (Exception ignored) { }
            try { recognizer.destroy(); } catch (Exception ignored) { }
        }
    }

    private void cancelSpeech(boolean emitEnd) {
        boolean hadSession = speechActive || speechRecognizer != null;
        cleanupSpeechRecognizer();
        if (hadSession && emitEnd) {
            emitVoiceEvent("end", "", "");
        }
    }

    private void emitVoiceEvent(String status, String transcript, String error) {
        if (bridge == null || activityDestroyed) {
            return;
        }
        try {
            JSONObject payload = new JSONObject();
            payload.put("status", status);
            payload.put("transcript", sanitizeVoiceTranscript(transcript));
            payload.put("error", clampVoiceError(error));
            bridge.emitEvent(VOICE_RESULT_EVENT, payload.toString());
        } catch (Exception ignored) {
        }
    }

    private static String sanitizeVoiceTranscript(@Nullable String raw) {
        if (raw == null) {
            return "";
        }
        String text = raw.replace("\u0000", "").trim();
        if (text.length() > MAX_VOICE_TRANSCRIPT_CHARS) {
            text = text.substring(0, MAX_VOICE_TRANSCRIPT_CHARS);
        }
        return text;
    }

    private static String clampVoiceError(@Nullable String raw) {
        if (raw == null) {
            return "";
        }
        String text = raw.replace("\u0000", "").trim();
        if (text.length() > MAX_VOICE_ERROR_CHARS) {
            text = text.substring(0, MAX_VOICE_ERROR_CHARS);
        }
        return text;
    }

    private static String firstSpeechResult(@Nullable Bundle results) {
        if (results == null) {
            return "";
        }
        ArrayList<String> list = results.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION);
        if (list == null) {
            return "";
        }
        for (String item : list) {
            if (item != null && !item.trim().isEmpty()) {
                return sanitizeVoiceTranscript(item);
            }
        }
        return "";
    }

    private static String speechErrorMessage(int error) {
        switch (error) {
            case SpeechRecognizer.ERROR_AUDIO:
                return "Microphone audio error. Check the microphone and try again.";
            case SpeechRecognizer.ERROR_INSUFFICIENT_PERMISSIONS:
                return "Microphone permission is required for voice input.";
            case SpeechRecognizer.ERROR_NETWORK:
            case SpeechRecognizer.ERROR_NETWORK_TIMEOUT:
                return "Speech recognition needs a network connection on this device.";
            case SpeechRecognizer.ERROR_NO_MATCH:
                return "No speech was recognized. Try again.";
            case SpeechRecognizer.ERROR_RECOGNIZER_BUSY:
                return "Speech recognition is busy. Try again in a moment.";
            case SpeechRecognizer.ERROR_SERVER:
                return "The speech recognition service returned an error.";
            case SpeechRecognizer.ERROR_SERVER_DISCONNECTED:
                return "The speech recognition service disconnected. Try again.";
            case SpeechRecognizer.ERROR_SPEECH_TIMEOUT:
                return "No speech was detected. Try again.";
            case SpeechRecognizer.ERROR_TOO_MANY_REQUESTS:
                return "Too many speech requests. Wait a moment and try again.";
            case SpeechRecognizer.ERROR_LANGUAGE_NOT_SUPPORTED:
                return "The device speech service does not support this language.";
            case SpeechRecognizer.ERROR_LANGUAGE_UNAVAILABLE:
                return "The device speech language is unavailable.";
            case SpeechRecognizer.ERROR_CLIENT:
            default:
                return "Speech recognition stopped. Try again.";
        }
    }

    private void loadApplication() {
        String url = WAILS_SCHEME + "://" + WAILS_HOST + "/";
        if (DEBUG) Log.d(TAG, "Loading application");
        webView.loadUrl(url);
    }

    private void handleExternalUrl(String rawUrl) {
        if (!ExternalLinks.openHttpUrl(this, rawUrl)) {
            if (DEBUG) Log.w(TAG, "Blocked or unopenable external URL");
        }
    }

    /**
     * Main-frame navigations stay in the WebView only for the bundled app; other
     * http(s) URLs are handed to the system browser and all other schemes are
     * blocked. Subframes may load https embeds, sandboxed PDF data URLs, and
     * about:blank; everything else is rejected.
     */
    private boolean handleNavigation(@Nullable Uri uri, boolean isMainFrame) {
        if (uri == null) {
            return true;
        }
        String scheme = uri.getScheme();
        scheme = scheme == null ? "" : scheme.toLowerCase(Locale.ROOT);
        if (!isMainFrame) {
            if ("https".equals(scheme)) {
                String host = uri.getHost();
                if (host == null || host.isEmpty()) {
                    return true;
                }
                return WAILS_HOST.equalsIgnoreCase(host);
            }
            if ("about".equals(scheme)) {
                return !"blank".equalsIgnoreCase(uri.getSchemeSpecificPart());
            }
            if ("data".equals(scheme)) {
                String lower = uri.toString().toLowerCase(Locale.ROOT);
                return !lower.startsWith("data:application/pdf");
            }
            return true;
        }

        if (isWailsAppPageUri(uri)) {
            return false;
        }
        if (isWailsRequestUri(uri)) {
            return true;
        }
        if ("http".equals(scheme) || "https".equals(scheme)) {
            handleExternalUrl(uri.toString());
            return true;
        }
        return true;
    }

    private static boolean isWailsOriginUri(@Nullable Uri uri) {
        if (uri == null) {
            return false;
        }
        String scheme = uri.getScheme();
        if (scheme == null || !WAILS_SCHEME.equalsIgnoreCase(scheme)) {
            return false;
        }
        String host = uri.getHost();
        if (host == null || !WAILS_HOST.equalsIgnoreCase(host)) {
            return false;
        }
        int port = uri.getPort();
        if (port != -1 && port != 443) {
            return false;
        }
        if (uri.getUserInfo() != null) {
            return false;
        }
        String path = uri.getPath();
        return path == null || path.isEmpty() || "/".equals(path);
    }

    private static boolean isWailsRequestUri(@Nullable Uri uri) {
        if (uri == null) {
            return false;
        }
        String scheme = uri.getScheme();
        if (scheme == null || !WAILS_SCHEME.equalsIgnoreCase(scheme)) {
            return false;
        }
        String host = uri.getHost();
        if (host == null || !WAILS_HOST.equalsIgnoreCase(host)) {
            return false;
        }
        int port = uri.getPort();
        if (port != -1 && port != 443) {
            return false;
        }
        return uri.getUserInfo() == null;
    }

    private static boolean isWailsAppPageUri(@Nullable Uri uri) {
        if (!isWailsRequestUri(uri)) {
            return false;
        }
        String path = uri.getPath();
        return path == null || path.isEmpty() || "/".equals(path) || "/index.html".equals(path);
    }

    private static boolean isWailsReferer(String referer) {
        try {
            Uri uri = Uri.parse(referer);
            return isWailsRequestUri(uri);
        } catch (Exception e) {
            return false;
        }
    }

    private static boolean isSameOriginRequest(WebResourceRequest request) {
        if (!isWailsRequestUri(request.getUrl())) {
            return false;
        }
        Map<String, String> headers = request.getRequestHeaders();
        if (headers == null) {
            return true;
        }
        String origin = headerIgnoreCase(headers, "Origin");
        if (origin != null && !origin.isEmpty()) {
            if (!isWailsOriginUri(Uri.parse(origin))) {
                return false;
            }
        }
        String site = headerIgnoreCase(headers, "Sec-Fetch-Site");
        if (site != null && !site.isEmpty()) {
            String s = site.toLowerCase(Locale.ROOT);
            if (!"same-origin".equals(s) && !"none".equals(s)) {
                return false;
            }
        }
        String referer = headerIgnoreCase(headers, "Referer");
        if (referer != null && !referer.isEmpty() && !isWailsReferer(referer)) {
            return false;
        }
        return true;
    }

    @Nullable
    private static String headerIgnoreCase(Map<String, String> headers, String name) {
        for (Map.Entry<String, String> entry : headers.entrySet()) {
            if (entry.getKey() != null && entry.getKey().equalsIgnoreCase(name)) {
                return entry.getValue();
            }
        }
        return null;
    }

    private static Map<String, String> noStoreHeaders() {
        Map<String, String> headers = new HashMap<>();
        headers.put("Cache-Control", "no-store");
        headers.put("X-Content-Type-Options", "nosniff");
        return headers;
    }

    private static WebResourceResponse forbiddenResponse() {
        return new WebResourceResponse(
                "text/plain",
                "UTF-8",
                403,
                "Forbidden",
                noStoreHeaders(),
                new ByteArrayInputStream(new byte[0]));
    }

    /**
     * Launch the system document picker. Results are copied into the app's
     * cache directory so Go receives real filesystem paths. Called by
     * WailsBridge on the main thread.
     */
    public void launchFilePicker(int callbackID, boolean multiple) {
        synchronized (this) {
            if (pendingFilePickerCallbackID != -1) {
                // Only one picker can be in flight
                bridge.filePickerDone(callbackID);
                return;
            }
            pendingFilePickerCallbackID = callbackID;
        }

        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT);
        intent.addCategory(Intent.CATEGORY_OPENABLE);
        intent.setType("*/*");
        intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, multiple);
        try {
            startActivityForResult(intent, FILE_PICKER_REQUEST);
        } catch (Exception e) {
            pendingFilePickerCallbackID = -1;
            bridge.filePickerDone(callbackID);
        }
    }

    @Override
    public void onRequestPermissionsResult(int requestCode, @NonNull String[] permissions, @NonNull int[] grantResults) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults);
        if (requestCode == SPEECH_PERMISSION_REQUEST) {
            if (!pendingVoiceStart) {
                return;
            }
            pendingVoiceStart = false;
            boolean granted = grantResults.length > 0
                    && grantResults[0] == PackageManager.PERMISSION_GRANTED;
            if (granted) {
                startSpeechRecognizer();
            } else {
                emitVoiceEvent("error", "", "Microphone permission is required for voice input");
                emitVoiceEvent("end", "", "");
            }
            return;
        }
        if (requestCode == AUDIO_CAPTURE_PERMISSION_REQUEST) {
            PermissionRequest pending = pendingAudioPermissionRequest;
            pendingAudioPermissionRequest = null;
            if (pending == null) {
                return;
            }
            boolean granted = grantResults.length > 0
                    && grantResults[0] == PackageManager.PERMISSION_GRANTED;
            try {
                if (granted) {
                    pending.grant(new String[]{PermissionRequest.RESOURCE_AUDIO_CAPTURE});
                } else {
                    pending.deny();
                }
            } catch (Exception ignored) {
                try { pending.deny(); } catch (Exception ignored2) { }
            }
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, @Nullable Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == WEBVIEW_FILE_CHOOSER_REQUEST) {
            if (webViewFileChooserCallback == null) {
                return;
            }
            Uri[] results = null;
            if (resultCode == RESULT_OK && data != null) {
                List<Uri> validated = new ArrayList<>();
                ClipData clip = data.getClipData();
                if (clip != null) {
                    int count = Math.min(clip.getItemCount(), MAX_WEBVIEW_PICK_COUNT);
                    for (int i = 0; i < count; i++) {
                        Uri uri = clip.getItemAt(i).getUri();
                        if (isFileChooserUriSafe(uri)) {
                            validated.add(uri);
                        }
                    }
                } else if (data.getData() != null) {
                    Uri uri = data.getData();
                    if (isFileChooserUriSafe(uri)) {
                        validated.add(uri);
                    }
                }
                if (!validated.isEmpty()) {
                    results = validated.toArray(new Uri[0]);
                }
            }
            webViewFileChooserCallback.onReceiveValue(results);
            webViewFileChooserCallback = null;
            return;
        }
        if (requestCode != FILE_PICKER_REQUEST) {
            return;
        }
        final int callbackID = pendingFilePickerCallbackID;
        pendingFilePickerCallbackID = -1;
        if (callbackID == -1) {
            return;
        }

        final List<Uri> uris = new ArrayList<>();
        if (resultCode == RESULT_OK && data != null) {
            ClipData clip = data.getClipData();
            if (clip != null) {
                int count = Math.min(clip.getItemCount(), MAX_PICKER_URIS);
                for (int i = 0; i < count; i++) {
                    Uri uri = clip.getItemAt(i).getUri();
                    if (isFileChooserUriSafe(uri)) {
                        uris.add(uri);
                    }
                }
            } else if (data.getData() != null) {
                Uri uri = data.getData();
                if (isFileChooserUriSafe(uri)) {
                    uris.add(uri);
                }
            }
        }

        // Copy the documents off the main thread, then notify Go
        new Thread(() -> {
            try {
                for (Uri uri : uris) {
                    String path = copyUriToCache(uri);
                    if (path != null) {
                        bridge.filePickerResult(callbackID, path);
                    }
                }
            } finally {
                bridge.filePickerDone(callbackID);
            }
        }, "wails-picker").start();
    }

    /**
     * Validate that a file-chooser URI is safe to pass to the WebView or copy.
     * Only content:// URIs are accepted; file:// and other schemes can point at
     * app-private data and are rejected.
     */
    private boolean isFileChooserUriSafe(@Nullable Uri uri) {
        if (uri == null) {
            return false;
        }
        String scheme = uri.getScheme();
        if ("content".equals(scheme)) {
            return uri.getAuthority() != null && !uri.getAuthority().isEmpty();
        }
        if (DEBUG) Log.w(TAG, "Rejected unsafe file-chooser URI scheme");
        return false;
    }

    /**
     * Copy a content URI into the app cache and return its filesystem path.
     * Filenames are sanitized, copies are size-bounded and stale picker cache
     * entries are pruned.
     */
    @Nullable
    private String copyUriToCache(Uri uri) {
        if (!isFileChooserUriSafe(uri)) {
            return null;
        }
        cleanupStalePickerCache();

        String name = "document";
        long declaredSize = -1;
        try (Cursor cursor = getContentResolver().query(
                uri,
                new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE},
                null, null, null)) {
            if (cursor != null && cursor.moveToFirst()) {
                int nameIdx = cursor.getColumnIndex(OpenableColumns.DISPLAY_NAME);
                if (nameIdx >= 0 && !cursor.isNull(nameIdx)) {
                    name = sanitizeFileName(cursor.getString(nameIdx));
                }
                int sizeIdx = cursor.getColumnIndex(OpenableColumns.SIZE);
                if (sizeIdx >= 0 && !cursor.isNull(sizeIdx)) {
                    declaredSize = cursor.getLong(sizeIdx);
                }
            }
        } catch (Exception ignored) {
        }

        if (declaredSize > MAX_PICKED_FILE_BYTES) {
            return null;
        }
        File cacheDir = getCacheDir();
        long maxBytes = MAX_PICKED_FILE_BYTES;
        try {
            StatFs stat = new StatFs(cacheDir.getAbsolutePath());
            long usable = stat.getAvailableBytes();
            if (usable <= MIN_FREE_CACHE_BYTES) {
                return null;
            }
            maxBytes = Math.min(maxBytes, usable - MIN_FREE_CACHE_BYTES);
        } catch (Exception ignored) {
        }
        if (declaredSize >= 0 && declaredSize > maxBytes) {
            return null;
        }

        File dir = new File(cacheDir, "wails-picker/" + System.nanoTime());
        if (!dir.mkdirs()) {
            return null;
        }
        File out = new File(dir, name);
        try {
            String cachePath = cacheDir.getCanonicalPath();
            String outPath = out.getCanonicalPath();
            if (!outPath.startsWith(cachePath + File.separator)) {
                deleteRecursively(dir);
                return null;
            }
        } catch (Exception e) {
            deleteRecursively(dir);
            return null;
        }

        try (InputStream in = getContentResolver().openInputStream(uri);
             OutputStream os = new FileOutputStream(out)) {
            if (in == null) {
                deleteRecursively(dir);
                return null;
            }
            byte[] buf = new byte[64 * 1024];
            long total = 0;
            int n;
            while ((n = in.read(buf)) > 0) {
                total += n;
                if (total > maxBytes) {
                    deleteRecursively(dir);
                    return null;
                }
                os.write(buf, 0, n);
            }
            return out.getAbsolutePath();
        } catch (Exception e) {
            deleteRecursively(dir);
            return null;
        }
    }

    private void cleanupStalePickerCache() {
        try {
            File root = new File(getCacheDir(), "wails-picker");
            File[] entries = root.listFiles();
            if (entries == null) {
                return;
            }
            long cutoff = System.currentTimeMillis() - PICKER_CACHE_MAX_AGE_MS;
            for (File entry : entries) {
                if (entry.lastModified() < cutoff) {
                    deleteRecursively(entry);
                }
            }
        } catch (Exception ignored) {
        }
    }

    private static void deleteRecursively(@Nullable File file) {
        if (file == null || !file.exists()) {
            return;
        }
        File[] children = file.listFiles();
        if (children != null) {
            for (File child : children) {
                deleteRecursively(child);
            }
        }
        //noinspection ResultOfMethodCallIgnored
        file.delete();
    }

    private static String sanitizeFileName(@Nullable String raw) {
        if (raw == null) {
            return "document";
        }
        String base = new File(raw).getName();
        StringBuilder sb = new StringBuilder(Math.min(base.length(), MAX_PICKED_FILE_NAME_CHARS));
        for (int i = 0; i < base.length() && sb.length() < MAX_PICKED_FILE_NAME_CHARS; i++) {
            char c = base.charAt(i);
            boolean safe = (c >= 'a' && c <= 'z')
                    || (c >= 'A' && c <= 'Z')
                    || (c >= '0' && c <= '9')
                    || c == '.' || c == '-' || c == '_' || c == ' ' || c == '(' || c == ')';
            sb.append(safe ? c : '_');
        }
        String cleaned = sb.toString().trim();
        while (cleaned.startsWith(".")) {
            cleaned = cleaned.substring(1);
        }
        while (cleaned.endsWith(".")) {
            cleaned = cleaned.substring(0, cleaned.length() - 1);
        }
        if (cleaned.isEmpty() || "..".equals(cleaned)) {
            return "document";
        }
        return cleaned;
    }

    // ---- System events ---------------------------------------------------
    // Battery/power, screen lock and network connectivity are surfaced to JS as
    // "system:*" events. The OS broadcasts used here (ACTION_BATTERY_CHANGED,
    // SCREEN_OFF, USER_PRESENT, POWER_SAVE_MODE_CHANGED) are protected system
    // broadcasts, so dynamic registration needs no RECEIVER_* export flag.

    private void registerSystemEventReceivers() {
        // Battery + charging state (sticky broadcast: the current value is
        // delivered to the receiver immediately on registration).
        batteryReceiver = new BroadcastReceiver() {
            @Override public void onReceive(Context context, Intent intent) {
                emitBattery(intent);
            }
        };
        registerReceiver(batteryReceiver, new IntentFilter(Intent.ACTION_BATTERY_CHANGED));

        // Low-power (battery saver) mode toggles -> re-emit battery with the flag.
        powerSaveReceiver = new BroadcastReceiver() {
            @Override public void onReceive(Context context, Intent intent) {
                emitBattery(registerSticky(Intent.ACTION_BATTERY_CHANGED));
            }
        };
        registerReceiver(powerSaveReceiver,
                new IntentFilter(PowerManager.ACTION_POWER_SAVE_MODE_CHANGED));

        // Screen lock / unlock. SCREEN_OFF ~= locked; USER_PRESENT = unlocked.
        screenReceiver = new BroadcastReceiver() {
            @Override public void onReceive(Context context, Intent intent) {
                String action = intent.getAction();
                if (Intent.ACTION_SCREEN_OFF.equals(action)) {
                    emitLock(true);
                } else if (Intent.ACTION_USER_PRESENT.equals(action)) {
                    emitLock(false);
                }
            }
        };
        IntentFilter screenFilter = new IntentFilter();
        screenFilter.addAction(Intent.ACTION_SCREEN_OFF);
        screenFilter.addAction(Intent.ACTION_USER_PRESENT);
        registerReceiver(screenReceiver, screenFilter);

        // Network connectivity / transport type / cellular signal strength.
        connectivityManager = (ConnectivityManager) getSystemService(Context.CONNECTIVITY_SERVICE);
        if (connectivityManager != null) {
            networkCallback = new ConnectivityManager.NetworkCallback() {
                @Override public void onAvailable(Network network) { emitNetwork(network); }
                @Override public void onLost(Network network) { emitNetworkDisconnected(); }
                @Override public void onCapabilitiesChanged(Network network, NetworkCapabilities caps) {
                    emitNetwork(network);
                }
            };
            try {
                connectivityManager.registerDefaultNetworkCallback(networkCallback);
            } catch (Exception e) {
                Log.e(TAG, "registerDefaultNetworkCallback failed");
            }
        }
    }

    private void unregisterSystemEventReceivers() {
        safeUnregister(batteryReceiver);
        batteryReceiver = null;
        safeUnregister(powerSaveReceiver);
        powerSaveReceiver = null;
        safeUnregister(screenReceiver);
        screenReceiver = null;
        if (connectivityManager != null && networkCallback != null) {
            try {
                connectivityManager.unregisterNetworkCallback(networkCallback);
            } catch (Exception ignored) {
            }
            networkCallback = null;
        }
    }

    private void safeUnregister(BroadcastReceiver r) {
        if (r != null) {
            try {
                unregisterReceiver(r);
            } catch (Exception ignored) {
            }
        }
    }

    /** Read the current sticky value for an action without a standing receiver. */
    @Nullable
    private Intent registerSticky(String action) {
        return registerReceiver(null, new IntentFilter(action));
    }

    /** Push current battery / network / theme so a freshly-loaded UI is populated. */
    private void emitSystemSnapshot() {
        emitBattery(registerSticky(Intent.ACTION_BATTERY_CHANGED));
        if (connectivityManager != null) {
            Network active = connectivityManager.getActiveNetwork();
            if (active != null) {
                emitNetwork(active);
            } else {
                emitNetworkDisconnected();
            }
        }
        emitTheme();
    }

    private void emitBattery(@Nullable Intent batteryStatus) {
        try {
            float level = -1f;
            String state = "unknown";
            if (batteryStatus != null) {
                int lvl = batteryStatus.getIntExtra(BatteryManager.EXTRA_LEVEL, -1);
                int scale = batteryStatus.getIntExtra(BatteryManager.EXTRA_SCALE, -1);
                if (lvl >= 0 && scale > 0) {
                    level = lvl / (float) scale;
                }
                switch (batteryStatus.getIntExtra(BatteryManager.EXTRA_STATUS, -1)) {
                    case BatteryManager.BATTERY_STATUS_CHARGING: state = "charging"; break;
                    case BatteryManager.BATTERY_STATUS_FULL: state = "full"; break;
                    case BatteryManager.BATTERY_STATUS_DISCHARGING:
                    case BatteryManager.BATTERY_STATUS_NOT_CHARGING: state = "unplugged"; break;
                    default: state = "unknown"; break;
                }
            }
            boolean lowPower = false;
            PowerManager pm = (PowerManager) getSystemService(Context.POWER_SERVICE);
            if (pm != null) {
                lowPower = pm.isPowerSaveMode();
            }
            JSONObject o = new JSONObject();
            o.put("level", (double) level);
            o.put("state", state);
            o.put("lowPowerMode", lowPower);
            if (bridge != null) bridge.emitSystemEvent("android:BatteryChanged", o.toString());
        } catch (Exception e) {
            Log.e(TAG, "emitBattery failed");
        }
    }

    private void emitNetwork(@Nullable Network network) {
        try {
            boolean connected = false;
            String type = "none";
            boolean metered = false;
            Integer signal = null;
            if (connectivityManager != null && network != null) {
                NetworkCapabilities caps = connectivityManager.getNetworkCapabilities(network);
                if (caps != null) {
                    connected = caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET);
                    if (caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)) {
                        type = "wifi";
                    } else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR)) {
                        type = "cellular";
                    } else if (caps.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)) {
                        type = "wired";
                    } else {
                        type = "other";
                    }
                    metered = !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED);
                    if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                        int s = caps.getSignalStrength();
                        if (s != Integer.MIN_VALUE) {
                            signal = s; // dBm; closer to 0 is a stronger signal
                        }
                    }
                }
            }
            JSONObject o = new JSONObject();
            o.put("connected", connected);
            o.put("type", type);
            o.put("metered", metered);
            if (signal != null) {
                o.put("signal", (int) signal);
            }
            if (bridge != null) bridge.emitSystemEvent("android:NetworkChanged", o.toString());
        } catch (Exception e) {
            Log.e(TAG, "emitNetwork failed");
        }
    }

    private void emitNetworkDisconnected() {
        try {
            JSONObject o = new JSONObject();
            o.put("connected", false);
            o.put("type", "none");
            o.put("metered", false);
            if (bridge != null) bridge.emitSystemEvent("android:NetworkChanged", o.toString());
        } catch (Exception ignored) {
        }
    }

    private void emitLock(boolean locked) {
        // Lock/unlock are signals (no payload); name carries the state.
        if (bridge != null) {
            bridge.emitSystemEvent(locked ? "android:ScreenLocked" : "android:ScreenUnlocked", "{}");
        }
    }

    private void emitTheme() {
        try {
            int mode = getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK;
            JSONObject o = new JSONObject();
            // "isDarkMode" matches the context key the desktop platforms use.
            o.put("isDarkMode", mode == Configuration.UI_MODE_NIGHT_YES);
            if (bridge != null) bridge.emitSystemEvent("android:ThemeChanged", o.toString());
        } catch (Exception ignored) {
        }
    }

    @Override
    public void onConfigurationChanged(Configuration newConfig) {
        super.onConfigurationChanged(newConfig);
        // Fires for light/dark switches because the manifest lists uiMode in
        // android:configChanges (otherwise the activity would be recreated).
        emitTheme();
    }

    @Override
    protected void onStart() {
        super.onStart();
        // Battery: only monitor system events while the app is visible.
        if (!systemReceiversRegistered) {
            registerSystemEventReceivers();
            systemReceiversRegistered = true;
        }
        if (bridge != null) {
            bridge.onStart();
        }
    }

    @Override
    protected void onResume() {
        super.onResume();
        activityResumed = true;
        if (bridge != null) {
            bridge.onResume();
        }
        if (bridge != null && pageLoaded) {
            flushPendingIntentEvents();
        }
        if (bridge != null && pageLoaded && PersonaWidgets.consumeWidgetDataDirty()) {
            emitWidgetDataChanged();
        }
    }

    @Override
    protected void onPause() {
        super.onPause();
        activityResumed = false;
        cancelSpeech(true);
        if (bridge != null) {
            bridge.onPause();
        }
    }

    @Override
    protected void onStop() {
        super.onStop();
        if (systemReceiversRegistered) {
            unregisterSystemEventReceivers();
            systemReceiversRegistered = false;
        }
        if (bridge != null) {
            bridge.onStop();
        }
        PersonaWidgets.refreshAllAsync(getApplicationContext());
    }

    @Override
    public void onLowMemory() {
        super.onLowMemory();
        if (bridge != null) {
            bridge.onLowMemory();
        }
    }

    @Override
    protected void onDestroy() {
        super.onDestroy();
        activityDestroyed = true;
        pendingVoiceStart = false;
        cancelSpeech(false);
        if (pendingAudioPermissionRequest != null) {
            try {
                pendingAudioPermissionRequest.deny();
            } catch (Exception ignored) {
            }
            pendingAudioPermissionRequest = null;
        }
        if (webViewFileChooserCallback != null) {
            try {
                webViewFileChooserCallback.onReceiveValue(null);
            } catch (Exception ignored) {
            }
            webViewFileChooserCallback = null;
        }
        if (pendingFilePickerCallbackID != -1) {
            int id = pendingFilePickerCallbackID;
            pendingFilePickerCallbackID = -1;
            if (bridge != null) {
                bridge.filePickerDone(id);
            }
        }
        if (webView != null) {
            try {
                WebViewCompat.removeWebMessageListener(webView, BRIDGE_OBJECT_NAME);
            } catch (Exception ignored) {
            }
        }
        if (bridgeScriptHandler != null) {
            try {
                bridgeScriptHandler.remove();
            } catch (Exception ignored) {
            }
            bridgeScriptHandler = null;
        }
        if (bridgeExecutor != null) {
            bridgeExecutor.shutdownNow();
            bridgeExecutor = null;
        }
        unregisterSystemEventReceivers();
        if (bridge != null) {
            bridge.shutdown();
        }
        if (webView != null) {
            webView.destroy();
            webView = null;
        }
        mainHandler.removeCallbacksAndMessages(null);
    }
}
