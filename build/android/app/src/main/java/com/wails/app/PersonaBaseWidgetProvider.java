package com.wails.app;

import android.appwidget.AppWidgetManager;
import android.appwidget.AppWidgetProvider;
import android.content.Context;
import android.content.Intent;
import android.util.Log;

/**
 * Base for Persona widget providers. Widget refreshes run off the main thread
 * and always ask the shared Go service for the latest snapshot (no business
 * logic lives in Java).
 */
abstract class PersonaBaseWidgetProvider extends AppWidgetProvider {
    private static final String TAG = "PersonaWidgets";

    protected abstract void renderWidgets(
            Context context, AppWidgetManager manager, int[] ids, String snapshotJson);

    protected boolean needsSnapshot() {
        return true;
    }

    @Override
    public void onReceive(Context context, Intent intent) {
        if (context == null || intent == null) {
            return;
        }
        String action = intent.getAction();
        boolean refreshAll = PersonaWidgets.ACTION_REFRESH.equals(action)
                || Intent.ACTION_MY_PACKAGE_REPLACED.equals(action);
        boolean update = AppWidgetManager.ACTION_APPWIDGET_UPDATE.equals(action)
                || AppWidgetManager.ACTION_APPWIDGET_OPTIONS_CHANGED.equals(action)
                || AppWidgetManager.ACTION_APPWIDGET_ENABLED.equals(action);
        if (!refreshAll && !update) {
            super.onReceive(context, intent);
            return;
        }
        final PendingResult pending = goAsync();
        final Context appCtx = context.getApplicationContext();
        final Intent intentCopy = new Intent(intent);
        PersonaWidgets.EXECUTOR.execute(() -> {
            try {
                AppWidgetManager manager = AppWidgetManager.getInstance(appCtx);
                if (refreshAll) {
                    PersonaWidgets.updateAllWidgets(appCtx);
                } else {
                    int[] ids = null;
                    if (intentCopy != null && AppWidgetManager.ACTION_APPWIDGET_UPDATE.equals(intentCopy.getAction())) {
                        ids = intentCopy.getIntArrayExtra(AppWidgetManager.EXTRA_APPWIDGET_IDS);
                    }
                    if (ids == null || ids.length == 0) {
                        ids = manager.getAppWidgetIds(new android.content.ComponentName(appCtx, getClass()));
                    }
                    if (ids != null && ids.length > 0) {
                        String snapshot = needsSnapshot() ? PersonaWidgets.snapshotJson(appCtx) : "";
                        renderWidgets(appCtx, manager, ids, snapshot);
                    }
                }
            } catch (Throwable t) {
                Log.w(TAG, "Widget update failed: " + t.getClass().getSimpleName());
            } finally {
                try {
                    pending.finish();
                } catch (Exception ignored) {
                }
            }
        });
    }
}
