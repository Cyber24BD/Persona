package com.wails.app;

import android.app.PendingIntent;
import android.appwidget.AppWidgetManager;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;
import android.widget.RemoteViews;
import android.widget.Toast;

import androidx.core.content.ContextCompat;

import org.json.JSONArray;
import org.json.JSONObject;

import java.text.SimpleDateFormat;
import java.util.Date;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** Shared helpers for Persona's Android home-screen widgets. */
final class PersonaWidgets {
    private static final String TAG = "PersonaWidgets";

    static final String ACTION_COMPLETE_TASK = "com.persona.app.widget.COMPLETE_TASK";
    static final String ACTION_TOGGLE_HABIT = "com.persona.app.widget.TOGGLE_HABIT";
    static final String ACTION_REFRESH = "com.persona.app.widget.REFRESH";
    static final String EXTRA_RECORD_ID = "record_id";

    static final String WIDGET_ACTION_QUICK_CAPTURE = "quick_capture";
    static final String WIDGET_ACTION_OPEN_TODAY = "open_today";
    static final String WIDGET_ACTION_OPEN_HABITS = "open_habits";

    static final ExecutorService EXECUTOR = Executors.newSingleThreadExecutor(r -> {
        Thread t = new Thread(r, "persona-widgets");
        t.setDaemon(true);
        return t;
    });

    private static final Object NATIVE_LOCK = new Object();
    private static volatile boolean widgetDataDirty = false;

    private PersonaWidgets() {
    }

    static String todayLocal() {
        return new SimpleDateFormat("yyyy-MM-dd", Locale.US).format(new Date());
    }

    static String dateLabelFallback() {
        return new SimpleDateFormat("EEEE, MMM d", Locale.getDefault()).format(new Date());
    }

    static String snapshotJson(Context context) {
        if (context == null) {
            return "";
        }
        synchronized (NATIVE_LOCK) {
            try {
                String json = PersonaNative.widgetSnapshot(
                        context.getApplicationContext().getFilesDir().getAbsolutePath(),
                        todayLocal());
                return json != null ? json : "";
            } catch (Throwable t) {
                Log.w(TAG, "Widget snapshot unavailable: " + t.getClass().getSimpleName());
                return "";
            }
        }
    }

    static boolean consumeWidgetDataDirty() {
        boolean dirty = widgetDataDirty;
        widgetDataDirty = false;
        return dirty;
    }

