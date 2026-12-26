package app.europa;

import android.content.Context;
import android.content.SharedPreferences;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;

/** Talks to Europa on the computer with the music. */
final class Net {
    static final class Reply { int status; byte[] body = new byte[0]; String type; String text() { return new String(body, StandardCharsets.UTF_8); } }

    static SharedPreferences prefs(Context c) { return c.getSharedPreferences("europa", 0); }
    static String url(Context c) { return prefs(c).getString("url", ""); }
    static String key(Context c) { return prefs(c).getString("key", ""); }
    static String audio(Context c, String id) { return url(c) + "/api/audio?id=" + id; }

    static HttpURLConnection open(String url, String key, String method) throws IOException {
        HttpURLConnection h = (HttpURLConnection) new URL(url).openConnection();
        h.setConnectTimeout(8000); h.setReadTimeout(60000); h.setRequestMethod(method); h.setInstanceFollowRedirects(false);
        h.setRequestProperty("Authorization", "Bearer " + key);
        return h;
    }

    /** Asks for something. When the computer can't be reached the status is 0. */
    static Reply ask(String url, String key, String method, String body) {
        Reply r = new Reply();
        HttpURLConnection h = null;
        try {
            h = open(url, key, method);
            if (!method.equals("GET")) {
                byte[] b = body.getBytes(StandardCharsets.UTF_8);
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

    static Reply api(Context c, String method, String path, String body) { return ask(url(c) + "/" + path, key(c), method, body); }

    static long copy(InputStream in, OutputStream out) throws IOException {
        byte[] b = new byte[65536]; long all = 0;
        for (int n; (n = in.read(b)) > 0; all += n) out.write(b, 0, n);
        in.close(); return all;
    }
}
