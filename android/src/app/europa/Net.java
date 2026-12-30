package app.europa;

import android.content.Context;
import android.content.SharedPreferences;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;

/** Talks to Europa: on the computer with the music, or the one that runs on this phone. */
final class Net {
    static final class Reply { int status; byte[] body = new byte[0]; String type; String text() { return new String(body, StandardCharsets.UTF_8); } }

    static SharedPreferences prefs(Context c) { return c.getSharedPreferences("europa", 0); }
    static String url(Context c) { return prefs(c).getString("url", ""); }
    static String key(Context c) { return prefs(c).getString("key", ""); }
    /** Whether podcasts, radio, videos and friends are the phone's own now, and not the computer's. */
    static boolean here(Context c) { return url(c).isEmpty() || own(c) || prefs(c).getBoolean("here", false); }
    /** Whether the computer is the home of this phone's owner: then the engine here keeps a copy of all that's theirs, and passes changes on. */
    static boolean own(Context c) { return prefs(c).getBoolean("own", false); }
    static String audio(String base, String id) { String[] f = id.split("_"); return id.startsWith("f_") && f.length == 3 ? base + "/api/friends/audio?f=" + f[1] + "&id=" + f[2] : base + "/api/audio?id=" + id; }

    /** What opens the door: a key for another computer, and what a window would send for the engine on this phone. */
    static Map<String, String> headers(String key) {
        Map<String, String> h = new HashMap<>(); String[] k = key.split(":"); if (!key.startsWith("engine:")) { h.put("Authorization", "Bearer " + key); return h; }
        h.put("Cookie", "europa_" + k[1] + "=" + k[2]); h.put("Origin", "http://127.0.0.1:" + k[1]); return h;
    }

    static HttpURLConnection open(String url, String key, String method) throws IOException {
        HttpURLConnection h = (HttpURLConnection) new URL(url).openConnection();
        h.setConnectTimeout(8000); h.setReadTimeout(60000); h.setRequestMethod(method); h.setInstanceFollowRedirects(false);
        for (Map.Entry<String, String> x : headers(key).entrySet()) h.setRequestProperty(x.getKey(), x.getValue());
        return h;
    }

    /** Asks for something. When the computer can't be reached the status is 0. */
    static Reply ask(String url, String key, String method, String body) { return ask(url, key, method, body.getBytes(StandardCharsets.UTF_8)); }
    static Reply ask(String url, String key, String method, byte[] b) {
        Reply r = new Reply();
        HttpURLConnection h = null;
        try {
            h = open(url, key, method);
            if (!method.equals("GET")) {
                h.setDoOutput(true); h.setFixedLengthStreamingMode(b.length); h.setRequestProperty("Content-Type", "application/json");
                try (OutputStream o = h.getOutputStream()) { o.write(b); }
            }
            int s = h.getResponseCode(); r.type = h.getContentType();
            InputStream in = s >= 400 ? h.getErrorStream() : h.getInputStream();
            if (in != null) { ByteArrayOutputStream o = new ByteArrayOutputStream(); copy(in, o); r.body = o.toByteArray(); }
            r.status = s;
        } catch (IOException | RuntimeException e) { r.status = 0; } finally { if (h != null) h.disconnect(); }
        return r;
    }

    static Reply api(Context c, boolean home, String method, String path, String body) { return api(c, home, method, path, body.getBytes(StandardCharsets.UTF_8)); }
    static Reply api(Context c, boolean home, String method, String path, byte[] body) { if (!home) return ask(url(c) + "/" + path, key(c), method, body); return Engine.up(c) ? ask(Engine.url() + "/" + path, Engine.key(), method, body) : new Reply(); }
    static Reply api(Context c, String method, String path, String body) { return ask(url(c) + "/" + path, key(c), method, body); }

    static long copy(InputStream in, OutputStream out) throws IOException {
        byte[] b = new byte[65536]; long all = 0;
        for (int n; (n = in.read(b)) > 0; all += n) out.write(b, 0, n);
        in.close(); return all;
    }
}
