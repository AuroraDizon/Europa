package app.europa;

import android.content.*;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.media.*;
import android.media.audiofx.Equalizer;
import android.media.audiofx.LoudnessEnhancer;
import android.media.session.MediaSession;
import android.media.session.PlaybackState;
import android.net.Uri;
import android.net.wifi.WifiManager;
import android.os.*;
import java.io.*;
import java.util.*;
import java.util.concurrent.*;
import org.json.*;

/** Plays the queue, also when the screen is off. Everything here happens on the main thread. */
final class Player {
    private static Player it;
    static Player get(Context c) { if (it == null) it = new Player(c.getApplicationContext()); return it; }

    interface Watcher { void state(JSONObject o); }
    final Context c; final Handler main = new Handler(Looper.getMainLooper()); final ExecutorService net = Executors.newSingleThreadExecutor();
    final MediaSession session; private final AudioManager audio; private final int sound; private final AudioFocusRequest focus; private final WifiManager.WifiLock wifi;
    Watcher watcher; private MediaPlayer now, next; private boolean ready, nextReady, wanted, resume; private int nextAt = -1, failed, from, retries;
    private JSONArray queue = new JSONArray(); int i = -1; private String repeat = "off"; private Equalizer eq; private LoudnessEnhancer up; private boolean eqOn; private JSONArray gains = new JSONArray();
    String air = ""; private boolean shuffle; private JSONArray base = new JSONArray(); private int drawn;
    Bitmap art; private String artOf = "";
    private long began, heard, last = -1; private boolean told;

