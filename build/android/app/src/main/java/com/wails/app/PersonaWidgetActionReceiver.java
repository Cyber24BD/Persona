package com.wails.app;

import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;

/** Handles quick check-off actions sent from home-screen widgets. */
public class PersonaWidgetActionReceiver extends BroadcastReceiver {
    @Override
    public void onReceive(Context context, Intent intent) {
        if (context == null || intent == null) {
            return;
        }
        final PendingResult pending = goAsync();
        final Context appCtx = context.getApplicationContext();
        final Intent actionIntent = new Intent(intent);
        PersonaWidgets.EXECUTOR.execute(() -> {
            try {
                PersonaWidgets.performWidgetAction(appCtx, actionIntent);
            } finally {
                try {
                    pending.finish();
                } catch (Exception ignored) {
                }
            }
        });
    }
}
