package xyz.etworks.edxhub;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.IntentSender;
import android.content.pm.PackageInfo;
import android.content.pm.PackageInstaller;
import android.content.pm.PackageManager;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.IBinder;
import java.io.File;
import java.io.FileInputStream;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.security.MessageDigest;
import java.util.ArrayList;

/** Carries apps from the store to this phone, one at a time, even while you're looking at something else. */
public final class Carrier extends Service {
    static final String GETTING = "getting", UPDATES = "updates";
    private static final int NOTE = 1;
    private boolean working;

    /** Puts an app on, or updates it. */
    static void fetch(Context c, App... apps) {
        Hub h = Hub.of(c);
        boolean any = false;
        for (App a : apps) {
            Hub.Job was = h.jobs.get(a.id);
            if (was != null && was.failed == null) continue;   // on its way already
            h.jobs.remove(a.id);
            h.jobs.put(a.id, new Hub.Job(a));
            any = true;
        }
        h.tell();
        if (any) c.startForegroundService(new Intent(c, Carrier.class));
    }

    static void channels(Context c) {
        NotificationManager m = c.getSystemService(NotificationManager.class);
        NotificationChannel g = new NotificationChannel(GETTING, "Downloads", NotificationManager.IMPORTANCE_LOW), u = new NotificationChannel(UPDATES, "Updates", NotificationManager.IMPORTANCE_DEFAULT);
        m.createNotificationChannel(g);
        m.createNotificationChannel(u);
    }

    static PendingIntent home(Context c) {
        return PendingIntent.getActivity(c, 0, new Intent(c, Main.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT);
    }

    private Notification note(Hub.Job j) {
        Notification.Builder b = new Notification.Builder(this, GETTING).setSmallIcon(R.drawable.ic_note).setContentTitle(j == null ? "Getting ready" : "Getting " + j.app.name).setContentIntent(home(this)).setOngoing(true).setOnlyAlertOnce(true).setColor(0xff933f53);
        if (j != null) b.setProgress(1000, (int) (j.done * 1000 / j.app.size), false);
        return b.build();
    }

    @Override public IBinder onBind(Intent i) { return null; }

    @Override public int onStartCommand(Intent i, int flags, int id) {
        channels(this);
        if (Build.VERSION.SDK_INT >= 29) startForeground(NOTE, note(null), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC);
        else startForeground(NOTE, note(null));
        if (!working) { working = true; next(); }
        return START_NOT_STICKY;
    }

    /** Android allows this kind of work for some hours a day, and says when they're up. */
    @Override public void onTimeout(int id, int type) {
        for (Hub.Job j : new ArrayList<>(Hub.of(this).jobs.values())) j.stop = true;
        stopSelf();
    }

    private void next() {
        Hub h = Hub.of(this);
        for (Hub.Job j : new ArrayList<>(h.jobs.values())) {
            if (j.going || j.asking || j.failed != null) continue;
            new Thread(() -> {
                long[] shown = { 0 };
                carry(this, j, () -> {
                    long now = System.currentTimeMillis();
                    if (now - shown[0] < 600) return;
                    shown[0] = now;
                    getSystemService(NotificationManager.class).notify(NOTE, note(j));
                });
                h.main.post(this::next);
            }, "carry").start();
            return;
        }
        working = false;
        stopForeground(STOP_FOREGROUND_REMOVE);
        stopSelf();
    }

    /** Downloads, checks and hands over to Android, which answers through Told. */
    static void carry(Context c, Hub.Job j, Runnable moved) {
        Hub h = Hub.of(c);
        j.going = true;
        h.tell();
        File f = new File(c.getCacheDir(), "get-" + j.app.sum);
        try {
            if (h.tooOld()) throw new Hub.Trouble("The store's list is too old to trust. Connect to the internet and check again.");
            for (int go = 1; ; go++)
                try {
                    get(h, j, f, moved);
                    break;
                } catch (Hub.Trouble e) {
                    throw e;
                } catch (IOException e) {
                    if (j.stop) break;
                    if (go == 3) throw new Hub.Trouble(c.getCacheDir().getUsableSpace() < j.app.size * 2 + (50 << 20) ? "There isn't enough space on this phone." : "The download kept stopping. Try again with a better connection.");
                    Thread.sleep(2000L * go);
                }
            if (!j.stop) install(c, j, f);
            else h.jobs.remove(j.app.id);
        } catch (Hub.Trouble e) {
            j.failed = e.getMessage();
        } catch (IOException | RuntimeException e) {
            j.failed = "Android couldn't put it on: " + e.getMessage();
        } catch (InterruptedException e) {
            h.jobs.remove(j.app.id);
        } finally {
            j.going = false;
            f.delete();
            h.tell();
        }
    }

    private static void get(Hub h, Hub.Job j, File f, Runnable moved) throws IOException {
        MessageDigest d = Seal.sha256();
        j.done = 0;
        HttpURLConnection c = Hub.open(j.app.url);
        try (InputStream in = c.getInputStream(); OutputStream o = new FileOutputStream(f)) {
            byte[] b = new byte[65536];
            long told = 0;
            for (int n; (n = in.read(b)) > 0; ) {
                if (j.stop) return;
                if (j.done + n > j.app.size) throw new Hub.Trouble("The download is bigger than the file the store checked, so it was thrown away.");
                o.write(b, 0, n);
                d.update(b, 0, n);
                j.done += n;
                long now = System.currentTimeMillis();
                if (now - told > 60) { told = now; h.tell(j); moved.run(); }
            }
        } finally {
            c.disconnect();
        }
        if (j.done < j.app.size) throw new IOException("cut short");
        if (!Seal.hex(d.digest()).equals(j.app.sum)) throw new Hub.Trouble("The download isn't the file the store checked, so it was thrown away. Try again later.");
        h.tell(j);
    }

    private static void install(Context c, Hub.Job j, File f) throws IOException {
        PackageManager m = c.getPackageManager();
        PackageInfo p = m.getPackageArchiveInfo(f.getPath(), 0);
        if (p == null || !j.app.pack.equals(p.packageName)) throw new Hub.Trouble("This phone can't read the app. It may need a newer Android.");
        PackageInstaller in = m.getPackageInstaller();
        PackageInstaller.SessionParams s = new PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL);
        s.setAppPackageName(j.app.pack);
        s.setSize(f.length());
        s.setInstallReason(PackageManager.INSTALL_REASON_USER);
        if (Build.VERSION.SDK_INT >= 31) s.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED);   // Android still asks unless it's an update to something this app put on
        if (Build.VERSION.SDK_INT >= 33) s.setPackageSource(PackageInstaller.PACKAGE_SOURCE_STORE);
        int id = in.createSession(s);
        boolean sent = false;
        try (PackageInstaller.Session to = in.openSession(id)) {
            try (InputStream a = new FileInputStream(f); OutputStream b = to.openWrite("app.apk", 0, f.length())) {
                byte[] x = new byte[65536];
                for (int n; (n = a.read(x)) > 0; ) b.write(x, 0, n);
                to.fsync(b);
            }
            Intent i = new Intent(c, Told.class).putExtra("app", j.app.id);
            IntentSender t = PendingIntent.getBroadcast(c, id, i, PendingIntent.FLAG_UPDATE_CURRENT | (Build.VERSION.SDK_INT >= 31 ? PendingIntent.FLAG_MUTABLE : 0)).getIntentSender();
            j.asking = true;
            to.commit(t);
            sent = true;
        } finally {
            if (!sent) { j.asking = false; in.abandonSession(id); }
        }
    }
}
