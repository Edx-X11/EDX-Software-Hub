package xyz.etworks.edxhub;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.util.LruCache;
import android.widget.ImageView;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** Icons and screenshots, kept so they're there at once next time. */
final class Pics {
    private final Hub hub;
    private final ExecutorService some = Executors.newFixedThreadPool(3);
    private final LruCache<String, Bitmap> near = new LruCache<String, Bitmap>((int) Math.min(48 << 20, Runtime.getRuntime().maxMemory() / 6)) {
        @Override protected int sizeOf(String k, Bitmap b) { return b.getByteCount(); }
    };

    Pics(Hub h) { hub = h; }

    /** `sum` is the picture's checksum, or null where the list doesn't give one. */
    void show(ImageView v, String url, String sum, int wide) {
        v.setTag(url);
        if (url.isEmpty()) return;
        Bitmap had = near.get(url);
        if (had != null) { v.setImageBitmap(had); return; }
        some.execute(() -> {
            Bitmap b = near.get(url);
            if (b == null) {
                // the store changes a picture without changing its name, so the list's own date is part of this one's
                File f = new File(hub.context.getCacheDir(), "pic-" + (sum != null ? sum : Seal.hex(Seal.sha256().digest((url + hub.prefs.getLong("newest", 0) / 604800).getBytes(StandardCharsets.UTF_8)))));
                try {
                    byte[] d;
                    if (f.isFile()) d = Files.readAllBytes(f.toPath());
                    else {
                        d = Hub.fetch(url, 4 << 20);
                        if (sum != null && !Seal.hex(Seal.sha256().digest(d)).equals(sum)) return;
                        File t = new File(f.getPath() + "." + System.nanoTime());
                        try (FileOutputStream o = new FileOutputStream(t)) { o.write(d); }
                        t.renameTo(f);
                    }
                    BitmapFactory.Options o = new BitmapFactory.Options();
                    o.inJustDecodeBounds = true;
                    BitmapFactory.decodeByteArray(d, 0, d.length, o);
                    o.inSampleSize = Math.max(1, Integer.highestOneBit(Math.max(1, o.outWidth / Math.max(1, wide))));
                    o.inJustDecodeBounds = false;
                    b = BitmapFactory.decodeByteArray(d, 0, d.length, o);
                } catch (IOException e) {
                    return;   // it does without
                }
                if (b == null) { f.delete(); return; }
                near.put(url, b);
            }
            Bitmap x = b;
            hub.main.post(() -> { if (url.equals(v.getTag())) v.setImageBitmap(x); });
        });
    }
}
