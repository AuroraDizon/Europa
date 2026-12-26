package app.europa;

import android.app.PendingIntent;
import android.appwidget.*;
import android.content.*;
import android.graphics.*;
import android.os.*;
import android.text.TextPaint;
import android.text.TextUtils;
import android.view.View;
import android.widget.RemoteViews;
import java.io.IOException;
import java.util.Random;
import java.util.concurrent.*;
import org.json.JSONObject;

/** Europa on the home screen: the moon with the song round it, and buttons that work without opening the app. */
public final class Widget extends AppWidgetProvider {
    private static final ScheduledExecutorService painter = Executors.newSingleThreadScheduledExecutor(); private static ScheduledFuture<?> soon; private static Typeface letters;

    @Override public void onUpdate(Context c, AppWidgetManager m, int[] ids) { update(c); }
    @Override public void onAppWidgetOptionsChanged(Context c, AppWidgetManager m, int id, Bundle o) { update(c); }

    static boolean any(Context c) { int[] ids = AppWidgetManager.getInstance(c).getAppWidgetIds(new ComponentName(c, Widget.class)); return ids != null && ids.length > 0; }
    /** Draws it again, a moment from now: several changes at once are one drawing. */
    static synchronized void update(Context x) {
        Context c = x.getApplicationContext(); if (!any(c)) return; if (soon != null) soon.cancel(false);
        soon = painter.schedule(() -> new Handler(Looper.getMainLooper()).post(() -> { Player p = Player.get(c); Look l = new Look(p); painter.execute(() -> { try { paint(c, l); } catch (IOException | RuntimeException e) { android.util.Log.w("Europa", "widget", e); } }); }), 60, TimeUnit.MILLISECONDS);
    }

    private static final class Look { // what's on, taken on the main thread
        final String title, who; final boolean playing, shuffle, talk, live, none; final String repeat; final int pos, len, ice, deep;
        Look(Player p) { JSONObject s = p.song(); none = s == null; title = none ? "Europa" : s.optString("t"); who = none ? "Tap to choose something" : p.air.isEmpty() ? s.optString("a") : p.air; playing = p.playing(); shuffle = p.shuffled(); repeat = p.repeated(); talk = !none && s.optBoolean("r"); live = !none && s.optString("id").startsWith("r_"); pos = p.pos(); len = live ? 0 : p.length(); SharedPreferences f = Net.prefs(p.c); ice = f.getInt("ice", 0xFFA6DCFF); deep = f.getInt("deep", 0xFF3D2280); }
    }

    private static PendingIntent act(Context c, String a, int n) { return PendingIntent.getForegroundService(c, 20 + n, new Intent(c, Playing.class).setAction(a), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT); }

