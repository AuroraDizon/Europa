package app.europa;

import android.content.Context;
import android.net.*;
import android.os.Build;
import android.util.Log;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.*;

/** Europa itself, running on this phone: the same program as on a computer. It brings podcasts, radio, videos and friends. */
final class Engine {
    private static Process it; private static volatile String url = "", key = ""; private static boolean listening; private static long failed;

    static String url() { return url; }
    static String key() { return key; }
    static boolean ready() { Process p = it; return p != null && p.isAlive() && !url.isEmpty(); }
    private static File dir(Context c) { File d = new File(c.getFilesDir(), "engine"); d.mkdirs(); return d; }

    /** Whether ListenBrainz is connected on this phone itself. The engine keeps that in a file, and takes it away again. */
    static boolean listens(Context c) { return new File(dir(c), "listenbrainz.json").isFile(); }

    /** Starts it unless it's there. This takes a moment, so never on the main thread. */
    static synchronized boolean up(Context x) {
        if (ready()) return true; Context c = x.getApplicationContext(); if (System.currentTimeMillis() - failed < 3000) return false;
        for (String name : new String[]{"libeuropa.so", "libeuropa2.so"}) { File f = new File(c.getApplicationInfo().nativeLibraryDir, name); if (f.isFile() && start(c, f)) return true; } // the second is built another way, for phones where the first won't start
        failed = System.currentTimeMillis(); return false;
    }
    private static boolean start(Context c, File program) {
        url = "";
        try {
            network(c); File d = dir(c), session = new File(d, "session.json"); session.delete();
            ProcessBuilder b = new ProcessBuilder(program.getPath(), "-phone", "-no-window", "-data", d.getPath()).redirectErrorStream(true); b.environment().put("HOME", d.getPath()); b.environment().put("TMPDIR", c.getCacheDir().getPath());
            Process p = it = b.start(); BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8)); String line;
            while ((line = r.readLine()) != null && !line.startsWith("http://127.0.0.1:")) Log.i("Europa", line); // its address is the sign that it runs
            if (line == null) throw new IOException("it stopped");
            JSONObject s = new JSONObject(read(session)); key = "engine:" + s.getInt("port") + ":" + s.getString("token"); url = "http://127.0.0.1:" + s.getInt("port");
            Thread t = new Thread(() -> { try { for (String l; (l = r.readLine()) != null; ) Log.i("Europa", l); } catch (IOException ignored) { } }, "engine log"); t.setDaemon(true); t.start(); return true;
        } catch (IOException | JSONException | RuntimeException e) { Log.w("Europa", program.getName() + " didn't start", e); if (it != null) it.destroy(); it = null; return false; }
    }
    private static String read(File f) throws IOException { ByteArrayOutputStream o = new ByteArrayOutputStream(); Net.copy(new FileInputStream(f), o); return new String(o.toByteArray(), StandardCharsets.UTF_8); }

    /** Android tells only the app which servers know the names of the internet, and the phone's addresses. */
    private static void network(Context c) {
        ConnectivityManager m = c.getSystemService(ConnectivityManager.class); facts(c, m.getLinkProperties(m.getActiveNetwork())); if (listening) return; listening = true;
        m.registerDefaultNetworkCallback(new ConnectivityManager.NetworkCallback() { @Override public void onLinkPropertiesChanged(Network n, LinkProperties l) { facts(c, l); } });
    }
    private static synchronized void facts(Context c, LinkProperties l) {
        JSONArray dns = new JSONArray(), at = new JSONArray(); if (l != null) for (InetAddress a : l.getDnsServers()) dns.put(a.getHostAddress());
        try { for (NetworkInterface i : Collections.list(NetworkInterface.getNetworkInterfaces())) if (i.isUp() && !i.isLoopback()) for (InetAddress a : Collections.list(i.getInetAddresses())) if (a instanceof Inet4Address) at.put(a.getHostAddress()); } catch (IOException | RuntimeException ignored) { }
        File f = new File(dir(c), "phone.json"), n = new File(dir(c), "phone.json.new");
        try (OutputStream o = new FileOutputStream(n)) { o.write(new JSONObject().put("dns", dns).put("addresses", at).toString().getBytes(StandardCharsets.UTF_8)); } catch (IOException | JSONException e) { return; } n.renameTo(f);
    }
}
