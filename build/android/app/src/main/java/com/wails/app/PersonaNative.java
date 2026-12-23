package com.wails.app;

/**
 * Static JNI entry points implemented by the shared Go library for headless
 * Android home-screen widget work. Widgets never duplicate Persona's task,
 * habit or journal logic in Java: they call these functions, which reuse the
 * same Go services/database as the app.
 */
public final class PersonaNative {
    static {
        System.loadLibrary("wails");
    }

    private PersonaNative() {
    }

    /** Returns a JSON widget snapshot computed from the Persona database. */
    public static native String widgetSnapshot(String filesDir, String today);

    /**
     * Applies a widget action JSON ({"action":"complete_task","id":1,
     * "today":"YYYY-MM-DD"}) and returns {"ok":bool,"error":".","snapshot":{...}}.
     */
    public static native String widgetAction(String filesDir, String actionJson);
}
