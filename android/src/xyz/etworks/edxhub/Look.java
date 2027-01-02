package xyz.etworks.edxhub;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.os.Build;
import java.util.List;

/** Looks for updates once a day, and puts them on by itself if you've asked for that. */
public final class Look extends JobService {
    private static final int JOB = 1, NOTE = 2;
    private volatile Hub.Job going;

    static void everyDay(Context c) {
        boolean alone = Hub.of(c).prefs.getBoolean("alone", false);
        JobInfo.Builder b = new JobInfo.Builder(JOB, new ComponentName(c, Look.class)).setPeriodic(24 * 3600_000L).setPersisted(true).setRequiredNetworkType(alone ? JobInfo.NETWORK_TYPE_UNMETERED : JobInfo.NETWORK_TYPE_ANY);
        JobScheduler s = c.getSystemService(JobScheduler.class);
        JobInfo was = s.getPendingJob(JOB);
        if (was == null || was.getNetworkType() != (alone ? JobInfo.NETWORK_TYPE_UNMETERED : JobInfo.NETWORK_TYPE_ANY)) s.schedule(b.build());
    }

    @Override public boolean onStartJob(JobParameters p) {
        new Thread(() -> {
            Hub h = Hub.of(this);
            h.refreshNow();
            List<App> old = h.older();
            if (h.prefs.getBoolean("alone", false) && Build.VERSION.SDK_INT >= 31 && getPackageManager().canRequestPackageInstalls())
                for (App a : old) {
                    if (h.jobs.containsKey(a.id) || a.pack.equals(getPackageName())) continue;   // the hub itself would stop halfway through the rest
                    Hub.Job j = going = new Hub.Job(a);
                    h.jobs.put(a.id, j);
                    Carrier.carry(this, j, () -> {});
                    if (j.stop) break;
                }
            else if (!old.isEmpty() && h.watcher == null) tell(old);
            jobFinished(p, false);
        }, "look").start();
        return true;
    }

    private void tell(List<App> old) {
        StringBuilder n = new StringBuilder();
        for (App a : old) n.append(n.length() == 0 ? "" : ", ").append(a.name);
        Carrier.channels(this);
        getSystemService(NotificationManager.class).notify(NOTE, new Notification.Builder(this, Carrier.UPDATES).setSmallIcon(R.drawable.ic_note).setColor(0xff933f53)
                .setContentTitle(old.size() == 1 ? "There's an update" : old.size() + " updates").setContentText(n).setAutoCancel(true).setContentIntent(Carrier.home(this)).build());
    }

    @Override public boolean onStopJob(JobParameters p) {
        Hub.Job j = going;
        if (j != null) j.stop = true;
        return false;
    }
}
