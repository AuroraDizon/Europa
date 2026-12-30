package app.europa;

import android.content.*;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.graphics.*;
import android.media.MediaMetadataRetriever;
import android.net.Uri;
import android.os.Build;
import android.provider.MediaStore;
import android.util.Size;
import java.io.*;
import java.security.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.*;

/** The music that's on this phone already, as Android lists it. It needs no computer. These songs' IDs start with m_. */
final class Phone {
    private static Map<String, Long> where; // a song's ID, and Android's number for it

    static boolean is(String id) { return id.startsWith("m_"); }
    static String permission() { return Build.VERSION.SDK_INT >= 33 ? "android.permission.READ_MEDIA_AUDIO" : android.Manifest.permission.READ_EXTERNAL_STORAGE; }
    static boolean allowed(Context c) { return c.checkSelfPermission(permission()) == PackageManager.PERMISSION_GRANTED; }

    /** Android's own numbers can change when it reads a card again, so the ID is made from the file's place. */
    private static String id(String path) {
        try { byte[] h = MessageDigest.getInstance("SHA-256").digest(path.getBytes(StandardCharsets.UTF_8)); StringBuilder s = new StringBuilder("m_"); for (int i = 0; i < 8; i++) s.append(String.format(Locale.ROOT, "%02x", h[i])); return s.toString(); } catch (NoSuchAlgorithmException e) { throw new IllegalStateException(e); }
    }
    private static String text(Cursor q, String column) { int i = q.getColumnIndex(column); String s = i < 0 ? null : q.getString(i); return s == null || s.equals("<unknown>") ? "" : s.trim(); }
    private static int number(Cursor q, String column) { int i = q.getColumnIndex(column); return i < 0 ? 0 : q.getInt(i); }

    /** All songs and audiobooks, in the same form as the computer's library. Ringtones and alarms aren't among them. */
    static synchronized JSONArray songs(Context c) {
        JSONArray all = new JSONArray(); Map<String, Long> found = new HashMap<>(); if (!allowed(c)) { where = null; return all; }
        List<String> want = new ArrayList<>(Arrays.asList("_id", "_data", "title", "artist", "album", "duration", "year", "track", "date_added")); String which = "is_music!=0";
        if (Build.VERSION.SDK_INT >= 29) { want.add("is_audiobook"); which += " OR is_audiobook!=0"; } if (Build.VERSION.SDK_INT >= 30) { want.add("album_artist"); want.add("genre"); want.add("bitrate"); }
        try (Cursor q = c.getContentResolver().query(MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, want.toArray(new String[0]), which, null, "_data")) {
            while (q != null && q.moveToNext()) {
                String path = text(q, "_data"), name = path.substring(path.lastIndexOf('/') + 1), title = text(q, "title"), album = text(q, "album"), id; if (path.isEmpty()) continue; id = id(path); int dot = name.lastIndexOf('.'), track = number(q, "track");
                if (album.matches("(?i)music|downloads?|audiobooks|0") && path.endsWith("/" + album + "/" + name)) album = ""; // no album in the file: Android gives the folder's name
                found.put(id, q.getLong(0)); JSONObject o = new JSONObject().put("id", id).put("m", true).put("t", title.isEmpty() ? dot > 0 ? name.substring(0, dot) : name : title).put("f", dot > 0 ? name.substring(dot + 1).toLowerCase(Locale.ROOT) : "audio").put("c", true).put("at", number(q, "date_added"));
                some(o, "a", text(q, "artist")); some(o, "al", album); some(o, "aa", text(q, "album_artist")); some(o, "g", text(q, "genre"));
                if (number(q, "year") > 0) o.put("y", number(q, "year")); if (track % 1000 > 0) o.put("n", track % 1000); if (track >= 1000) o.put("d", track / 1000);
                if (number(q, "duration") > 0) o.put("len", number(q, "duration") / 1000.); if (number(q, "bitrate") > 0) o.put("kbps", number(q, "bitrate") / 1000); if (number(q, "is_audiobook") != 0) o.put("b", true);
                all.put(o);
            }
        } catch (JSONException | RuntimeException e) { android.util.Log.w("Europa", "The phone's songs couldn't be listed", e); }
        where = found; return all;
    }
    private static void some(JSONObject o, String k, String v) throws JSONException { if (!v.isEmpty()) o.put(k, v); }

    /** Where Android gives the song out, or null when it's gone or may not be read. */
    static synchronized Uri uri(Context c, String id) { if (where == null) songs(c); Long n = where == null ? null : where.get(id); return n == null ? null : ContentUris.withAppendedId(MediaStore.Audio.Media.EXTERNAL_CONTENT_URI, n); }

    static Bitmap cover(Context c, String id, int size) {
        Uri u = uri(c, id); if (u == null) return null;
        if (Build.VERSION.SDK_INT >= 29) try { return c.getContentResolver().loadThumbnail(u, new Size(size, size), null); } catch (IOException | RuntimeException e) { return null; }
        MediaMetadataRetriever r = new MediaMetadataRetriever();
        try {
            r.setDataSource(c, u); byte[] b = r.getEmbeddedPicture(); if (b == null) return null; BitmapFactory.Options o = new BitmapFactory.Options(); o.inJustDecodeBounds = true; BitmapFactory.decodeByteArray(b, 0, b.length, o);
            o.inSampleSize = 1; while (Math.max(o.outWidth, o.outHeight) / (o.inSampleSize * 2) >= size) o.inSampleSize *= 2; o.inJustDecodeBounds = false; return BitmapFactory.decodeByteArray(b, 0, b.length, o);
        } catch (RuntimeException e) { return null; } finally { try { r.release(); } catch (IOException | RuntimeException ignored) { } }
    }
    static byte[] picture(Context c, String id, int size) { Bitmap b = cover(c, id, size); if (b == null) return null; ByteArrayOutputStream o = new ByteArrayOutputStream(); b.compress(Bitmap.CompressFormat.JPEG, 88, o); return o.toByteArray(); }

    // ---- what was played, and how far audiobooks have been heard: for these songs the phone remembers it itself
    static synchronized void heard(Context c, String id, long at) {
        try { JSONArray a = new JSONArray(heard(c)), b = new JSONArray().put(new JSONObject().put("id", id).put("at", at)); for (int i = 0; i < a.length() && b.length() < 500; i++) b.put(a.get(i)); Net.prefs(c).edit().putString("phoneheard", b.toString()).apply(); } catch (JSONException ignored) { }
    }
    static String heard(Context c) { return Net.prefs(c).getString("phoneheard", "[]"); } // the newest first
    static String progress(Context c) { return Net.prefs(c).getString("phoneprogress", "{}"); }
    static synchronized void progress(Context c, String id, double pos, double len, boolean done) {
        try { Net.prefs(c).edit().putString("phoneprogress", new JSONObject(progress(c)).put(id, new JSONObject().put("pos", pos).put("len", len).put("at", System.currentTimeMillis() / 1000).put("done", done)).toString()).apply(); } catch (JSONException ignored) { }
    }
    static synchronized void restart(Context c, JSONArray ids) { try { JSONObject o = new JSONObject(progress(c)); for (int i = 0; i < ids.length(); i++) o.remove(ids.getString(i)); Net.prefs(c).edit().putString("phoneprogress", o.toString()).apply(); } catch (JSONException ignored) { } }
}
