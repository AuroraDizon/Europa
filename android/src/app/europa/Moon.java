package app.europa;

import android.content.Context;
import android.graphics.*;
import java.io.*;

/** Europa for the widget: the same map as on the screen, wrapped round a globe a dot at a time. */
final class Moon {
    private static final int W = 1024, H = 512; static final float REACH = 1.5f;
    private static byte[] map;

    private static synchronized byte[] map(Context c) throws IOException {
        if (map != null) return map;
        BitmapFactory.Options o = new BitmapFactory.Options(); o.inSampleSize = 2; Bitmap b; try (InputStream in = c.getAssets().open("web/europa.webp")) { b = BitmapFactory.decodeStream(in, null, o); }
        if (b == null) throw new IOException(); if (b.getWidth() != W || b.getHeight() != H) b = Bitmap.createScaledBitmap(b, W, H, true);
        int[] p = new int[W * H]; b.getPixels(p, 0, W, 0, 0, W, H); byte[] m = new byte[W * H]; for (int i = 0; i < m.length; i++) m[i] = (byte) (p[i] >> 16); return map = m;
    }
    private static float step(float a, float b, float v) { v = Math.max(0, Math.min(1, (v - a) / (b - a))); return v * v * (3 - 2 * v); }

    /** A picture of n by n dots; the moon itself is a REACHth of that. */
    static Bitmap draw(Context c, int n, float turn, int ice, int deep) throws IOException {
        byte[] m = map(c); int[] px = new int[n * n]; float[] I = {Color.red(ice) / 255f, Color.green(ice) / 255f, Color.blue(ice) / 255f}, D = {Color.red(deep) / 255f, Color.green(deep) / 255f, Color.blue(deep) / 255f};
        double tc = Math.cos(.12), ts = Math.sin(.12); float len = (float) Math.sqrt(.62 * .62 + .5 * .5 + .66 * .66), sx = -.62f / len, sy = .5f / len, sz = .66f / len, flatLen = (float) Math.hypot(sx, sy), edge = n / 2f / REACH; float[] out = new float[3];
        for (int j = 0, p = 0; j < n; j++) for (int i = 0; i < n; i++, p++) {
            float x = ((i + .5f) / n * 2 - 1) * REACH, y = (1 - (j + .5f) / n * 2) * REACH, r = (float) Math.hypot(x, y); if (r > REACH) continue;
            float cover = Math.max(0, Math.min(1, (1 - r) * edge + .5f)), a; out[0] = out[1] = out[2] = 0;
            if (cover > 0) {
                float z = (float) Math.sqrt(Math.max(0, 1 - r * r)); double gy = y * tc - z * ts, gz = y * ts + z * tc, u = (Math.atan2(x, gz) / (2 * Math.PI) + 4 + turn) * W; int ui = (int) u, v = Math.min(H - 1, (int) (Math.acos(Math.max(-1, Math.min(1, gy))) / Math.PI * H)) * W; float f = (float) (u - ui);
                float l = (m[v + (ui & W - 1)] & 255) / 255f, q = (m[v + (ui + 1 & W - 1)] & 255) / 255f, k = l * (1 - f) + q * f, flat = x * sx + y * sy + z * sz, day = step(-.10f, .95f, flat - (q - l) * sx * 2.2f); day *= .5f + .5f * day;
                float t = Math.max(0, Math.min(1, (k - .17f) / .80f)); t = t * .25f + .75f * t * t * (3 - 2 * t); float lo = step(0, .66f, t), hi = step(.42f, 1, t), dusk = .75f * (1 - step(0, .62f, flat)), rim = (float) Math.pow(1 - z, 3.2) * .55f, rs = step(-.35f, .7f, flat);
                for (int h = 0; h < 3; h++) { float crack = D[h] * .39f + I[h] * .07f, mid = (D[h] * .51f + I[h] * .66f) * .92f, snow = I[h] * .66f + .34f, o = (crack * (1 - lo) + (mid * (1 - hi) + snow * hi) * lo) * day * 1.18f + (D[h] * .9f + I[h] * .1f) * (.10f + .12f * t) * (1 - day); o *= 1 - dusk + dusk * (D[h] * 1.5f + .25f); out[h] = o + (D[h] * 1.4f * (1 - rs) + I[h] * rs) * rim; }
            }
            float h = Math.max(0, r - 1), s = r < .01f ? .5f : step(-1, 1, (x * sx + y * sy) / (r * flatLen)), g = (float) (Math.exp(-h * 26) * .55 + Math.exp(-h * 7) * .24 + Math.exp(-h * 2.8) * .06) * (.3f + .7f * s) * (1 - step(REACH * .66f, REACH, r)); a = cover + Math.min(1, g) * (1 - cover);
            int R = 0; for (int e = 0; e < 3; e++) { float light = D[e] * 1.35f * (1 - s * .8f) + I[e] * s * .8f; R = R << 8 | (int) (255 * Math.max(0, Math.min(1, out[e] * cover + light * (1 - cover)))); } px[p] = (int) (255 * a) << 24 | R;
        }
        return Bitmap.createBitmap(px, n, n, Bitmap.Config.ARGB_8888);
    }
    /** Shown where a song has no cover of its own. */
    private static Bitmap still;
    static synchronized Bitmap cover(Context c) {
        if (still == null) try { Bitmap m = draw(c, 288, .36f, 0xFFA6DCFF, 0xFF3D2280); still = Bitmap.createBitmap(288, 288, Bitmap.Config.ARGB_8888); /* larger ones are too much for Android to hand on */ Canvas g = new Canvas(still); g.drawColor(0xFF070817); g.drawBitmap(m, 0, 0, null); } catch (IOException | RuntimeException e) { return null; } return still;
    }
}
