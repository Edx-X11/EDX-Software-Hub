package xyz.etworks.edxhub;

import android.content.Context;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.pm.Signature;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.util.Base64;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.time.Instant;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** The store's list: fetched, checked against the store's key, and compared with what's on this phone. */
final class Hub {
    private static Hub one;

    static synchronized Hub of(Context c) { return one == null ? one = new Hub(c.getApplicationContext()) : one; }

    /** Something on its way to this phone. */
    static final class Job {
        final App app;
        volatile long done;
        volatile boolean going, asking, stop;
        volatile String failed;

        Job(App app) { this.app = app; }
    }

    interface Watcher {
        void changed();
        void moved(Job j);
    }

    /** Words for a person, as they are. */
    static final class Trouble extends IOException {
        private static final long serialVersionUID = 1L;

        Trouble(String why) { super(why); }
    }

    final Context context;
    final SharedPreferences prefs;
    final Handler main = new Handler(Looper.getMainLooper());
    final Map<String, Job> jobs = Collections.synchronizedMap(new LinkedHashMap<>());
    volatile List<App> apps = new ArrayList<>();
    volatile String trouble = "";
    volatile boolean looking;
    volatile Watcher watcher;
    private volatile Instant expires = Instant.EPOCH;

    private Hub(Context c) {
        context = c;
        prefs = c.getSharedPreferences("hub", Context.MODE_PRIVATE);
        try {
            read(Files.readAllBytes(file("list").toPath()), Files.readAllBytes(file("seal").toPath()));
        } catch (IOException | JSONException | RuntimeException e) {
            // the first time, or a copy that's damaged: it's fetched again
        }
    }

    private File file(String n) { return new File(context.getFilesDir(), n); }

    void tell() { main.post(() -> { Watcher w = watcher; if (w != null) w.changed(); }); }
    void tell(Job j) { main.post(() -> { Watcher w = watcher; if (w != null) w.moved(j); }); }

    // ------------------------------------------------------------ the list

    void refresh() {
        if (looking) return;
        looking = true;
        tell();
        new Thread(() -> { refreshNow(); }, "list").start();
    }

    /** Fetches the newest list. False if it couldn't: the last good one stays. */
    synchronized boolean refreshNow() {
        looking = true;
        try {
            byte[] data, seal;
            String more = "";
            for (int go = 0; ; go++) {
                data = fetch(Where.URL + "/catalogue.json" + more, 16 << 20);
                seal = fetch(Where.URL + "/catalogue.json.sig" + more, 4 << 10);
                try {
                    read(data, seal);
                    break;
                } catch (Trouble e) {
                    if (go == 1) throw e;
                    // The store may have changed between the two. Ask again, past anything that keeps copies
                    Thread.sleep(3000);
                    more = "?" + System.currentTimeMillis();
                }
            }
            keep("list", data);
            keep("seal", seal);
            prefs.edit().putLong("looked", System.currentTimeMillis()).apply();
            trouble = "";
            return true;
        } catch (Trouble e) {
            trouble = e.getMessage();
        } catch (IOException e) {
            trouble = apps.isEmpty() ? "Can't reach the store. Check your internet connection and try again." : "Can't reach the store, so this is the last list it sent.";
        } catch (JSONException | RuntimeException e) {
            trouble = "The store sent a list this version can't read. There may be a newer EDX Hub.";
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        } finally {
            looking = false;
            tell();
        }
        return false;
    }

    private void keep(String name, byte[] b) throws IOException {
        File t = file(name + ".new");
        try (FileOutputStream o = new FileOutputStream(t)) { o.write(b); }
        if (!t.renameTo(file(name))) throw new IOException("couldn't keep " + name);
    }

