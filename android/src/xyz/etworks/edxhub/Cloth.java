package xyz.etworks.edxhub;

import android.content.Context;
import android.graphics.Bitmap;
import android.graphics.BitmapShader;
import android.graphics.Canvas;
import android.graphics.Matrix;
import android.graphics.Paint;
import android.graphics.Shader;
import android.view.View;

/** A download's own tartan. While it's on its way, the cloth is woven across as far as it's got. */
final class Cloth extends View {
    private final Paint cloth = new Paint(), bare = new Paint(), edge = new Paint();
    private final boolean loom;
    private float part = 1;

    Cloth(Context c, String sum, Ui ui, boolean loom) {
        super(c);
        this.loom = loom;
        int[] t = Seal.threads(sum), px = new int[t.length * 3 * t.length * 3];
        int n = t.length * 3;   // the twill repeats every three threads
        for (int y = 0; y < n; y++) for (int x = 0; x < n; x++) px[y * n + x] = (x + y) % 3 == 0 ? t[y % t.length] : t[x % t.length];
        BitmapShader s = new BitmapShader(Bitmap.createBitmap(px, n, n, Bitmap.Config.RGB_565), Shader.TileMode.REPEAT, Shader.TileMode.REPEAT);
        Matrix m = new Matrix();
        float z = Math.max(1, Math.round(getResources().getDisplayMetrics().density * 1.4f));
        m.setScale(z, z);
        s.setLocalMatrix(m);
        cloth.setShader(s);
        bare.setColor(ui.raise);
        edge.setColor(ui.bright);
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
    }

    void part(float p) { part = Math.max(0, Math.min(1, p)); invalidate(); }

    @Override protected void onDraw(Canvas c) {
        int w = getWidth(), h = getHeight();
        float x = loom ? w * part : w;
        if (x < w) c.drawRect(x, 0, w, h, bare);
        c.drawRect(0, 0, x, h, cloth);
        if (loom && x < w) c.drawRect(x, 0, x + 2 * getResources().getDisplayMetrics().density, h, edge);
    }
}
