package xyz.etworks.edxhub;

import android.app.Notification;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageInstaller;

/** Hears from Android how putting an app on went. */
public final class Told extends BroadcastReceiver {
    @Override public void onReceive(Context c, Intent i) {
        Hub h = Hub.of(c);
        String id = i.getStringExtra("app");
        if (id == null) return;
        Hub.Job j = h.jobs.get(id);
        NotificationManager m = c.getSystemService(NotificationManager.class);
        int note = 1000 + (id.hashCode() & 0xffff);
        switch (i.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
            case PackageInstaller.STATUS_PENDING_USER_ACTION: {
                @SuppressWarnings("deprecation") Intent ask = i.getParcelableExtra(Intent.EXTRA_INTENT);
                if (ask == null) return;
                ask.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
                if (h.watcher != null) { c.startActivity(ask); return; }
                // Nobody's looking at the hub, so the question waits in a notification
                Carrier.channels(c);
                App a = h.find(id);
                m.notify(note, new Notification.Builder(c, Carrier.UPDATES).setSmallIcon(R.drawable.ic_note).setColor(0xff933f53).setContentTitle((a == null ? "An app" : a.name) + " is ready").setContentText("Press to put it on").setAutoCancel(true)
                        .setContentIntent(PendingIntent.getActivity(c, note, ask, PendingIntent.FLAG_IMMUTABLE | PendingIntent.FLAG_UPDATE_CURRENT)).build());
                return;
            }
            case PackageInstaller.STATUS_SUCCESS:
                h.prefs.edit().putBoolean("some", true).apply();
                h.jobs.remove(id);
                break;
            case PackageInstaller.STATUS_FAILURE_ABORTED:   // they said no
                h.jobs.remove(id);
                break;
            case PackageInstaller.STATUS_FAILURE_CONFLICT: fail(j, "There's another copy on this phone that somebody else signed. Remove it first, then try again."); break;
            case PackageInstaller.STATUS_FAILURE_STORAGE: fail(j, "There isn't enough space on this phone."); break;
            case PackageInstaller.STATUS_FAILURE_INCOMPATIBLE: fail(j, "It doesn't run on this phone. It may need a newer Android."); break;
            case PackageInstaller.STATUS_FAILURE_BLOCKED: fail(j, "Something on this phone stopped it, such as Play Protect or a work profile's rules."); break;
            default: fail(j, "Android couldn't put it on. " + (i.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE) == null ? "" : i.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)));
        }
        m.cancel(note);
        h.lookAgain();
    }

    private static void fail(Hub.Job j, String why) {
        if (j == null) return;
        j.asking = false;
        j.failed = why;
    }
}