    private Player(Context c) {
        this.c = c; audio = (AudioManager) c.getSystemService(Context.AUDIO_SERVICE); sound = audio.generateAudioSessionId(); boost(Net.prefs(c).getFloat("boost", 1));
        wifi = ((WifiManager) c.getSystemService(Context.WIFI_SERVICE)).createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "europa:music"); wifi.setReferenceCounted(false);
        session = new MediaSession(c, "Europa");
        session.setCallback(new MediaSession.Callback() {
            @Override public void onPlay() { play(); } @Override public void onPause() { pause(); } @Override public void onStop() { pause(); }
            @Override public void onSkipToNext() { skip(1); } @Override public void onSkipToPrevious() { back(); } @Override public void onSeekTo(long p) { seek((int) p); }
        });
        AudioAttributes how = new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build();
        focus = new AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN).setAudioAttributes(how).setOnAudioFocusChangeListener(f -> {
            if (f == AudioManager.AUDIOFOCUS_LOSS) { resume = false; pause(); }
            else if (f == AudioManager.AUDIOFOCUS_LOSS_TRANSIENT) { boolean was = wanted; pause(); resume = was; }
            else if (f == AudioManager.AUDIOFOCUS_GAIN && resume) { resume = false; play(); }
        }, main).build();
        IntentFilter unplugged = new IntentFilter(AudioManager.ACTION_AUDIO_BECOMING_NOISY); // headphones pulled out
        BroadcastReceiver r = new BroadcastReceiver() { @Override public void onReceive(Context x, Intent y) { resume = false; pause(); } };
        if (Build.VERSION.SDK_INT >= 33) c.registerReceiver(r, unplugged, Context.RECEIVER_NOT_EXPORTED); else c.registerReceiver(r, unplugged);
        try { JSONObject o = new JSONObject(Net.prefs(c).getString("player", "{}")); queue = o.optJSONArray("queue") == null ? new JSONArray() : o.getJSONArray("queue"); i = o.optInt("i", -1); from = o.optInt("pos"); repeat = o.optString("repeat", "off"); shuffle = o.optBoolean("shuffle"); if (o.optJSONArray("base") != null) base = o.getJSONArray("base"); if (i >= queue.length()) i = -1; } catch (JSONException ignored) { }
        main.postDelayed(this::tick, 1000); send();
    }

    JSONObject song() { return i >= 0 && i < queue.length() ? queue.optJSONObject(i) : null; }
    boolean playing() { return wanted; }
    int pos() { try { return now != null && ready ? now.getCurrentPosition() : from; } catch (IllegalStateException e) { return from; } }
    int length() { int d = 0; try { if (now != null && ready) d = now.getDuration(); } catch (IllegalStateException ignored) { } JSONObject s = song(); return d > 0 ? d : s == null ? 0 : s.optInt("len"); }

    void set(JSONArray q, int at, boolean start, int pos) { queue = q; i = at; failed = 0; wanted = start; load(pos); }
    void change(JSONArray q, int at) { String was = id(i); queue = q; i = at; dropNext(); if (song() == null) { wanted = false; stop(now); now = null; ready = false; from = 0; } else if (!id(i).equals(was)) { load(0); return; } keep(); tell(); prepareNext(); }
    private String id(int k) { JSONObject s = k >= 0 && k < queue.length() ? queue.optJSONObject(k) : null; return s == null ? "" : s.optString("id"); }

    /** An episode, a station or a friend's song that comes from Europa on this phone. */
    private static boolean home(JSONObject s) { return s != null && s.optBoolean("h"); }
    private MediaPlayer make(JSONObject s) throws IOException {
        String id = s.optString("id"); if (home(s) && !Engine.ready() && !Kept.has(c, id)) throw new IOException();
        MediaPlayer m = new MediaPlayer(); m.setAudioSessionId(sound); m.setWakeMode(c, PowerManager.PARTIAL_WAKE_LOCK);
        m.setAudioAttributes(new AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_MUSIC).build());
        if (Phone.is(id)) { Uri u = Phone.uri(c, id); if (u == null) throw new IOException(); m.setDataSource(c, u); }
        else if (Kept.has(c, id)) try (FileInputStream f = new FileInputStream(Kept.song(c, id))) { m.setDataSource(f.getFD()); }
        else m.setDataSource(c, Uri.parse(Net.audio(home(s) ? Engine.url() : Net.url(c), id)), Net.headers(home(s) ? Engine.key() : Net.key(c)));
        m.setOnErrorListener((x, a, b) -> { if (x == now) broken(); else if (x == next) dropNext(); else x.release(); return true; });
        m.setOnCompletionListener(x -> { if (x == now) over(); });
        return m;
    }
    private static void stop(MediaPlayer m) { if (m != null) { m.setOnCompletionListener(null); m.setOnErrorListener(null); try { m.release(); } catch (RuntimeException ignored) { } } }
    private void dropNext() { if (next != null) { try { if (now != null) now.setNextMediaPlayer(null); } catch (RuntimeException ignored) { } stop(next); } next = null; nextReady = false; nextAt = -1; }

    private void load(int pos) {
        dropNext(); stop(now); now = null; ready = false; from = pos; fresh(); air = ""; JSONObject s = song(); if (pos == 0 && s != null) pos = from = s.optInt("at");
        if (s == null) { wanted = false; tell(); return; }
        if (wanted) take();
        if (home(s) && !Engine.ready() && !Kept.has(c, id(i))) { // it's started first
            int at = pos; net.execute(() -> { boolean ok = Engine.up(c); main.post(() -> { if (now != null || song() != s) return; if (ok) load(at); else { retries = 9; broken(); } }); }); keep(); tell(); return;
        }
        try {
            MediaPlayer m = now = make(s);
            m.setOnPreparedListener(x -> { if (x != now) return; ready = true; failed = 0; retries = 0; if (from > 0) x.seekTo(from, MediaPlayer.SEEK_CLOSEST); if (wanted) { x.start(); begun(); } tell(); });
            m.setOnSeekCompleteListener(x -> { if (x == now) tell(); }); m.prepareAsync();
            main.postDelayed(() -> { if (m == now && !ready) { retries = 9; broken(); } }, 45000); // Android itself would try for minutes
        } catch (IOException | RuntimeException e) { main.post(this::broken); }
        keep(); tell();
    }
    private void broken() {
        int at = pos(); ready = false; stop(now); now = null; dropNext(); String id = id(i);
        if (wanted && retries++ < 2 && !Phone.is(id) && !Kept.has(c, id)) { from = at; main.postDelayed(() -> { if (now == null && id.equals(id(i))) load(from); }, 1500); return; } // the connection may only have changed, from Wi-Fi to mobile
        retries = 0; if (watcher != null) try { watcher.state(new JSONObject().put("kind", "broken").put("id", id)); } catch (JSONException ignored) { }
        if (wanted && ++failed < Math.min(4, queue.length()) && after() >= 0 && !repeat.equals("one")) { i = after(); load(0); } else { from = at; pause(); }
    }
    private int after() { return repeat.equals("one") ? i : i + 1 < queue.length() ? i + 1 : repeat.equals("all") && queue.length() > 0 ? 0 : -1; }

    private void prepareNext() { // so that the next song follows without a gap
        int k = after(); if (k < 0 || next != null || now == null || !ready) return;
        try { MediaPlayer m = next = make(queue.optJSONObject(k)); nextAt = k; m.setOnPreparedListener(x -> { if (x == next && now != null) try { nextReady = true; now.setNextMediaPlayer(x); } catch (RuntimeException e) { dropNext(); } }); m.prepareAsync(); } catch (IOException | RuntimeException e) { dropNext(); }
    }
    private void over() {
        if (live()) { load(0); return; }
        far();
        if (next != null && nextReady && nextAt == after()) { MediaPlayer old = now; now = next; i = nextAt; next = null; nextReady = false; nextAt = -1; ready = true; from = 0; stop(old); fresh(); begun(); MediaPlayer m = now; m.setOnSeekCompleteListener(x -> { if (x == now) tell(); }); keep(); tell(); return; }
        int k = after(); if (k >= 0) { i = k; load(0); return; }
        wanted = false; from = 0; try { now.seekTo(0); } catch (RuntimeException ignored) { } fresh(); keep(); tell();
    }

    private void take() { audio.requestAudioFocus(focus); if (!Net.url(c).isEmpty()) wifi.acquire(); session.setActive(true); c.startForegroundService(new Intent(c, Playing.class)); }
    void play() { if (song() == null) return; wanted = true; resume = false; failed = 0; if (now == null) { load(from); return; } if (home(song()) && !Engine.ready() && !Kept.has(c, id(i))) { load(pos()); return; } take(); if (ready) { now.start(); pace(); begun(); } tell(); }
    private boolean live() { return id(i).startsWith("r_"); }
    void pause() { if (live()) { wanted = false; dropNext(); stop(now); now = null; ready = false; from = 0; wifi.release(); keep(); tell(); return; } // a station goes on without us
        far(); from = pos(); wanted = false; if (now != null && ready) try { if (now.isPlaying()) now.pause(); } catch (IllegalStateException ignored) { } wifi.release(); keep(); tell(); }
    void toggle() { if (wanted) pause(); else play(); }
    void skip(int by) { int k = i + by; if (k >= queue.length() || k < 0) { if (repeat.equals("off")) { seek(0); if (by > 0) pause(); return; } k = k < 0 ? queue.length() - 1 : 0; } go(k); }
    void back() { if (pos() > 4000 && !live()) seek(0); else skip(-1); }
    void go(int k) { if (k < 0 || k >= queue.length()) return; far(); i = k; wanted = true; failed = 0; load(0); }
    void seek(int p) { if (live()) return; from = p; if (now != null && ready) try { now.seekTo(p, MediaPlayer.SEEK_CLOSEST); } catch (IllegalStateException ignored) { } tell(); }
    void repeat(String m) { repeat = m; dropNext(); keep(); Widget.update(c); }
    boolean shuffled() { return shuffle; } String repeated() { return repeat; }
    /** The page says how the queue was before it was mixed. */
    void order(boolean on, JSONArray ids) { shuffle = on; base = ids; keep(); Widget.update(c); }
    /** The widget's outer buttons: shuffle and repeat, or 15 seconds back and 30 on for podcasts and books. */
    void press(boolean left) {
        JSONObject s = song(); if (s == null) return; if (s.optBoolean("r")) { int d = length(), p = pos() + (left ? -15000 : 30000); seek(Math.max(0, d > 0 ? Math.min(d - 1000, p) : p)); return; }
        if (!left) { repeat(repeat.equals("off") ? "all" : repeat.equals("all") ? "one" : "off"); told(); return; }
        try {
            List<JSONObject> rest = new ArrayList<>(); for (int k = 0; k < queue.length(); k++) if (k != i) rest.add(queue.getJSONObject(k)); JSONArray q = new JSONArray();
            if (!shuffle) { base = new JSONArray(); for (int k = 0; k < queue.length(); k++) base.put(id(k)); Collections.shuffle(rest); q.put(s); for (JSONObject o : rest) q.put(o); i = 0; }
            else { List<JSONObject> all = new ArrayList<>(rest); all.add(s); for (int k = 0; k < base.length(); k++) for (Iterator<JSONObject> it = all.iterator(); it.hasNext(); ) { JSONObject o = it.next(); if (o.optString("id").equals(base.optString(k))) { q.put(o); it.remove(); break; } } for (JSONObject o : all) q.put(o); String now = s.optString("id"); i = 0; for (int k = 0; k < q.length(); k++) if (q.getJSONObject(k).optString("id").equals(now)) { i = k; break; } }
            shuffle = !shuffle; queue = q; dropNext(); prepareNext(); told();
        } catch (JSONException ignored) { }
    }
    private void told() { keep(); if (watcher != null) try { watcher.state(state(true).put("kind", "order").put("shuffle", shuffle).put("repeat", repeat).put("base", base)); } catch (JSONException ignored) { } tell(); }
    /** Louder than the files are: 1 is off, 2 is twice. Android holds the highest peaks back itself. Not every phone can. */
    void boost(double v) {
        v = Math.max(1, Math.min(2, v)); Net.prefs(c).edit().putFloat("boost", (float) v).apply();
        try { if (up == null) { if (v <= 1) return; up = new LoudnessEnhancer(sound); } up.setTargetGain((int) Math.round(2000 * Math.log10(v))); up.setEnabled(v > 1); } catch (RuntimeException e) { up = null; }
    }
    void eq(boolean on, JSONArray g) {
        eqOn = on; gains = g; try { if (eq == null) { if (!on) return; eq = new Equalizer(0, sound); } short[] r = eq.getBandLevelRange(); int[] hz = {60, 170, 310, 600, 1000, 3000, 6000, 12000, 14000, 16000};
            for (short b = 0; b < eq.getNumberOfBands(); b++) { double f = Math.log(eq.getCenterFreq(b) / 1000.), v = gains.optDouble(9, 0); for (int k = 0; k < 9; k++) { double lo = Math.log(hz[k]), hi = Math.log(hz[k + 1]); if (f <= lo) { v = gains.optDouble(k, 0); break; } if (f < hi) { double t = (f - lo) / (hi - lo); v = gains.optDouble(k, 0) * (1 - t) + gains.optDouble(k + 1, 0) * t; break; } } eq.setBandLevel(b, (short) Math.max(r[0], Math.min(r[1], v * 100))); }
            eq.setEnabled(on); } catch (RuntimeException ignored) { } // some phones have none
    }

    // ---- what's been listened to
    private void fresh() { began = 0; heard = 0; last = -1; told = false; }
    /** What a station says it's playing. */
    private void onAir() { String id = id(i); boolean home = home(song()); net.execute(() -> { Net.Reply r = Net.api(c, home, "GET", "api/radio/now?id=" + id, ""); if (r.status == 200) try { String t = new JSONObject(r.text()).optString("title"); main.post(() -> { if (id.equals(id(i)) && !t.equals(air)) { air = t; tell(); } }); } catch (JSONException ignored) { } }); }
    private void begun() { pace(); if (live()) main.postDelayed(() -> { if (live()) onAir(); }, 3500); if (began != 0) return; began = System.currentTimeMillis() / 1000; report(id(i), 0); }
    private void tick() {
        main.postDelayed(this::tick, 1000); if (!wanted || now == null || !ready) { last = -1; return; }
        int p = pos(), d = length(); if (last >= 0 && p > last && p - last < 4000) heard += p - last; last = p;
        if (!told && heard > 0 && heard >= Math.min(240000, d > 0 ? d / 2 : 240000)) { told = true; report(id(i), began); }
        if (d > 0 && d - p < 25000) prepareNext(); if (heard / 1000 % 15 == 0) keep(); if (++drawn % 10 == 0 && ((PowerManager) c.getSystemService(Context.POWER_SERVICE)).isInteractive()) { Widget.update(c); if (live()) onAir(); } if (++since >= 15) far();
    }
    private int since; private float speed = 1;
    /** Remembers how far a podcast or audiobook has been heard. */
    private void far() {
        since = 0; JSONObject s = song(); if (s == null || !s.optBoolean("r")) return; int p = pos(), d = length(); if (p < 3000) return; String id = id(i); boolean end = d > 0 && p > d - Math.max(20000, d * .015);
        try { s.put("at", end ? 0 : p); } catch (JSONException ignored) { }
        if (Phone.is(id)) { Phone.progress(c, id, p / 1000., d / 1000., end); return; }
        boolean home = home(s); net.execute(() -> Net.api(c, home, "POST", "api/progress", "{\"id\":\"" + id + "\",\"pos\":" + p / 1000. + ",\"len\":" + d / 1000. + "}"));
    }
    void speed(float v) { speed = v; pace(); }
    private void pace() { JSONObject s = song(); float v = s != null && s.optBoolean("r") ? speed : 1; if (now != null && ready && wanted) try { if (now.getPlaybackParams().getSpeed() != v) now.setPlaybackParams(now.getPlaybackParams().setSpeed(v)); } catch (RuntimeException ignored) { } }
    private void report(String id, long at) {
        JSONObject song = song(); if (song != null && song.optBoolean("r") || id.startsWith("r_")) return;
        boolean mine = Phone.is(id), here = mine && !Net.own(c); if (mine && at != 0) Phone.heard(c, id, at);
        if (here && !Engine.listens(c)) return; // nobody wants to know
        try {
            JSONObject x = new JSONObject().put("id", id); if (at == 0) x.put("now", true); else x.put("at", at);
            if (mine && song != null) x.put("song", new JSONObject().put("t", song.optString("t")).put("a", song.has("by") ? song.optString("by") : song.optString("a")).put("al", song.optString("al")).put("len", song.optInt("len") / 1000.)); // the computer and the engine don't know this song
            if (at == 0) { String s = new JSONArray().put(x).toString(); net.execute(() -> Net.api(c, here, "POST", "api/heard", s)); return; }
            String list = here ? "heardhere" : "heard"; Net.prefs(c).edit().putString(list, new JSONArray(Net.prefs(c).getString(list, "[]")).put(x).toString()).apply();
        } catch (JSONException ignored) { } send();
    }
    /** Passes on what was played, also what was played without a connection: to the computer, or to the engine for the phone's own songs. */
    void send() { send("heard", false); send("heardhere", true); }
    private void send(String list, boolean here) {
        net.execute(() -> { String s = Net.prefs(c).getString(list, "[]"); if (s.equals("[]") || !here && Net.url(c).isEmpty()) return; Set<String> sent = new HashSet<>(); try { JSONArray a = new JSONArray(s); for (int k = 0; k < a.length(); k++) sent.add(a.getJSONObject(k).optString("id") + a.getJSONObject(k).optLong("at")); } catch (JSONException ignored) { }
            if (Net.api(c, here, "POST", "api/heard", s).status != 200) return;
            main.post(() -> { try { JSONArray a = new JSONArray(Net.prefs(c).getString(list, "[]")), b = new JSONArray(); for (int k = 0; k < a.length(); k++) if (!sent.contains(a.getJSONObject(k).optString("id") + a.getJSONObject(k).optLong("at"))) b.put(a.get(k)); Net.prefs(c).edit().putString(list, b.toString()).apply(); } catch (JSONException ignored) { } }); });
    }

    private void keep() { try { Net.prefs(c).edit().putString("player", new JSONObject().put("queue", queue).put("i", i).put("pos", pos()).put("repeat", repeat).put("shuffle", shuffle).put("base", base).toString()).apply(); } catch (JSONException ignored) { } }
    void forget() { wanted = false; stop(now); now = null; ready = false; dropNext(); queue = new JSONArray(); i = -1; from = 0; Net.prefs(c).edit().remove("player").remove("heard").apply(); tell(); }

    JSONObject state(boolean all) {
        JSONObject o = new JSONObject(); try { o.put("kind", "state").put("id", id(i)).put("i", i).put("playing", wanted).put("ready", ready).put("pos", pos()).put("len", length());
            if (all) { JSONArray q = new JSONArray(); for (int k = 0; k < queue.length(); k++) q.put(id(k)); o.put("queue", q).put("shuffle", shuffle).put("repeat", repeat).put("base", base); } } catch (JSONException ignored) { } return o;
    }
    private void tell() {
        JSONObject s = song(); if (watcher != null) watcher.state(state(false));
        session.setPlaybackState(new PlaybackState.Builder().setActions(PlaybackState.ACTION_PLAY | PlaybackState.ACTION_PAUSE | PlaybackState.ACTION_PLAY_PAUSE | PlaybackState.ACTION_SKIP_TO_NEXT | PlaybackState.ACTION_SKIP_TO_PREVIOUS | PlaybackState.ACTION_SEEK_TO | PlaybackState.ACTION_STOP)
            .setState(s == null ? PlaybackState.STATE_NONE : wanted ? ready ? PlaybackState.STATE_PLAYING : PlaybackState.STATE_BUFFERING : PlaybackState.STATE_PAUSED, pos(), wanted && ready ? 1 : 0).build());
        if (s != null) {
            String id = id(i); if (!id.equals(artOf)) { artOf = id; art = null; if (s.optBoolean("c")) net.execute(() -> { Bitmap b = null; File f = Kept.cover(c, id); if (Phone.is(id)) b = Phone.cover(c, id, 288); else if (f.isFile()) b = BitmapFactory.decodeFile(f.getPath()); else { Net.Reply r = Net.api(c, home(s), "GET", id.startsWith("f_") ? "api/friends/cover?f=" + id.split("_")[1] + "&id=" + id.split("_")[2] : "api/cover?s=small&id=" + id, ""); if (r.status == 200) b = BitmapFactory.decodeByteArray(r.body, 0, r.body.length); } Bitmap got = b; main.post(() -> { if (id.equals(artOf) && got != null) { art = got; tell(); } }); }); }
            MediaMetadata.Builder m = new MediaMetadata.Builder().putString(MediaMetadata.METADATA_KEY_TITLE, s.optString("t")).putString(MediaMetadata.METADATA_KEY_ARTIST, air.isEmpty() ? s.optString("a") : air).putString(MediaMetadata.METADATA_KEY_ALBUM, s.optString("al")).putLong(MediaMetadata.METADATA_KEY_DURATION, length());
            Bitmap cover = art != null ? art : Moon.cover(c); if (cover != null) m.putBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART, cover); /* Europa itself, instead of Android's grey note */ session.setMetadata(m.build());
        }
        Playing.show(c); Widget.update(c);
    }
}
