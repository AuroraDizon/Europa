package app.europa;

import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.Intent;
import android.graphics.Insets;
import android.net.Uri;
import android.os.*;
import android.view.*;
import android.webkit.*;
import android.widget.FrameLayout;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import org.json.*;

/** The screen: the same pages as on the computer, kept in the app. They ask for everything through Bridge. */
public final class Main extends Activity {
    private static final String HOME = "https://europa.invalid/"; // a name that can't exist: every request is answered here
    private WebView web; private volatile int depth; private final ExecutorService net = Executors.newFixedThreadPool(4); private Player player;

    @SuppressLint("SetJavaScriptEnabled")
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b); player = Player.get(this); invited(getIntent());
        if ((getApplicationInfo().flags & android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE) != 0) WebView.setWebContentsDebuggingEnabled(true); // only in test builds: TEST=1 bash android/build.sh
        FrameLayout root = new FrameLayout(this); root.setBackgroundColor(0xFF04050C); web = new WebView(this); web.setBackgroundColor(0xFF04050C); root.addView(web); setContentView(root);
        if (Build.VERSION.SDK_INT >= 30) { getWindow().setDecorFitsSystemWindows(false); root.setOnApplyWindowInsetsListener((v, w) -> { Insets i = w.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime()); v.setPadding(i.left, i.top, i.right, i.bottom); return WindowInsets.CONSUMED; }); }
        WebSettings s = web.getSettings(); s.setJavaScriptEnabled(true); s.setDomStorageEnabled(true); s.setAllowFileAccess(false); s.setAllowContentAccess(false); s.setTextZoom(100); web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        web.addJavascriptInterface(new Bridge(), "EuropaAndroid");
        web.setWebViewClient(new WebViewClient() {
            @Override public WebResourceResponse shouldInterceptRequest(WebView v, WebResourceRequest r) { return answer(r.getUrl()); }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) { if (r.getUrl().toString().startsWith(HOME)) return false; try { startActivity(new Intent(Intent.ACTION_VIEW, r.getUrl())); } catch (RuntimeException ignored) { } return true; }
            @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) { recreate(); return true; }
        });
        live.start();
        web.setWebChromeClient(new WebChromeClient() {
            @Override public boolean onShowFileChooser(WebView v, ValueCallback<Uri[]> done, FileChooserParams p) { // a picture for the profile
                if (picked != null) picked.onReceiveValue(null); picked = done; try { startActivityForResult(p.createIntent(), 14); return true; } catch (RuntimeException e) { picked = null; return false; }
            } // only our own page, only the camera, and only while a code is scanned
            @Override public void onPermissionRequest(PermissionRequest r) {
                if (!HOME.startsWith(r.getOrigin().toString()) || !Arrays.equals(r.getResources(), new String[]{PermissionRequest.RESOURCE_VIDEO_CAPTURE})) { r.deny(); return; }
                if (checkSelfPermission(android.Manifest.permission.CAMERA) == android.content.pm.PackageManager.PERMISSION_GRANTED) r.grant(r.getResources());
                else { if (camera != null) camera.deny(); camera = r; requestPermissions(new String[]{android.Manifest.permission.CAMERA}, 12); }
            }
        });
        player.watcher = this::event; web.loadUrl(HOME + "index.html"); Kept.resume(getApplicationContext(), this::event);
    }

    private static WebResourceResponse none() { return new WebResourceResponse("text/plain", "utf-8", 404, "Not found", Collections.emptyMap(), new ByteArrayInputStream(new byte[0])); }
    private WebResourceResponse answer(Uri u) {
        String p = u.getPath() == null ? "" : u.getPath().substring(Math.min(1, u.getPath().length()));
        if (!u.toString().startsWith(HOME)) return none();
        if (p.equals("api/cover") || p.equals("api/thumb") || p.equals("api/friends/pic") || p.equals("api/friends/cover")) {
            String id = u.getQueryParameter("id"); boolean home = Net.here(this) && (!p.equals("api/cover") || id != null && id.matches("[pr]_.*")); if (id == null) return none(); if (Phone.is(id)) { byte[] b = Phone.picture(this, id, "small".equals(u.getQueryParameter("s")) ? 288 : 900); return b == null ? none() : new WebResourceResponse("image/jpeg", null, 200, "OK", Collections.singletonMap("Cache-Control", "max-age=3600"), new ByteArrayInputStream(b)); } File f = Kept.cover(this, id);
            Map<String, String> h = Collections.singletonMap("Cache-Control", "max-age=86400");
            try { if (f.isFile()) return new WebResourceResponse("image/jpeg", null, 200, "OK", h, new FileInputStream(f)); } catch (IOException ignored) { }
            Net.Reply r = Net.api(this, home, "GET", p + "?" + u.getEncodedQuery(), ""); return r.status == 200 ? new WebResourceResponse("image/jpeg", null, 200, "OK", h, new ByteArrayInputStream(r.body)) : none();
        }
        if (p.contains("..") || p.startsWith("api/")) return none();
        String e = p.substring(p.lastIndexOf('.') + 1), t = e.equals("js") ? "text/javascript" : e.equals("css") ? "text/css" : e.equals("html") ? "text/html" : e.equals("webp") ? "image/webp" : e.equals("png") ? "image/png" : e.equals("woff2") ? "font/woff2" : "text/plain";
        try { return new WebResourceResponse(t, "utf-8", 200, "OK", Collections.emptyMap(), getAssets().open("web/" + p)); } catch (IOException x) { return none(); }
    }

    /** Gets the new app through the engine, which has checked it, and hands it to Android. Android itself makes sure it's from the same maker. */
    private volatile int installing = -1; // which install Android may answer about; anything else isn't listened to
    private void install() {
        java.net.HttpURLConnection h = null; android.content.pm.PackageInstaller.Session s = null;
        try {
            if (!Engine.up(this)) throw new IOException(); h = Net.open(Engine.url() + "/api/update/app", Engine.key(), "GET"); h.setReadTimeout(300000); if (h.getResponseCode() != 200) throw new IOException();
            android.content.pm.PackageInstaller p = getPackageManager().getPackageInstaller(); android.content.pm.PackageInstaller.SessionParams q = new android.content.pm.PackageInstaller.SessionParams(android.content.pm.PackageInstaller.SessionParams.MODE_FULL_INSTALL); q.setAppPackageName(getPackageName());
            int id = p.createSession(q); s = p.openSession(id); long want = h.getContentLengthLong(), got; try (OutputStream o = s.openWrite("Europa.apk", 0, want)) { got = Net.copy(h.getInputStream(), o); s.fsync(o); } if (want >= 0 && got != want) throw new IOException();
            android.app.PendingIntent done = android.app.PendingIntent.getActivity(this, 9, new Intent(this, Main.class).setAction("app.europa.UPDATED"), android.app.PendingIntent.FLAG_UPDATE_CURRENT | (Build.VERSION.SDK_INT >= 31 ? android.app.PendingIntent.FLAG_MUTABLE : 0)); installing = id; s.commit(done.getIntentSender());
        } catch (IOException | RuntimeException e) { if (s != null) s.abandon(); failed("The new app couldn’t be downloaded. Try again in a moment."); } finally { if (h != null) h.disconnect(); }
    }
    /** An address and a code from a picture code, by way of the browser. The page asks before it connects anywhere. */
    private volatile String link = "";
    private boolean invited(Intent i) {
        Uri u = i == null || !Intent.ACTION_VIEW.equals(i.getAction()) || (i.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0 ? null : i.getData(); if (u == null || !"europa".equals(u.getScheme()) || !"connect".equals(u.getHost())) return false;
        String at = u.getQueryParameter("url"), code = u.getQueryParameter("code"); setIntent(new Intent(this, Main.class)); if (at == null || code == null || at.length() > 200 || code.length() > 20 || !at.matches("https?://[\\w.:\\[\\]-]+")) return false;
        try { link = new JSONObject().put("url", at).put("code", code).toString(); } catch (JSONException e) { return false; } return true;
    }
    private void failed(String why) { try { event(new JSONObject().put("kind", "updatefailed").put("text", why)); } catch (JSONException ignored) { } }
    @SuppressWarnings("deprecation") @Override protected void onNewIntent(Intent i) {
        super.onNewIntent(i); if (invited(i)) { try { event(new JSONObject().put("kind", "link")); } catch (JSONException ignored) { } return; } if (!"app.europa.UPDATED".equals(i.getAction()) || installing < 0 || i.getIntExtra(android.content.pm.PackageInstaller.EXTRA_SESSION_ID, -2) != installing) return; int st = i.getIntExtra(android.content.pm.PackageInstaller.EXTRA_STATUS, -999);
        if (st == android.content.pm.PackageInstaller.STATUS_PENDING_USER_ACTION) { Intent ask = i.getParcelableExtra(Intent.EXTRA_INTENT); if (ask != null) try { startActivity(ask); } catch (RuntimeException ignored) { } } // Android asks whether it may
        else if (st != android.content.pm.PackageInstaller.STATUS_SUCCESS && st != -999) failed("Android didn’t install the new app.");
    }

    private ValueCallback<Uri[]> picked;
    @Override protected void onActivityResult(int n, int ok, Intent i) { super.onActivityResult(n, ok, i); if (n != 14 || picked == null) return; ValueCallback<Uri[]> d = picked; picked = null; d.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(ok, i)); }

    /** What the engine tells its window: new episodes, a friend who's there, a new version. */
    private volatile java.net.HttpURLConnection line; private final Thread live = new Thread(this::listen, "engine news");
    private void listen() {
        while (!isDestroyed()) {
            if (Engine.up(this)) try {
                line = Net.open(Engine.url() + "/api/live", Engine.key(), "GET"); BufferedReader r = new BufferedReader(new InputStreamReader(line.getInputStream(), StandardCharsets.UTF_8)); String name = ""; tellLive("ready", "{}");
                for (String l; !isDestroyed() && (l = r.readLine()) != null; ) if (l.startsWith("event: ")) name = l.substring(7); else if (l.startsWith("data: ")) tellLive(name, l.substring(6));
            } catch (IOException | RuntimeException ignored) { } finally { if (line != null) line.disconnect(); }
            try { Thread.sleep(3000); } catch (InterruptedException e) { return; }
        }
    }
    private void tellLive(String name, String data) { try { event(new JSONObject().put("kind", "live").put("name", name).put("data", new JSONTokener(data).nextValue())); } catch (JSONException ignored) { } }

    private PermissionRequest camera;
    @Override public void onRequestPermissionsResult(int n, String[] p, int[] r) {
        super.onRequestPermissionsResult(n, p, r); if (n == 13) { try { event(new JSONObject().put("kind", "phone").put("ok", Phone.allowed(this))); } catch (JSONException ignored) { } return; } if (n != 12 || camera == null) return; PermissionRequest c = camera; camera = null;
        if (r.length > 0 && r[0] == android.content.pm.PackageManager.PERMISSION_GRANTED) c.grant(c.getResources()); else c.deny();
    }

    void event(JSONObject o) { run("window.europaEvent&&europaEvent(" + safe(o.toString()) + ")"); }
    private void run(String js) { runOnUiThread(() -> { if (!isDestroyed()) web.evaluateJavascript(js, null); }); }
    private static String safe(String json) { return json.replace("\u2028", "\\u2028").replace("\u2029", "\\u2029"); }

    private final class Bridge {
        private void ui(Runnable r) { runOnUiThread(r); }
        private void answer(int id, Net.Reply r) { run("europaReply(" + id + "," + r.status + "," + safe(JSONObject.quote(r.text())) + ")"); }
        @JavascriptInterface public void call(int id, String method, String path, String body) { net.execute(() -> answer(id, Net.api(Main.this, method, path, body))); }
        /** The same, but says who's asked: Europa on this phone, or the computer. */
        @JavascriptInterface public void callAt(int id, boolean home, String method, String path, String body) { net.execute(() -> answer(id, Net.api(Main.this, home, method, path, body))); }
        @JavascriptInterface public void sendAt(int id, boolean home, String path, String base64) { net.execute(() -> answer(id, Net.api(Main.this, home, "POST", path, android.util.Base64.decode(base64, 0)))); }
        @JavascriptInterface public void here(boolean on) { Net.prefs(Main.this).edit().putBoolean("here", on).commit(); }
        @JavascriptInterface public void pair(int id, String url, String code) {
            net.execute(() -> {
                Net.Reply r = new Net.Reply();
                try {
                    String name = Build.MODEL.toLowerCase(Locale.ROOT).startsWith(Build.MANUFACTURER.toLowerCase(Locale.ROOT)) ? Build.MODEL : Build.MANUFACTURER + " " + Build.MODEL;
                    r = Net.ask(url + "/api/pair", "", "POST", new JSONObject().put("code", code).put("name", name).toString());
                    if (r.status == 200) {
                        JSONObject got = new JSONObject(r.text()); boolean own = false; String note = "";
                        if (got.optBoolean("full")) { Net.Reply a = Net.api(Main.this, true, "POST", "api/far/adopt", new JSONObject().put("url", url).put("key", got.getString("key")).put("name", got.optString("name")).toString()); own = a.status == 200; if (!own) try { note = new JSONObject(a.text()).optString("error"); } catch (JSONException ignored) { } }
                        else if (Net.own(Main.this)) Net.api(Main.this, true, "POST", "api/far/forget", "{}");
                        Net.prefs(Main.this).edit().putString("url", url).putString("key", got.getString("key")).putBoolean("own", own).commit(); r.body = new JSONObject().put("own", own).put("note", note).toString().getBytes(StandardCharsets.UTF_8);
                    }
                } catch (JSONException e) { r.status = 500; }
                answer(id, r);
            });
        }
        @JavascriptInterface public String connection() { try { return new JSONObject().put("url", Net.url(Main.this)).put("own", Net.own(Main.this)).toString(); } catch (JSONException e) { return "{}"; } }
        @JavascriptInterface public String link() { String l = link; link = ""; return l; }
        @JavascriptInterface public void moved(boolean elsewhere) { ui(() -> { if (elsewhere) { player.forget(); Kept.clear(Main.this); } web.reload(); }); }
        @JavascriptInterface public void forget() { boolean own = Net.own(Main.this); Net.prefs(Main.this).edit().remove("url").remove("key").remove("own").commit(); if (own) Net.api(getApplicationContext(), true, "POST", "api/far/forget", "{}"); } // the engine keeps its copy of the podcasts, stations and videos
        @JavascriptInterface public void leave() { forget(); ui(() -> { player.forget(); Kept.clear(Main.this); web.reload(); }); }
        @JavascriptInterface public void update() { net.execute(Main.this::install); }
        @JavascriptInterface public String version() { try { return getPackageManager().getPackageInfo(getPackageName(), 0).versionName; } catch (Exception e) { return ""; } }
        @JavascriptInterface public void depth(int n) { depth = n; }

        @JavascriptInterface public void setQueue(String q, int i, boolean play, int pos) { ui(() -> { try { player.set(new JSONArray(q), i, play, pos); } catch (JSONException ignored) { } }); }
        @JavascriptInterface public void changeQueue(String q, int i) { ui(() -> { try { player.change(new JSONArray(q), i); } catch (JSONException ignored) { } }); }
        @JavascriptInterface public void play() { ui(player::play); }
        @JavascriptInterface public void pause() { ui(player::pause); }
        @JavascriptInterface public void go(int i) { ui(() -> player.go(i)); }
        @JavascriptInterface public void seek(int ms) { ui(() -> player.seek(ms)); }
        @JavascriptInterface public void speed(float v) { ui(() -> player.speed(v)); }
        @JavascriptInterface public void order(boolean on, String ids) { ui(() -> { try { player.order(on, new JSONArray(ids)); } catch (JSONException ignored) { } }); }
        @JavascriptInterface public void look(String ice, String deep) { ui(() -> { try { Net.prefs(Main.this).edit().putInt("ice", android.graphics.Color.parseColor(ice)).putInt("deep", android.graphics.Color.parseColor(deep)).apply(); Widget.update(Main.this); } catch (IllegalArgumentException ignored) { } }); }
        @JavascriptInterface public boolean widget() { android.appwidget.AppWidgetManager m = android.appwidget.AppWidgetManager.getInstance(Main.this); if (!m.isRequestPinAppWidgetSupported()) return false; return m.requestPinAppWidget(new android.content.ComponentName(Main.this, Widget.class), null, null); }
        @JavascriptInterface public void repeat(String m) { ui(() -> player.repeat(m)); }
        @JavascriptInterface public void boost(double v) { ui(() -> player.boost(v)); }
        @JavascriptInterface public void eq(boolean on, String g) { ui(() -> { try { player.eq(on, new JSONArray(g)); } catch (JSONException ignored) { } }); }
        @JavascriptInterface public String state() throws Exception { FutureTask<String> f = new FutureTask<>(() -> player.state(true).toString()); ui(f); return f.get(); }

        // the phone's own music
        @JavascriptInterface public boolean phoneAllowed() { return Phone.allowed(Main.this); }
        @JavascriptInterface public void phoneAsk() { ui(() -> requestPermissions(new String[]{Phone.permission()}, 13)); }
        @JavascriptInterface public void phoneSettings() { ui(() -> { try { startActivity(new Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", getPackageName(), null))); } catch (RuntimeException ignored) { } }); }
        @JavascriptInterface public void phoneSongs(int id) { net.execute(() -> { Net.Reply r = new Net.Reply(); r.status = 200; r.body = Phone.songs(Main.this).toString().getBytes(StandardCharsets.UTF_8); answer(id, r); }); }
        @JavascriptInterface public String phoneHeard() { return Phone.heard(Main.this); }
        @JavascriptInterface public String phoneProgress() { return Phone.progress(Main.this); }
        @JavascriptInterface public void phoneRestart(String ids) { try { Phone.restart(Main.this, new JSONArray(ids)); } catch (JSONException ignored) { } }
        /** Written before it returns, so that two changes in a row can't pass each other. */
        @JavascriptInterface public void save(String name, String text) { Kept.store(Main.this, name, text); }

        @JavascriptInterface public String kept() { return Kept.list(Main.this).toString(); }
        @JavascriptInterface public void keep(String songs) { try { JSONArray a = new JSONArray(songs); List<String> l = new ArrayList<>(); for (int i = 0; i < a.length(); i++) l.add(a.getJSONObject(i).getString("id")); Kept.keep(getApplicationContext(), l, Main.this::event); } catch (JSONException ignored) { } }
        @JavascriptInterface public void unkeep(String ids) { try { JSONArray a = new JSONArray(ids); List<String> l = new ArrayList<>(); for (int i = 0; i < a.length(); i++) l.add(a.getString(i)); Kept.remove(Main.this, l); } catch (JSONException ignored) { } }
        @JavascriptInterface public void store(String name, String text) { net.execute(() -> Kept.store(Main.this, name, text)); }
        @JavascriptInterface public String stored(String name) { return Kept.stored(Main.this, name); }
    }

    @Override protected void onStart() { super.onStart(); player.watcher = this::event; web.onResume(); event(player.state(false)); player.send(); try { event(new JSONObject().put("kind", "shown")); } catch (JSONException ignored) { } }
    @Override protected void onStop() { super.onStop(); web.onPause(); } // the moon rests; the music doesn't
    @Override protected void onDestroy() { if (isFinishing()) player.watcher = null; live.interrupt(); java.net.HttpURLConnection l = line; if (l != null) new Thread(l::disconnect).start(); net.shutdown(); web.destroy(); super.onDestroy(); }
    @SuppressWarnings("deprecation") @Override public void onBackPressed() { if (depth > 0) try { event(new JSONObject().put("kind", "back")); } catch (JSONException ignored) { } else moveTaskToBack(true); }
}
