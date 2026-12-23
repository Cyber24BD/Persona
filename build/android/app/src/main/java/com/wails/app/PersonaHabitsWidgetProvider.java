package com.wails.app;

import android.appwidget.AppWidgetManager;
import android.content.Context;
import android.view.View;
import android.widget.RemoteViews;

import org.json.JSONArray;
import org.json.JSONObject;

/** 4x2 Habit check-in widget with progress and up to two habit rows. */
public class PersonaHabitsWidgetProvider extends PersonaBaseWidgetProvider {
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
            int heightDp = PersonaWidgets.widgetHeightDp(manager, id, 180);
            int rows = Math.max(1, Math.min(5, (heightDp - 51) / 33));
            manager.updateAppWidget(id, buildViews(context, snap, rows));
        }
    }

    private static RemoteViews buildViews(Context context, JSONObject snap, int rowLimit) {
        boolean ready = snap.optBoolean("ready", false);
        int accent = PersonaWidgets.color(context, R.color.persona_accent);
        int muted = PersonaWidgets.color(context, R.color.persona_muted);
        int bad = PersonaWidgets.color(context, R.color.persona_bad);
        int ok = PersonaWidgets.color(context, R.color.persona_ok);

        RemoteViews views = new RemoteViews(context.getPackageName(), R.layout.widget_habits);
        int done = snap.optInt("habitsDone", 0);
        int total = snap.optInt("habitsTotal", 0);
        JSONArray habits = PersonaWidgets.array(snap, "habits");
        int habitCount = habits.length();
        int visibleCount = Math.min(rowLimit, habitCount);
        int more = Math.max(0, total - visibleCount);
        String countText;
        if (!ready) {
            countText = "Not set up yet";
        } else if (total == 0) {
            countText = "No active habits";
        } else {
            countText = done + " of " + total + " done";
            if (more > 0) {
                countText += " · +" + more + " more";
            }
        }
        views.setTextViewText(R.id.widget_habits_count, countText);
        int percent = ready && total > 0 ? (int) Math.round(done * 100.0 / total) : 0;
        if (ready && total > 0) {
            views.setViewVisibility(R.id.widget_habits_progress, View.VISIBLE);
            views.setProgressBar(R.id.widget_habits_progress, 100, Math.max(0, Math.min(100, percent)), false);
        } else {
            views.setViewVisibility(R.id.widget_habits_progress, View.GONE);
        }

        views.removeAllViews(R.id.widget_habits_container);
        if (!ready || habitCount == 0) {
            views.setViewVisibility(R.id.widget_habits_container, View.GONE);
            views.setViewVisibility(R.id.widget_habits_empty, View.VISIBLE);
            views.setTextViewText(
                    R.id.widget_habits_empty,
                    ready ? "No active habits yet — add one in Persona." : "Open Persona to set up your habits.");
        } else {
            views.setViewVisibility(R.id.widget_habits_container, View.VISIBLE);
            views.setViewVisibility(R.id.widget_habits_empty, View.GONE);
            for (int i = 0; i < habitCount && i < rowLimit; i++) {
                JSONObject habit = PersonaWidgets.objectAt(habits, i);
                if (habit == null) {
                    continue;
                }
                long id = habit.optLong("id", 0);
                if (id <= 0) {
                    continue;
                }
                String state = habit.optString("state", "todo");
                RemoteViews row = new RemoteViews(context.getPackageName(), R.layout.widget_habit_row);
                row.setTextViewText(R.id.widget_habit_name, habit.optString("name", "Untitled habit"));
                row.setTextViewText(R.id.widget_habit_meta, habit.optString("meta", ""));
                row.setTextViewText(R.id.widget_habit_check, habit.optString("symbol", "○"));
                int checkColor;
                switch (state) {
                    case "done":
                        checkColor = ok;
                        break;
                    case "partial":
                    case "slipped":
                        checkColor = state.equals("slipped") ? bad : accent;
                        break;
                    default:
                        checkColor = muted;
                        break;
                }
                row.setTextColor(R.id.widget_habit_check, checkColor);
                int dotColor = PersonaWidgets.parseColor(
                        habit.optString("color", ""),
                        PersonaWidgets.color(context, R.color.persona_ok));
                row.setTextColor(R.id.widget_habit_dot, dotColor);
                row.setTextColor(R.id.widget_habit_meta, state.equals("slipped") ? bad : muted);
                row.setOnClickPendingIntent(
                        R.id.widget_habit_check,
                        PersonaWidgets.actionIntent(
                                context, PersonaWidgets.ACTION_TOGGLE_HABIT, id));
                row.setOnClickPendingIntent(
                        R.id.widget_habit_row_root,
                        PersonaWidgets.openAppIntent(
                                context, PersonaWidgets.WIDGET_ACTION_OPEN_HABITS, 4201));
                views.addView(R.id.widget_habits_container, row);
            }
        }

        android.app.PendingIntent openHabits = PersonaWidgets.openAppIntent(
                context, PersonaWidgets.WIDGET_ACTION_OPEN_HABITS, 4200);
        views.setOnClickPendingIntent(R.id.widget_habits_root, openHabits);
        views.setOnClickPendingIntent(R.id.widget_habits_header, openHabits);
        views.setOnClickPendingIntent(R.id.widget_habits_open, openHabits);
        return views;
    }
}