    static PendingIntent openAppIntent(Context context, String action, int requestCode) {
        Intent intent = new Intent(context, MainActivity.class);
        intent.setAction(Intent.ACTION_MAIN);
        intent.addCategory(Intent.CATEGORY_LAUNCHER);
        intent.setFlags(Intent.FLAG_ACTIVITY_NEW_TASK
                | Intent.FLAG_ACTIVITY_SINGLE_TOP
                | Intent.FLAG_ACTIVITY_CLEAR_TOP);
        intent.putExtra(MainActivity.EXTRA_PERSONA_ACTION, action);
        int flags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            flags |= PendingIntent.FLAG_IMMUTABLE;
        }
        return PendingIntent.getActivity(context, requestCode, intent, flags);
    }

    static PendingIntent actionIntent(Context context, String widgetAction, long recordId) {
        Intent intent = new Intent(context, PersonaWidgetActionReceiver.class);
        intent.setAction(widgetAction);
        intent.putExtra(EXTRA_RECORD_ID, recordId);
        int flags = PendingIntent.FLAG_UPDATE_CURRENT;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.M) {
            flags |= PendingIntent.FLAG_IMMUTABLE;
        }
        int requestCode = (int) ((recordId * 31L + widgetAction.hashCode()) & 0x7fffffffL);
        return PendingIntent.getBroadcast(context, requestCode, intent, flags);
    }

    static int color(Context context, int resId) {
        return ContextCompat.getColor(context, resId);
    }

    static int parseColor(String raw, int fallback) {
        if (raw == null || raw.isEmpty()) {
            return fallback;
        }
        try {
            return Color.parseColor(raw.trim());
        } catch (Exception e) {
            return fallback;
        }
    }

    static JSONObject parseSnapshot(String json) {
        if (json == null || json.isEmpty()) {
            return new JSONObject();
        }
        try {
            return new JSONObject(json);
        } catch (Exception e) {
            return new JSONObject();
        }
    }

    static void updateAllWidgets(Context context) {
        if (context == null) {
            return;
        }
        Context appCtx = context.getApplicationContext();
        AppWidgetManager manager = AppWidgetManager.getInstance(appCtx);
        String snapshot = snapshotJson(appCtx);
        int[] todayIds = manager.getAppWidgetIds(new ComponentName(appCtx, PersonaTodayWidgetProvider.class));
        if (todayIds != null && todayIds.length > 0) {
            PersonaTodayWidgetProvider.render(appCtx, manager, todayIds, snapshot);
        }
        int[] habitIds = manager.getAppWidgetIds(new ComponentName(appCtx, PersonaHabitsWidgetProvider.class));
        if (habitIds != null && habitIds.length > 0) {
            PersonaHabitsWidgetProvider.render(appCtx, manager, habitIds, snapshot);
        }
        int[] quickIds = manager.getAppWidgetIds(new ComponentName(appCtx, PersonaQuickWidgetProvider.class));
        if (quickIds != null && quickIds.length > 0) {
            PersonaQuickWidgetProvider.render(appCtx, manager, quickIds);
        }
    }

    static void refreshAllAsync(Context context) {
        if (context == null) {
            return;
        }
        final Context appCtx = context.getApplicationContext();
        try {
            EXECUTOR.execute(() -> {
                try {
                    updateAllWidgets(appCtx);
                } catch (Throwable t) {
                    Log.w(TAG, "Widget refresh failed: " + t.getClass().getSimpleName());
                }
            });
        } catch (Exception ignored) {
        }
    }

    static void performWidgetAction(Context context, Intent intent) {
        if (intent == null) {
            return;
        }
        String action = intent.getAction();
        String goAction = null;
        if (ACTION_COMPLETE_TASK.equals(action)) {
            goAction = "complete_task";
        } else if (ACTION_TOGGLE_HABIT.equals(action)) {
            goAction = "toggle_habit";
        }
        if (goAction == null) {
            return;
        }
        long id = intent.getLongExtra(EXTRA_RECORD_ID, -1L);
        JSONObject result = new JSONObject();
        try {
            JSONObject payload = new JSONObject();
            payload.put("action", goAction);
            payload.put("id", id);
            payload.put("today", todayLocal());
            String raw;
            synchronized (NATIVE_LOCK) {
                raw = PersonaNative.widgetAction(
                        context.getApplicationContext().getFilesDir().getAbsolutePath(),
                        payload.toString());
            }
            if (raw != null && !raw.isEmpty()) {
                result = new JSONObject(raw);
            }
        } catch (Throwable t) {
            Log.w(TAG, "Widget action failed: " + t.getClass().getSimpleName());
            try {
                result.put("ok", false);
                result.put("error", "Could not update Persona");
            } catch (Exception ignored) {
            }
        }
        boolean ok = result.optBoolean("ok", false);
        String error = result.optString("error", "");
        widgetDataDirty = true;
        JSONObject snapshot = result.optJSONObject("snapshot");
        String snapshotJson = snapshot != null ? snapshot.toString() : snapshotJson(context);
        AppWidgetManager manager = AppWidgetManager.getInstance(context);
        int[] todayIds = manager.getAppWidgetIds(new ComponentName(context, PersonaTodayWidgetProvider.class));
        if (todayIds != null && todayIds.length > 0) {
            PersonaTodayWidgetProvider.render(context, manager, todayIds, snapshotJson);
        }
        int[] habitIds = manager.getAppWidgetIds(new ComponentName(context, PersonaHabitsWidgetProvider.class));
        if (habitIds != null && habitIds.length > 0) {
            PersonaHabitsWidgetProvider.render(context, manager, habitIds, snapshotJson);
        }
        try {
            if (ok) {
                String message = "complete_task".equals(goAction) ? "Task completed" : "Habit updated";
                Toast.makeText(context, message, Toast.LENGTH_SHORT).show();
            } else if (!error.isEmpty()) {
                Toast.makeText(context, error, Toast.LENGTH_SHORT).show();
            }
        } catch (Exception ignored) {
        }
    }

    static JSONArray array(JSONObject obj, String key) {
        JSONArray arr = obj.optJSONArray(key);
        return arr != null ? arr : new JSONArray();
    }

    static JSONObject objectAt(JSONArray arr, int index) {
        try {
            return arr.optJSONObject(index);
        } catch (Exception e) {
            return null;
        }
    }

    /** Current widget height in dp from launcher options, or fallback. */
    static int widgetHeightDp(AppWidgetManager manager, int id, int fallback) {
        try {
            Bundle options = manager.getAppWidgetOptions(id);
            if (options == null) {
                return fallback;
            }
            int min = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT, 0);
            int max = options.getInt(AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT, 0);
            int h = Math.max(min, max);
            return h > 0 ? h : fallback;
        } catch (Exception e) {
            return fallback;
        }
    }
}
