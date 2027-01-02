package xyz.etworks.edxhub;

import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.os.Build;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

/** E_DX Rose, light and dark, and the handful of pieces every screen is made of. */
final class Ui {
    static final int FULL = ViewGroup.LayoutParams.MATCH_PARENT, WRAP = ViewGroup.LayoutParams.WRAP_CONTENT;
    final Context c;
    final boolean light;
    final int page, raise, line, ink, bright, dim, link, go, onGo;
    final Typeface serif, sans, bold;

    Ui(Context c) {
        this.c = c;
        light = c.getResources().getBoolean(R.bool.light);
        page = light ? 0xfffbf4f5 : 0xff160c12;
        raise = light ? 0xfff5e9ec : 0xff24131b;
        line = light ? 0xffdcc0c7 : 0xff4a2735;
        ink = light ? 0xff3a2430 : 0xfff1dfe3;
        bright = light ? 0xff22121a : 0xfffff4f6;
        dim = light ? 0xff5c4452 : 0xffb9a0a7;
        link = light ? 0xff8a3449 : 0xfff3c1c9;
        go = light ? 0xff933f53 : 0xffe7a3ad;
        onGo = light ? 0xffffffff : 0xff1c0d14;
        serif = face("Gelasio", 700);
        sans = face("SourceSans3", 400);
        bold = face("SourceSans3", 650);
    }

    private Typeface face(String n, int weight) { return new Typeface.Builder(c.getAssets(), "fonts/" + n + ".ttf").setFontVariationSettings("'wght' " + weight).setFallback(n.equals("Gelasio") ? "serif" : "sans-serif").build(); }

    int dp(float v) { return Math.round(v * c.getResources().getDisplayMetrics().density); }

    TextView text(CharSequence s, float sp, int colour, Typeface f) {
        TextView t = new TextView(c);
        t.setText(s);
        t.setTextSize(sp);
        t.setTextColor(colour);
        t.setTypeface(f);
        t.setLineSpacing(0, f == serif ? 1.02f : 1.14f);
        return t;
    }

    TextView words(CharSequence s) { return text(s, 17, ink, sans); }
    TextView quiet(CharSequence s) { return text(s, 16, dim, sans); }

    TextView heading(CharSequence s, float sp) {
        TextView t = text(s, sp, bright, serif);
        if (Build.VERSION.SDK_INT >= 28) t.setAccessibilityHeading(true);
        return t;
    }

    LinearLayout down() { LinearLayout l = new LinearLayout(c); l.setOrientation(LinearLayout.VERTICAL); return l; }
    LinearLayout across() { LinearLayout l = new LinearLayout(c); l.setGravity(Gravity.CENTER_VERTICAL); return l; }

    /** Where a piece goes: its size, its share of what's left, and the gap above it. */
    LinearLayout.LayoutParams at(int w, int h, float share, float above) {
        LinearLayout.LayoutParams p = new LinearLayout.LayoutParams(w, h, share);
        p.topMargin = dp(above);
        return p;
    }

    GradientDrawable box(int fill, int edge) {
        GradientDrawable g = new GradientDrawable();
        g.setColor(fill);
        g.setCornerRadius(dp(4));
        if (edge != 0) g.setStroke(dp(1), edge);
        return g;
    }

    void press(View v, GradientDrawable look) {
        v.setBackground(new RippleDrawable(ColorStateList.valueOf(go & 0xffffff | 0x40000000), look, look == null ? box(0xffffffff, 0) : null));
        v.setFocusable(true);
    }

    Button button(CharSequence s, boolean strong, Runnable r) {
        Button b = new Button(c, null, 0);
        b.setText(s);
        b.setAllCaps(false);
        b.setTextSize(16);
        b.setTypeface(bold);
        b.setTextColor(strong ? onGo : bright);
        b.setGravity(Gravity.CENTER);
        b.setMinHeight(dp(48));
        b.setMinWidth(dp(84));
        b.setPadding(dp(18), dp(8), dp(18), dp(8));
        press(b, box(strong ? go : raise, strong ? 0 : line));
        b.setOnClickListener(v -> r.run());
        return b;
    }

    TextView linkTo(CharSequence s, Runnable r) {
        Button t = new Button(c, null, 0);
        t.setText(s);
        t.setAllCaps(false);
        t.setTextSize(16);
        t.setTypeface(sans);
        t.setTextColor(link);
        t.setPaintFlags(t.getPaintFlags() | android.graphics.Paint.UNDERLINE_TEXT_FLAG);
        t.setMinHeight(dp(48));
        t.setGravity(Gravity.CENTER_VERTICAL | Gravity.START);
        t.setPadding(0, 0, dp(16), 0);
        press(t, null);
        t.setOnClickListener(v -> r.run());
        return t;
    }
}
