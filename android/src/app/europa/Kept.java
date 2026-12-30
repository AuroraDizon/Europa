package app.europa;

import android.content.Context;
import java.io.*;
import java.net.HttpURLConnection;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import org.json.*;

/** Songs kept on this phone, so that they play without a connection. */
final class Kept {
    interface Told { void tell(JSONObject o); }
    private static final ExecutorService one = Executors.newSingleThreadExecutor();
    private static final LinkedHashSet<String> waiting = new LinkedHashSet<>();

    static File dir(Context c) { File d = new File(c.getFilesDir(), "kept"); d.mkdirs(); return d; }
    static File song(Context c, String id) { return new File(dir(c), clean(id)); }
    static File cover(Context c, String id) { return new File(dir(c), clean(id) + ".jpg"); }
    static boolean has(Context c, String id) { return song(c, id).isFile(); }
    private static String clean(String id) { return id.replaceAll("[^a-z0-9]", ""); }

    static JSONArray list(Context c) {
        JSONArray a = new JSONArray(); File[] all = dir(c).listFiles();
        if (all != null) for (File f : all) if (!f.getName().contains(".")) a.put(f.getName());
        return a;
    }

    static void keep(Context c, List<String> ids, Told told) {
        synchronized (waiting) { waiting.addAll(ids); save(c); }
        next(c, told);
    }

    /** Goes on with what wasn't finished last time. */
    static void resume(Context c, Told told) {
        try { JSONArray a = new JSONArray(Net.prefs(c).getString("waiting", "[]")); synchronized (waiting) { for (int i = 0; i < a.length(); i++) waiting.add(a.getString(i)); } } catch (JSONException ignored) { }
        next(c, told);
    }
    private static void save(Context c) { Net.prefs(c).edit().putString("waiting", new JSONArray(waiting).toString()).apply(); }

    private static void next(Context c, Told told) {
        one.execute(() -> {
            while (true) {
                String id; int left;
                synchronized (waiting) { if (waiting.isEmpty()) return; id = waiting.iterator().next(); left = waiting.size() - 1; }
                String bad = has(c, id) ? null : fetch(c, id);
                if (bad != null && bad.isEmpty()) { say(told, "keepfailed", id, left, "The connection was lost. The rest is copied the next time you open Europa."); return; }
                synchronized (waiting) { waiting.remove(id); save(c); }
                if (bad == null) say(told, "kept", id, left, ""); else say(told, "keepfailed", id, left, bad);
            }
        });
    }
    private static void say(Told t, String kind, String id, int left, String text) { try { t.tell(new JSONObject().put("kind", kind).put("id", id).put("left", left).put("text", text)); } catch (JSONException ignored) { } }

    /** Gives nothing when it went well, "" when there's no connection, or what's wrong. */
    private static String fetch(Context c, String id) {
        File part = new File(dir(c), clean(id) + ".part"); HttpURLConnection h = null;
        try {
            boolean home = id.startsWith("p_") && Net.here(c); if (home && !Engine.up(c)) return "";
            h = Net.open(Net.audio(home ? Engine.url() : Net.url(c), id), home ? Engine.key() : Net.key(c), "GET"); int s = h.getResponseCode();
            if (s != 200) return s == 401 ? "" : "A song couldn’t be copied.";
            long want = h.getContentLengthLong(), got;
            if (want > 0 && want > dir(c).getUsableSpace() - (200L << 20)) return "This phone is almost full.";
            try (OutputStream o = new FileOutputStream(part)) { got = Net.copy(h.getInputStream(), o); }
            if (want >= 0 && got != want) return "";
            Net.Reply r = Net.api(c, home, "GET", "api/cover?s=small&id=" + id, "");
            if (r.status == 200) try (OutputStream o = new FileOutputStream(cover(c, id))) { o.write(r.body); }
            synchronized (waiting) { if (!waiting.contains(id)) return null; } // it was taken off the list meanwhile
            return part.renameTo(song(c, id)) ? null : "A song couldn’t be saved.";
        } catch (IOException e) { return dir(c).getUsableSpace() < (50L << 20) ? "This phone is full." : ""; } finally { part.delete(); if (h != null) h.disconnect(); }
    }

    static void remove(Context c, List<String> ids) {
        synchronized (waiting) { waiting.removeAll(ids); save(c); }
        for (String id : ids) { song(c, id).delete(); cover(c, id).delete(); }
    }
    static void clear(Context c) {
        synchronized (waiting) { waiting.clear(); save(c); }
        File[] all = dir(c).listFiles(); if (all != null) for (File f : all) f.delete();
        new File(c.getFilesDir(), "library").delete();
    }

    static synchronized void store(Context c, String name, String text) {
        File f = new File(c.getFilesDir(), clean(name)), t = new File(c.getFilesDir(), clean(name) + ".new");
        try (OutputStream o = new FileOutputStream(t)) { o.write(text.getBytes(StandardCharsets.UTF_8)); } catch (IOException e) { return; }
        t.renameTo(f);
    }
    static String stored(Context c, String name) {
        try { ByteArrayOutputStream o = new ByteArrayOutputStream(); Net.copy(new FileInputStream(new File(c.getFilesDir(), clean(name))), o); return new String(o.toByteArray(), StandardCharsets.UTF_8); } catch (IOException e) { return ""; }
    }
}
