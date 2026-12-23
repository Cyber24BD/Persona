package com.wails.app;

import android.appwidget.AppWidgetManager;
import android.content.Context;
import android.view.View;
import android.widget.RemoteViews;

import org.json.JSONArray;
import org.json.JSONObject;

/** 4x3 Today focus widget: due/overdue/habit stats plus top tasks. */
public class PersonaTodayWidgetProvider extends PersonaBaseWidgetProvider {
    @Override
    protected void renderWidgets(Context context, AppWidgetManager manager, int[] ids, String snapshotJson) {
        render(context, manager, ids, snapshotJson);
    }

    static void render(Context context, AppWidgetManager manager, int[] ids, String snapshotJson) {
        if (context == null || manager == null || ids == null || ids.length == 0) {
            return;
        }
        JSONObject snap = PersonaWidgets.parseSnapshot(snapshotJson);
        for (int id : ids) {
            int heightDp = PersonaWidgets.widgetHeightDp(manager, id, 260);
            int rows = Math.max(1, Math.min(7, (heightDp - 116) / 38));
            manager.updateAppWidget(id, buildViews(context, snap, rows));
        }
    }

    private static RemoteViews buildViews(Context context, JSONObject snap, int rowLimit) {
        boolean ready = snap.optBoolean("ready", false);
        int ink = PersonaWidgets.color(context, R.color.persona_ink);
        int muted = PersonaWidgets.color(context, R.color.persona_muted);
        int accent = PersonaWidgets.color(context, R.color.persona_accent);
        int bad = PersonaWidgets.color(context, R.color.persona_bad);

        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.widget_today);
        String date = snap.optString("dateLabel", "");
        String weekday = snap.optString("weekday", "");
        if (date.isEmpty()) {
            date = PersonaWidgets.dateLabelFallback();
        } else if (!weekday.isEmpty()) {
            date = weekday + ", " + date;
        }
        views.setTextViewText(R.id.widget_today_date, date);

        int due = snap.optInt("dueToday", 0);
        int overdue = snap.optInt("overdue", 0);
        int habitsDone = snap.optInt("habitsDone", 0);
        int habitsTotal = snap.optInt("habitsTotal", 0);
        views.setTextViewText(R.id.widget_stat_tasks_value, ready ? String.valueOf(due) : "—");
        views.setTextViewText(R.id.widget_stat_overdue_value, ready ? String.valueOf(overdue) : "—");
        views.setTextColor(R.id.widget_stat_overdue_value, ready && overdue > 0 ? bad : ink);
        views.setTextViewText(
                R.id.widget_stat_habits_value,
                ready && habitsTotal > 0 ? habitsDone + "/" + habitsTotal : "—");

        views.removeAllViews(R.id.widget_tasks_container);
        JSONArray tasks = PersonaWidgets.array(snap, "tasks");
        int taskCount = tasks.length();
        if (!ready || taskCount == 0) {
            views.setViewVisibility(R.id.widget_tasks_container, View.GONE);
            views.setViewVisibility(R.id.widget_today_empty, View.VISIBLE);
            views.setTextViewText(
                    R.id.widget_today_empty,
                    ready ? "No tasks due today — enjoy the calm." : "Open Persona to set up today's focus.");
            views.setViewVisibility(R.id.widget_today_more, View.GONE);
        } else {
            views.setViewVisibility(R.id.widget_tasks_container, View.VISIBLE);
            views.setViewVisibility(R.id.widget_today_empty, View.GONE);
            int shown = 0;
            for (int i = 0; i < taskCount && i < rowLimit; i++) {
                JSONObject task = PersonaWidgets.objectAt(tasks, i);
                if (task == null) {
                    continue;
                }
                long id = task.optLong("id", 0);
                if (id <= 0) {
                    continue;
                }
                RemoteViews row = new RemoteViews(context.getPackageName(), R.layout.widget_task_row);
                row.setTextViewText(R.id.widget_task_title, task.optString("title", "Untitled task"));
                String meta = task.optString("meta", "");
                boolean isOverdue = task.optBoolean("overdue", false);
                row.setTextViewText(R.id.widget_task_meta, meta);
                row.setTextColor(R.id.widget_task_meta, isOverdue ? bad : muted);
                String projectColor = task.optString("projectColor", "");
                int dotColor = projectColor.isEmpty()
                        ? accent
                        : PersonaWidgets.parseColor(projectColor, accent);
                row.setTextColor(R.id.widget_task_dot, dotColor);
                row.setOnClickPendingIntent(
                        R.id.widget_task_check,
                        PersonaWidgets.actionIntent(
                                context, PersonaWidgets.ACTION_COMPLETE_TASK, id));
                row.setOnClickPendingIntent(
                        R.id.widget_task_row_root,
                        PersonaWidgets.openAppIntent(
                                context, PersonaWidgets.WIDGET_ACTION_OPEN_TODAY, 4101));
                views.addView(R.id.widget_tasks_container, row);
                shown++;
            }
            int totalFocus = snap.optInt("focusTotal", taskCount);
            int more = Math.max(0, totalFocus - shown);
            if (more > 0) {
                views.setTextViewText(R.id.widget_today_more, "+" + more + " more");
                views.setViewVisibility(R.id.widget_today_more, View.VISIBLE);
            } else {
                views.setViewVisibility(R.id.widget_today_more, View.GONE);
            }
        }

        android.app.PendingIntent openToday = PersonaWidgets.openAppIntent(
                context, PersonaWidgets.WIDGET_ACTION_OPEN_TODAY, 4100);
        views.setOnClickPendingIntent(R.id.widget_today_root, openToday);
        views.setOnClickPendingIntent(R.id.widget_today_header, openToday);
        views.setOnClickPendingIntent(R.id.widget_today_open, openToday);
        return views;
    }
}
