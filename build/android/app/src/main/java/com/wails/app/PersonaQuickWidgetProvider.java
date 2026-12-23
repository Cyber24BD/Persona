package com.wails.app;

import android.appwidget.AppWidgetManager;
import android.content.Context;
import android.widget.RemoteViews;

/** 4x1 Quick Capture launcher widget. */
public class PersonaQuickWidgetProvider extends PersonaBaseWidgetProvider {
    @Override
    protected boolean needsSnapshot() {
        return false;
    }

    @Override
    protected void renderWidgets(Context context, AppWidgetManager manager, int[] ids, String snapshotJson) {
        render(context, manager, ids);
    }

    static void render(Context context, AppWidgetManager manager, int[] ids) {
        if (context == null || manager == null || ids == null || ids.length == 0) {
            return;
        }
        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.widget_quick);
        android.app.PendingIntent openCapture = PersonaWidgets.openAppIntent(
                context, PersonaWidgets.WIDGET_ACTION_QUICK_CAPTURE, 4300);
        views.setOnClickPendingIntent(R.id.widget_quick_root, openCapture);
        views.setOnClickPendingIntent(R.id.widget_quick_plus, openCapture);
        views.setOnClickPendingIntent(R.id.widget_quick_text, openCapture);
        for (int id : ids) {
            manager.updateAppWidget(id, views);
        }
    }
}