    /** Checks the signature first, and only then looks inside. */
    private void read(byte[] data, byte[] seal) throws IOException, JSONException {
        byte[] start = "edx-software-hub catalogue v1\n".getBytes(StandardCharsets.UTF_8), all = new byte[start.length + data.length];
        System.arraycopy(start, 0, all, 0, start.length);
        System.arraycopy(data, 0, all, start.length, data.length);
        boolean good;
        try {
            good = Ed25519.verify(Base64.decode(Where.KEY, Base64.DEFAULT), all, Base64.decode(new JSONObject(new String(seal, StandardCharsets.UTF_8)).getString("sig"), Base64.DEFAULT));
        } catch (JSONException | IllegalArgumentException e) {
            good = false;
        }
        if (!good) throw new Trouble("The store's list isn't signed with its own key, so it was turned down. Try again later.");
        JSONObject o = new JSONObject(new String(data, StandardCharsets.UTF_8));
        if (o.getInt("format") != 1) throw new JSONException("another format");
        // An old list could hide an update that fixes something, so once a newer one's been seen it won't do
        long serial = o.getLong("serial");
        if (serial < prefs.getLong("newest", 0)) throw new Trouble("The store sent an older list than last time, so it was turned down. Try again later.");
        Instant until;
        try {
            until = Instant.parse(o.getString("expires"));
        } catch (DateTimeParseException e) {
            throw new JSONException("no end date");
        }
        List<App> out = new ArrayList<>();
        JSONArray a = o.getJSONArray("apps");
        for (int i = 0; i < a.length(); i++) {
            try {
                App x = App.of(a.getJSONObject(i), Build.SUPPORTED_ABIS);
                if (x != null) out.add(x);
            } catch (JSONException e) {
                // one that makes no sense is left out
            }
        }
        for (App x : out) look(x);
        expires = until;
        apps = out;
        prefs.edit().putLong("newest", serial).apply();
    }

    boolean tooOld() { return Instant.now().isAfter(expires); }

    App find(String idOrAlias) {
        for (App a : apps) if (a.id.equals(idOrAlias) || a.alias.equals(idOrAlias)) return a;
        return null;
    }

    List<App> older() {
        List<App> o = new ArrayList<>();
        for (App a : apps) if (a.state == App.OLDER) o.add(a);
        return o;
    }

    // ------------------------------------------------------------ this phone

    void lookAgain() {
        for (App a : apps) look(a);
        tell();
    }

    private void look(App a) {
        try {
            PackageInfo p = info(context.getPackageManager(), a.pack);
            a.here = p.versionName == null ? "" : p.versionName;
            long code = Build.VERSION.SDK_INT >= 28 ? p.getLongVersionCode() : p.versionCode;
            a.state = !a.signer.equals(signer(p)) ? App.SOMEBODY_ELSES : code < a.code ? App.OLDER : App.UP_TO_DATE;
        } catch (PackageManager.NameNotFoundException e) {
            a.here = "";
            a.state = App.NOT_HERE;
        }
    }

    @SuppressWarnings("deprecation")   // the new ways don't exist on the older phones this runs on
    private static PackageInfo info(PackageManager m, String name) throws PackageManager.NameNotFoundException {
        return m.getPackageInfo(name, Build.VERSION.SDK_INT >= 28 ? PackageManager.GET_SIGNING_CERTIFICATES : PackageManager.GET_SIGNATURES);
    }

    @SuppressWarnings("deprecation")
    private static String signer(PackageInfo p) {
        Signature[] s = Build.VERSION.SDK_INT < 28 ? p.signatures : p.signingInfo == null ? null : p.signingInfo.getApkContentsSigners();
        return s == null || s.length != 1 ? "" : Seal.hex(Seal.sha256().digest(s[0].toByteArray()));
    }

    // ------------------------------------------------------------ the internet

    static HttpURLConnection open(String url) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(allowed(url)).openConnection();
        c.setConnectTimeout(20_000);
        c.setReadTimeout(30_000);
        c.setRequestProperty("User-Agent", "EDX-Hub/" + Where.VERSION + " (Android " + Build.VERSION.RELEASE + ")");
        int s = c.getResponseCode();
        allowed(c.getURL().toString());   // where it ended up, after any forwarding
        if (s != 200) { c.disconnect(); throw new IOException(c.getURL().getHost() + " answered " + s); }
        return c;
    }

    private static String allowed(String url) throws IOException {
        if (url.startsWith("https://") || Where.URL.startsWith("http://127.0.0.1:") && url.startsWith("http://127.0.0.1:")) return url;
        throw new IOException("not a safe address");
    }

    static byte[] fetch(String url, int most) throws IOException {
        HttpURLConnection c = open(url);
        try (InputStream in = c.getInputStream()) {
            ByteArrayOutputStream o = new ByteArrayOutputStream();
            byte[] b = new byte[32768];
            for (int n; (n = in.read(b)) > 0; ) {
                o.write(b, 0, n);
                if (o.size() > most) throw new IOException("far too big");
            }
            return o.toByteArray();
        } finally {
            c.disconnect();
        }
    }
}
