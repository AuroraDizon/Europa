package app.europa;

import android.app.*;
import android.content.*;
import android.content.pm.ServiceInfo;
import android.graphics.drawable.Icon;
import android.os.*;
import org.json.JSONObject;

/** Lets the music go on when Europa isn't on the screen, and shows its controls. */
public final class Playing extends Service {
    private static Playing it; private boolean front;
    @Override public IBinder onBind(Intent i) { return null; }
    @Override public void onDestroy() { it = null; super.onDestroy(); }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        it = this; Player p = Player.get(this); String a = i == null ? null : i.getAction();
        raise(); // Android wants to see this first
        if ("toggle".equals(a)) p.toggle(); else if ("next".equals(a)) p.skip(1); else if ("prev".equals(a)) p.back(); else if ("shuffle".equals(a)) p.press(true); else if ("repeat".equals(a)) p.press(false); else if ("gone".equals(a)) { p.pause(); stopForeground(STOP_FOREGROUND_REMOVE); front = false; stopSelf(); return START_NOT_STICKY; }
        if (!p.playing()) lower(); return START_NOT_STICKY;
    }
    private void raise() { Notification n = note(this); if (Build.VERSION.SDK_INT >= 29) startForeground(1, n, ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK); else startForeground(1, n); front = true; }
    private void lower() { if (front) { stopForeground(STOP_FOREGROUND_DETACH); front = false; } }

    static void show(Context c) {
        if (it == null) return; Player p = Player.get(c); NotificationManager m = c.getSystemService(NotificationManager.class);
        if (p.song() == null) { it.stopForeground(STOP_FOREGROUND_REMOVE); it.front = false; m.cancel(1); it.stopSelf(); return; }
        if (p.playing() && !it.front) return; // the start that's on its way shows it
        m.notify(1, note(c)); if (!p.playing()) it.lower();
    }
    private static PendingIntent act(Context c, String a, int n) { return PendingIntent.getForegroundService(c, n, new Intent(c, Playing.class).setAction(a), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT); }
    private static Notification.Action button(Context c, int icon, String name, String a, int n) { return new Notification.Action.Builder(Icon.createWithResource(c, icon), name, act(c, a, n)).build(); }

    static Notification note(Context c) {
        Player p = Player.get(c); JSONObject s = p.song(); NotificationManager m = c.getSystemService(NotificationManager.class);
        NotificationChannel k = new NotificationChannel("music", "Now playing", NotificationManager.IMPORTANCE_LOW); k.setShowBadge(false); m.createNotificationChannel(k);
        return new Notification.Builder(c, "music").setSmallIcon(R.drawable.moon).setContentTitle(s == null ? "Europa" : s.optString("t")).setContentText(s == null ? "" : s.optString("a")).setLargeIcon(p.art != null ? p.art : Moon.cover(c)).setColor(0xFF3D2280)
            .setContentIntent(PendingIntent.getActivity(c, 0, new Intent(c, Main.class), PendingIntent.FLAG_IMMUTABLE)).setDeleteIntent(act(c, "gone", 4)).setVisibility(Notification.VISIBILITY_PUBLIC).setShowWhen(false).setOngoing(p.playing())
            .addAction(button(c, R.drawable.prev, "Previous", "prev", 1)).addAction(p.playing() ? button(c, R.drawable.pause, "Pause", "toggle", 2) : button(c, R.drawable.play, "Play", "toggle", 2)).addAction(button(c, R.drawable.next, "Next", "next", 3))
            .setStyle(new Notification.MediaStyle().setMediaSession(p.session.getSessionToken()).setShowActionsInCompactView(0, 1, 2)).build();
    }
}