    private static void paint(Context c, Look l) throws IOException {
        AppWidgetManager m = AppWidgetManager.getInstance(c); float d = c.getResources().getDisplayMetrics().density;
        for (int id : m.getAppWidgetIds(new ComponentName(c, Widget.class))) {
            Bundle o = m.getAppWidgetOptions(id); boolean wide = c.getResources().getConfiguration().orientation == android.content.res.Configuration.ORIENTATION_LANDSCAPE;
            int w = o.getInt(wide ? AppWidgetManager.OPTION_APPWIDGET_MAX_WIDTH : AppWidgetManager.OPTION_APPWIDGET_MIN_WIDTH, 300), h = o.getInt(wide ? AppWidgetManager.OPTION_APPWIDGET_MIN_HEIGHT : AppWidgetManager.OPTION_APPWIDGET_MAX_HEIGHT, 320); if (w < 60) w = 300; if (h < 60) h = 320;
            int bar = h < 130 ? 44 : 60; float k = Math.min(d, 900f / Math.max(w, h)); // not more dots than a launcher takes
            RemoteViews v = new RemoteViews(c.getPackageName(), R.layout.widget); v.setImageViewBitmap(R.id.face, face(c, l, w, Math.max(50, h - bar), k)); v.setContentDescription(R.id.face, l.title + ", " + l.who);
            v.setOnClickPendingIntent(R.id.face, PendingIntent.getActivity(c, 19, new Intent(c, Main.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE));
            v.setImageViewResource(R.id.play, l.playing ? R.drawable.pause : R.drawable.play); v.setContentDescription(R.id.play, l.playing ? "Pause" : "Play");
            v.setImageViewResource(R.id.shuffle, l.talk ? R.drawable.back15 : R.drawable.shuffle); v.setContentDescription(R.id.shuffle, l.talk ? "Back 15 seconds" : "Shuffle"); v.setInt(R.id.shuffle, "setImageAlpha", l.talk || l.shuffle ? 255 : 120);
            v.setImageViewResource(R.id.repeat, l.talk ? R.drawable.skip30 : l.repeat.equals("one") ? R.drawable.repeat1 : R.drawable.repeat); v.setContentDescription(R.id.repeat, l.talk ? "Forward 30 seconds" : "Repeat"); v.setInt(R.id.repeat, "setImageAlpha", l.talk || !l.repeat.equals("off") ? 255 : 120);
            v.setOnClickPendingIntent(R.id.shuffle, act(c, "shuffle", 1)); v.setOnClickPendingIntent(R.id.prev, act(c, "prev", 2)); v.setOnClickPendingIntent(R.id.play, act(c, "toggle", 3)); v.setOnClickPendingIntent(R.id.next, act(c, "next", 4)); v.setOnClickPendingIntent(R.id.repeat, act(c, "repeat", 5));
            int other = l.live ? View.INVISIBLE : View.VISIBLE, small = w < 230 ? View.GONE : other; v.setViewVisibility(R.id.prev, other); v.setViewVisibility(R.id.next, other); v.setViewVisibility(R.id.shuffle, small); v.setViewVisibility(R.id.repeat, small); m.updateAppWidget(id, v);
        }
    }

    private static int mix(int a, int b, float k) { return Color.rgb((int) (Color.red(a) * (1 - k) + Color.red(b) * k), (int) (Color.green(a) * (1 - k) + Color.green(b) * k), (int) (Color.blue(a) * (1 - k) + Color.blue(b) * k)); }
    private static String clock(int ms) { int s = ms / 1000; return s >= 3600 ? String.format(java.util.Locale.ROOT, "%d:%02d:%02d", s / 3600, s / 60 % 60, s % 60) : String.format(java.util.Locale.ROOT, "%d:%02d", s / 60, s % 60); }

    private static Bitmap face(Context c, Look l, int w, int h, float k) throws IOException {
        Bitmap b = Bitmap.createBitmap(Math.round(w * k), Math.round(h * k), Bitmap.Config.ARGB_8888); Canvas g = new Canvas(b); g.scale(k, k); Paint p = new Paint(Paint.ANTI_ALIAS_FLAG | Paint.FILTER_BITMAP_FLAG);
        if (letters == null) letters = c.getResources().getFont(R.font.marcellus);
        Random r = new Random(7); for (int i = 0; i < w * h / 420; i++) { float m = (float) Math.pow(r.nextFloat(), 8); p.setColor(Color.argb((int) (40 + 110 * Math.pow(r.nextFloat(), 2.5) + 90 * m), 228, 236, 255)); g.drawCircle(r.nextFloat() * w, r.nextFloat() * h, .35f + .7f * m, p); }
        boolean beside = w > h * 1.45f; float u = beside ? h / 440f : Math.min(w / 500f, h / 505f), cx = beside ? h * .5f : w / 2f, cy = beside ? h * .5f : h / 2f + 31 * u; // u: one unit of the big player, which is 640 wide
        int n = Math.round(172 * u * 2 * Moon.REACH * k); float turn = (.36f - (SystemClock.elapsedRealtime() % 95000) / 95000f + 1) % 1; Bitmap moon = Moon.draw(c, Math.min(n, 560), turn, l.ice, l.deep); float s = 172 * u * Moon.REACH; p.setColor(0xFF000000); g.drawBitmap(moon, null, new RectF(cx - s, cy - s, cx + s, cy + s), p); moon.recycle();
        p.setStyle(Paint.Style.STROKE); p.setColor(0xFF000000); p.setStrokeWidth(5 * u); SweepGradient metal = new SweepGradient(cx, cy, new int[]{0xFFF6FBFF, 0xFF8FA9CF, 0xFF2A2450, 0xFF56468F, 0xFFCFE6FF, 0xFFFFFFFF, 0xFF7088B8, 0xFF1A1636, 0xFF2F2460, 0xFFA48BEA, 0xFFE8F2FF, 0xFF6473A4, 0xFF171330, 0xFF4C3F86, 0xFFF6FBFF}, new float[]{0, .05f, .12f, .2f, .27f, .3f, .36f, .45f, .55f, .62f, .67f, .74f, .83f, .91f, 1}); Matrix q = new Matrix(); q.setRotate(210, cx, cy); metal.setLocalMatrix(q); p.setShader(metal); g.drawCircle(cx, cy, 185 * u, p); p.setShader(null);
        float R = 207 * u, a = l.len > 0 ? 266f * Math.min(1, l.pos / (float) l.len) : 0; RectF ring = new RectF(cx - R, cy - R, cx + R, cy + R); p.setStrokeCap(Paint.Cap.ROUND); p.setStrokeWidth(Math.max(1.6f, 3.4f * u)); p.setColor(0x33B4CDFF); g.drawArc(ring, 137, 266, false, p);
        if (a > 0) { p.setStrokeWidth(Math.max(2.4f, 5 * u)); p.setColor(mix(l.deep, l.ice, .85f)); g.drawArc(ring, 137, a, false, p); } p.setStyle(Paint.Style.FILL); p.setColor(0xFF000000);
        if (!l.live) { double t = Math.toRadians(137 + a); float kx = cx + R * (float) Math.cos(t), ky = cy + R * (float) Math.sin(t), kr = Math.max(4, 9 * u); p.setShader(new RadialGradient(kx, ky, kr * 2, new int[]{(l.ice & 0xFFFFFF) | 0x99000000, l.ice & 0xFFFFFF}, null, Shader.TileMode.CLAMP)); g.drawCircle(kx, ky, kr * 2, p); p.setShader(new RadialGradient(kx - kr * .3f, ky - kr * .35f, kr * 1.3f, new int[]{0xFFFFFFFF, l.ice, l.deep}, new float[]{0, .6f, 1}, Shader.TileMode.CLAMP)); g.drawCircle(kx, ky, kr, p); p.setShader(null); }
        TextPaint t = new TextPaint(Paint.ANTI_ALIAS_FLAG); t.setTypeface(letters); t.setTextAlign(Paint.Align.CENTER); Path path = new Path(); // its name on the ice
        t.setTextSize(24 * u); t.setLetterSpacing(.52f); t.setColor(0xDDF3FAFF); t.setShadowLayer(3 * u, 0, 0, 0xCC180C42); path.addArc(new RectF(cx - 146 * u, cy - 146 * u, cx + 146 * u, cy + 146 * u), 150, -120); g.drawTextOnPath("EUROPA", path, 0, 0, t); t.clearShadowLayer(); t.setLetterSpacing(.02f);
        String time = l.none ? "" : l.live ? "Live" : l.len > 0 ? clock(l.pos) + " / " + clock(l.len) : "";
        if (beside) {
            float x = cx + 232 * u + 6, room = w - x - 14, big = Math.min(24, h * .19f); t.setTextAlign(Paint.Align.LEFT); t.setColor(0xFFEAF3FF); t.setTextSize(big); g.drawText(TextUtils.ellipsize(l.title, t, room, TextUtils.TruncateAt.END).toString(), x, h * .44f, t);
            t.setTypeface(Typeface.DEFAULT); t.setTextSize(big * .64f); t.setColor(0xFFA9B6D3); g.drawText(TextUtils.ellipsize(l.who, t, room, TextUtils.TruncateAt.END).toString(), x, h * .44f + big * 1.05f, t); t.setTextSize(big * .56f); g.drawText(time, x, h * .44f + big * 1.95f, t);
        } else {
            t.setColor(0xFFEAF3FF); t.setTextSize(Math.max(28 * u, 15)); float outer = 250 * u, room = (float) (outer * Math.toRadians(140)); path.reset(); path.addArc(new RectF(cx - outer, cy - outer, cx + outer, cy + outer), 200, 140); g.drawTextOnPath(TextUtils.ellipsize(l.title, t, room, TextUtils.TruncateAt.END).toString(), path, 0, 0, t);
            t.setTypeface(Typeface.DEFAULT); t.setColor(0xFFA9B6D3); t.setTextSize(Math.max(16.5f * u, 10)); float inner = 224 * u; path.reset(); path.addArc(new RectF(cx - inner, cy - inner, cx + inner, cy + inner), 205, 130); g.drawTextOnPath(TextUtils.ellipsize(l.who, t, (float) (inner * Math.toRadians(128)), TextUtils.TruncateAt.END).toString(), path, 0, 0, t);
            if (l.len > 0 || l.live) { t.setTextSize(Math.max(15 * u, 10)); g.drawText(l.live ? "" : clock(l.pos), cx - 208 * u, cy + 176 * u, t); g.drawText(l.live ? "Live" : clock(l.len), cx + 208 * u, cy + 176 * u, t); }
        }
        return b;
    }
}
