package com.wails.app;

import android.content.Context;
import android.content.Intent;
import android.net.Uri;

import java.util.Locale;

/**
 * Helpers for opening external http(s) links safely in the system browser.
 * Only http/https URLs with a non-empty host are accepted; every other scheme
 * (javascript:, file:, content:, intent:, data:, ...) is rejected.
 */
final class ExternalLinks {
    private static final int MAX_URL_LENGTH = 2048;

    private ExternalLinks() {
    }

    /** Parse and validate an http/https URL, returning null when unsafe. */
    static Uri parseSafeHttpUri(String raw) {
        if (raw == null) return null;
        String url = raw.trim();
        if (url.isEmpty() || url.length() > MAX_URL_LENGTH) return null;
        Uri uri;
        try {
            uri = Uri.parse(url);
        } catch (Exception e) {
            return null;
        }
        if (uri == null) return null;
        String scheme = uri.getScheme();
        if (scheme == null) return null;
        scheme = scheme.toLowerCase(Locale.ROOT);
        if (!scheme.equals("http") && !scheme.equals("https")) return null;
        String host = uri.getHost();
        if (host == null || host.isEmpty()) return null;
        return uri;
    }

    /** Open an http/https URL in the system browser. Returns true when launched. */
    static boolean openHttpUrl(Context context, String raw) {
        Uri uri = parseSafeHttpUri(raw);
        if (uri == null || context == null) return false;
        try {
            Intent view = new Intent(Intent.ACTION_VIEW, uri);
            view.addCategory(Intent.CATEGORY_BROWSABLE);
            view.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
            context.startActivity(view);
            return true;
        } catch (Exception e) {
            return false;
        }
    }
}
