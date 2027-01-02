package xyz.etworks.edxhub;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.provider.Settings;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.view.Gravity;
import android.view.View;
import android.view.inputmethod.EditorInfo;
import android.widget.EditText;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Switch;
import android.widget.TextView;
import java.time.Instant;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.time.format.DateTimeParseException;
import java.time.format.FormatStyle;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** The store on a phone. */
public final class Main extends Activity implements Hub.Watcher {
    private static final int MAY_INSTALL = 1;
    private static Pics pics;
    private Hub hub;
    private Ui ui;
    private FrameLayout all;
    private ScrollView front, page;
    private LinearLayout list, tabs;
    private EditText find;
    private boolean mine;
    private App open;
    private App[] after;   // what to fetch once Android says this app may install others
    private final Map<String, List<Loom>> looms = new HashMap<>();

    private static final class Loom { Cloth cloth; TextView said; }

    @Override protected void onCreate(Bundle was) {
        super.onCreate(was);
        hub = Hub.of(this);
        if (pics == null) pics = new Pics(hub);
        ui = new Ui(this);
        all = new FrameLayout(this);
        setContentView(all);
        front = scroll();
        LinearLayout in = ui.down();
        edges(in);
        in.addView(ui.heading("EDX Hub", 36));
        in.addView(ui.quiet("Free apps from Glasgow for your phone."), ui.at(Ui.FULL, Ui.WRAP, 0, 4));
        find = new EditText(this);
        find.setHint("Find an app");
        find.setContentDescription("Find an app");
        find.setTextSize(17);
        find.setTypeface(ui.sans);
        find.setTextColor(ui.bright);
        find.setHintTextColor(ui.dim);
        find.setSingleLine();
        find.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        find.setImeOptions(EditorInfo.IME_ACTION_SEARCH);
        find.setBackground(ui.box(ui.raise, ui.line));
        find.setPadding(ui.dp(14), ui.dp(12), ui.dp(14), ui.dp(12));
        find.setMinHeight(ui.dp(50));
        find.addTextChangedListener(new TextWatcher() {
            @Override public void beforeTextChanged(CharSequence s, int a, int b, int c) {}
            @Override public void onTextChanged(CharSequence s, int a, int b, int c) {}
            @Override public void afterTextChanged(Editable e) { fill(); }
        });
        in.addView(find, ui.at(Ui.FULL, Ui.WRAP, 0, 18));
        tabs = ui.across();
        in.addView(tabs, ui.at(Ui.FULL, Ui.WRAP, 0, 12));
        list = ui.down();
        in.addView(list, ui.at(Ui.FULL, Ui.WRAP, 0, 0));
        front.addView(in);
        all.addView(front);
        if (was != null) {
            mine = was.getBoolean("mine");
            open = hub.find(was.getString("open", ""));
        } else asked(getIntent());
        draw();
        Look.everyDay(this);
        if (System.currentTimeMillis() - hub.prefs.getLong("looked", 0) > 15 * 60_000 || hub.apps.isEmpty()) hub.refresh();
    }

    private ScrollView scroll() {
        ScrollView s = new ScrollView(this);
        s.setBackgroundColor(ui.page);
        s.setFillViewport(true);
        return s;
    }

    /** Room at the sides, and on a wide screen the words stay a comfortable width. */
    private void edges(LinearLayout l) {
        int w = getResources().getDisplayMetrics().widthPixels, side = Math.max(ui.dp(20), (w - ui.dp(620)) / 2);
        l.setPadding(side, ui.dp(24), side, ui.dp(40));
    }

    @Override protected void onSaveInstanceState(Bundle b) {
        super.onSaveInstanceState(b);
        b.putBoolean("mine", mine);
        if (open != null) b.putString("open", open.id);
    }

    /** Apps come and go by other ways too, such as Android's own settings. */
    private final BroadcastReceiver comings = new BroadcastReceiver() {
        @Override public void onReceive(Context c, Intent i) { hub.lookAgain(); }
    };

    @Override protected void onStart() {
        super.onStart();
        hub.watcher = this;
        IntentFilter f = new IntentFilter(Intent.ACTION_PACKAGE_ADDED);
        f.addAction(Intent.ACTION_PACKAGE_REPLACED);
        f.addAction(Intent.ACTION_PACKAGE_REMOVED);
        f.addDataScheme("package");
        registerReceiver(comings, f);   // only Android itself can send these
        hub.lookAgain();
    }

    @Override protected void onStop() {
        unregisterReceiver(comings);
        if (hub.watcher == this) hub.watcher = null;
        super.onStop();
    }

    /** Once the first app's on and Android has finished asking about it, there's a reason to ask about notifications. */
    @Override public void onWindowFocusChanged(boolean on) {
        super.onWindowFocusChanged(on);
        if (on && hub.jobs.isEmpty() && hub.prefs.getBoolean("some", false)) mayTell();
    }

    @Override protected void onNewIntent(Intent i) { super.onNewIntent(i); asked(i); draw(); }

    /** edxhub://app/thistle, from the website. It only ever opens the page: getting the app is still a press. */
    private void asked(Intent i) {
        Uri u = i == null ? null : i.getData();
        if (u == null || !"edxhub".equals(u.getScheme()) || u.getLastPathSegment() == null) return;
        App a = hub.find(u.getLastPathSegment());
        if (a != null) open = a;
        else wanted = u.getLastPathSegment();
    }

    private String wanted;   // asked for before the first list had come

    @Override public void onBackPressed() {
        if (open != null) { open = null; draw(); }
        else if (find.length() > 0) find.setText("");
        else if (mine) { mine = false; draw(); }
        else super.onBackPressed();
    }

    // ------------------------------------------------------------ drawing

    @Override public void changed() {
        if (wanted != null && hub.find(wanted) != null) { open = hub.find(wanted); wanted = null; }
        draw();
        if (hasWindowFocus()) onWindowFocusChanged(true);
    }

    @Override public void moved(Hub.Job j) {
        List<Loom> ls = looms.get(j.app.id);
        if (ls != null) for (Loom l : ls) show(l, j);
    }

    private void draw() {
        looms.clear();
        fill();
        if (open == null) {
            if (page != null) { all.removeView(page); page = null; }
            front.setVisibility(View.VISIBLE);
            return;
        }
        App now = hub.find(open.id);
        if (now != null) open = now;
        int at = page != null && open.id.equals(page.getTag()) ? page.getScrollY() : 0;
        ScrollView p = scroll(), old = page;
        p.setTag(open.id);
        p.addView(one(open));
        page = p;
        all.addView(p);
        if (old != null) all.removeView(old);
        front.setVisibility(View.GONE);
        p.post(() -> p.scrollTo(0, at));
    }

    private void tab(String s, boolean on, Runnable r) {
        TextView b = ui.button(s, on, r);
        b.setSelected(on);
        LinearLayout.LayoutParams p = ui.at(0, Ui.WRAP, 1, 0);
        if (tabs.getChildCount() > 0) p.leftMargin = ui.dp(8);
        tabs.addView(b, p);
    }

    private void fill() {
        if (open == null) looms.clear();
        List<App> apps = hub.apps, older = hub.older();
        int here = 0;
        for (App a : apps) if (a.state != App.NOT_HERE) here++;
        tabs.removeAllViews();
        tab("All apps", !mine, () -> { mine = false; draw(); });
        tab("On this phone" + (here > 0 ? " (" + here + ")" : ""), mine, () -> { mine = true; draw(); });
        list.removeAllViews();
        if (!hub.trouble.isEmpty()) {
            TextView t = ui.words(hub.trouble);
            t.setBackground(ui.box(ui.raise, ui.go));
            t.setPadding(ui.dp(14), ui.dp(12), ui.dp(14), ui.dp(12));
            list.addView(t, ui.at(Ui.FULL, Ui.WRAP, 0, 18));
        }
        if (apps.isEmpty()) {
            if (hub.looking) list.addView(ui.quiet("Getting the list…"), ui.at(Ui.FULL, Ui.WRAP, 0, 28));
            else if (hub.trouble.isEmpty()) list.addView(ui.quiet("The store has nothing for this phone yet."), ui.at(Ui.FULL, Ui.WRAP, 0, 28));
            else list.addView(ui.button("Try again", true, hub::refresh), ui.at(Ui.WRAP, Ui.WRAP, 0, 18));
            return;
        }
        String q = find.getText().toString().toLowerCase(Locale.ROOT).trim();
        if (!older.isEmpty() && q.isEmpty()) {
            LinearLayout l = ui.across();
            l.addView(ui.heading(older.size() == 1 ? "1 update" : older.size() + " updates", 22), ui.at(0, Ui.WRAP, 1, 0));
            boolean waiting = false;
            for (App a : older) { Hub.Job j = hub.jobs.get(a.id); if (j == null || j.failed != null) waiting = true; }
            if (waiting && older.size() > 1) l.addView(ui.button("Update all", true, () -> get(last(older))));
            list.addView(l, ui.at(Ui.FULL, Ui.WRAP, 0, 26));
            for (App a : older) list.addView(card(a, false), ui.at(Ui.FULL, Ui.WRAP, 0, 14));
        }
        Map<String, List<App>> shelves = new LinkedHashMap<>();
        for (String s : new String[] { "Everyday", "Files", "Games and Minecraft", "Terminal and code" }) shelves.put(s, new ArrayList<>());
        int n = 0;
        for (App a : apps) {
            boolean fits = true;
            for (String w : q.split("\\s+")) fits &= a.words.contains(w);
            if (!fits || mine && a.state == App.NOT_HERE || q.isEmpty() && a.state == App.OLDER) continue;
            shelves.computeIfAbsent(a.shelf, k -> new ArrayList<>()).add(a);
            n++;
        }
        for (Map.Entry<String, List<App>> s : shelves.entrySet()) {
            if (s.getValue().isEmpty()) continue;
            if (!mine) list.addView(ui.heading(s.getKey(), 24), ui.at(Ui.FULL, Ui.WRAP, 0, 34));
            for (App a : s.getValue()) list.addView(card(a, !mine), ui.at(Ui.FULL, Ui.WRAP, 0, mine ? 18 : 16));
        }
        if (n == 0 && (!q.isEmpty() || older.isEmpty())) list.addView(ui.quiet(!q.isEmpty() ? "Nothing here matches that. Try another word." : "None of the store's apps are on this phone yet."), ui.at(Ui.FULL, Ui.WRAP, 0, 28));
        if (q.isEmpty()) foot();
    }

    private void foot() {
        View rule = new View(this);
        rule.setBackgroundColor(ui.line);
        list.addView(rule, ui.at(Ui.FULL, Math.max(1, ui.dp(1)), 0, 40));
        if (Build.VERSION.SDK_INT >= 31) {
            Switch s = new Switch(this);
            s.setText("Update apps by themselves on Wi-Fi");
            s.setTextSize(17);
            s.setTypeface(ui.sans);
            s.setTextColor(ui.ink);
            s.setMinHeight(ui.dp(52));
            s.setChecked(hub.prefs.getBoolean("alone", false));
            s.setOnCheckedChangeListener((v, on) -> {
                hub.prefs.edit().putBoolean("alone", on).apply();
                Look.everyDay(this);
                if (on) mayTell();
            });
            list.addView(s, ui.at(Ui.FULL, Ui.WRAP, 0, 14));
            list.addView(ui.quiet("Once a day, for apps you got here. Android might still ask about some."));
        }
        long when = hub.prefs.getLong("looked", 0);
        TextView t = ui.quiet(hub.looking ? "Looking for updates…" : when == 0 ? "" : "Last looked " + android.text.format.DateUtils.getRelativeTimeSpanString(when, Math.max(when, System.currentTimeMillis()), 60_000) + ".");
        list.addView(t, ui.at(Ui.FULL, Ui.WRAP, 0, 18));
        if (!hub.looking) list.addView(ui.linkTo("Look for updates now", hub::refresh), ui.at(Ui.WRAP, Ui.WRAP, 0, 0));
        list.addView(ui.linkTo("The EDX Hub on the web", () -> web(Where.URL + "/")), ui.at(Ui.WRAP, Ui.WRAP, 0, 0));
        list.addView(ui.quiet("EDX Hub " + Where.VERSION + ", by Maddie/Matta (E_DX). Nothing about you or your phone is collected."), ui.at(Ui.FULL, Ui.WRAP, 0, 8));
    }

    private ImageView icon(App a, int size) {
        ImageView i = new ImageView(this);
        i.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        pics.show(i, a.icon, a.iconSum, ui.dp(size));
        return i;
    }

    /** A screenshot, as wide as there's room for. */
    private View shot(App a) {
        ImageView s = new ImageView(this) {
            @Override protected void onMeasure(int w, int h) { int x = MeasureSpec.getSize(w); setMeasuredDimension(x, x * 10 / 16); }
        };
        s.setScaleType(ImageView.ScaleType.CENTER_CROP);
        s.setBackground(ui.box(ui.raise, ui.line));
        s.setPadding(ui.dp(1), ui.dp(1), ui.dp(1), ui.dp(1));
        s.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        pics.show(s, a.shot, null, getResources().getDisplayMetrics().widthPixels);
        return s;
    }

    private View card(App a, boolean big) {
        LinearLayout c = ui.down();
        LinearLayout see = ui.down();
        if (big) see.addView(shot(a), ui.at(Ui.FULL, Ui.WRAP, 0, 0));
        LinearLayout r = ui.across();
        r.addView(icon(a, 48), new LinearLayout.LayoutParams(ui.dp(48), ui.dp(48)));
        LinearLayout w = ui.down();
        w.setPadding(ui.dp(14), 0, ui.dp(12), 0);
        w.addView(ui.text(a.name, 20, ui.bright, ui.serif));
        w.addView(ui.quiet(a.state == App.OLDER ? a.here + " to " + a.version + ", " + a.megabytes() : a.summary));
        r.addView(w, ui.at(0, Ui.WRAP, 1, 0));
        see.setOnClickListener(v -> { open = a; draw(); });
        see.setPadding(0, 0, 0, ui.dp(4));
        ui.press(see, null);
        see.setContentDescription(a.name + ". " + a.summary);
        Hub.Job j = hub.jobs.get(a.id);
        if (j == null) r.addView(act(a), ui.at(Ui.WRAP, Ui.WRAP, 0, 0));
        see.addView(r, ui.at(Ui.FULL, Ui.WRAP, 0, big ? 12 : 0));
        c.addView(see);
        if (j != null) c.addView(loom(j), ui.at(Ui.FULL, Ui.WRAP, 0, 8));
        return c;
    }

    /** The one thing you'd most likely want to do with it. */
    private View act(App a) {
        switch (a.state) {
            case App.NOT_HERE: return named(ui.button("Get", true, () -> get(a)), "Get " + a.name);
            case App.OLDER: return named(ui.button("Update", true, () -> get(a)), "Update " + a.name);
            case App.SOMEBODY_ELSES: return named(ui.button("Replace", false, () -> replace(a)), "Replace " + a.name);
            default:
                if (a.pack.equals(getPackageName())) return ui.quiet("You're using it");
                return named(ui.button("Open", false, () -> start(a)), "Open " + a.name);
        }
    }

    private static View named(View v, String s) { v.setContentDescription(s); return v; }

    private View loom(Hub.Job j) {
        LinearLayout l = ui.down();
        if (j.failed != null) {
            TextView t = ui.words(j.failed);
            l.addView(t);
            LinearLayout r = ui.across();
            r.addView(ui.button("Try again", true, () -> get(j.app)));
            LinearLayout.LayoutParams p = ui.at(Ui.WRAP, Ui.WRAP, 0, 0);
            p.leftMargin = ui.dp(10);
            r.addView(ui.button("Leave it", false, () -> { hub.jobs.remove(j.app.id); draw(); }), p);
            l.addView(r, ui.at(Ui.FULL, Ui.WRAP, 0, 8));
            return l;
        }
        Loom m = new Loom();
        m.cloth = new Cloth(this, j.app.sum, ui, true);
        l.addView(m.cloth, ui.at(Ui.FULL, ui.dp(26), 0, 0));
        LinearLayout r = ui.across();
        m.said = ui.quiet("");
        r.addView(m.said, ui.at(0, Ui.WRAP, 1, 0));
        if (!j.asking) r.addView(ui.linkTo("Stop", () -> { j.stop = true; if (!j.going) { hub.jobs.remove(j.app.id); draw(); } }));
        l.addView(r);
        looms.computeIfAbsent(j.app.id, k -> new ArrayList<>()).add(m);
        show(m, j);
        return l;
    }

    private void show(Loom l, Hub.Job j) {
        l.cloth.part(j.asking ? 1 : (float) j.done / j.app.size);
        l.said.setText(j.asking ? "Putting it on…" : !j.going ? "Waiting its turn" : App.megabytes(j.done) + " of " + j.app.megabytes());
    }

    private View one(App a) {
        LinearLayout l = ui.down();
        edges(l);
        l.addView(ui.linkTo("All apps", this::onBackPressed), ui.at(Ui.WRAP, Ui.WRAP, 0, 0));
        LinearLayout t = ui.across();
        t.addView(icon(a, 72), new LinearLayout.LayoutParams(ui.dp(72), ui.dp(72)));
        LinearLayout w = ui.down();
        w.setPadding(ui.dp(16), 0, 0, 0);
        w.addView(ui.heading(a.name, 30));
        w.addView(ui.quiet(a.summary), ui.at(Ui.FULL, Ui.WRAP, 0, 2));
        t.addView(w, ui.at(0, Ui.WRAP, 1, 0));
        l.addView(t, ui.at(Ui.FULL, Ui.WRAP, 0, 6));
        Hub.Job j = hub.jobs.get(a.id);
        if (j != null) l.addView(loom(j), ui.at(Ui.FULL, Ui.WRAP, 0, 20));
        else {
            LinearLayout r = ui.across();
            r.addView(act(a), ui.at(0, Ui.WRAP, 1, 0));
            if (a.state != App.NOT_HERE && !a.pack.equals(getPackageName())) {
                LinearLayout.LayoutParams p = ui.at(0, Ui.WRAP, 1, 0);
                p.leftMargin = ui.dp(10);
                r.addView(named(ui.button("Remove", false, () -> remove(a)), "Remove " + a.name), p);
            }
            l.addView(r, ui.at(Ui.FULL, Ui.WRAP, 0, 20));
            l.addView(ui.quiet(a.state == App.NOT_HERE ? "Version " + a.version + ", " + a.megabytes() : a.state == App.OLDER ? "You have " + a.here + ". " + a.version + " is out, " + a.megabytes() + "." : a.state == App.SOMEBODY_ELSES ? "You have " + a.here + ", from somewhere else." : "You have " + a.here + ", the newest."), ui.at(Ui.FULL, Ui.WRAP, 0, 8));
        }
        if (!a.needs.isEmpty()) l.addView(ui.words("It needs " + a.needs + "."), ui.at(Ui.FULL, Ui.WRAP, 0, 8));
        l.addView(shot(a), ui.at(Ui.FULL, Ui.WRAP, 0, 22));
        for (String s : a.about) {
            LinearLayout b = ui.across();
            b.setGravity(Gravity.TOP);
            TextView dot = ui.text("•", 17, ui.go, ui.sans);
            dot.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
            dot.setPadding(0, 0, ui.dp(10), 0);
            b.addView(dot);
            b.addView(ui.words(s), ui.at(0, Ui.WRAP, 1, 0));
            l.addView(b, ui.at(Ui.FULL, Ui.WRAP, 0, 10));
        }
        l.addView(new Cloth(this, a.sum, ui, false), ui.at(Ui.FULL, ui.dp(48), 0, 26));
        l.addView(ui.quiet("Its seal"), ui.at(Ui.FULL, Ui.WRAP, 0, 10));
        l.addView(ui.text(Seal.words(a.sum), 20, ui.bright, ui.serif));
        l.addView(ui.quiet("The cloth and the words are worked out from the exact file. The whole file is checked before Android sees it."), ui.at(Ui.FULL, Ui.WRAP, 0, 6));
        String day = "";
        try {
            day = " It joined the store on " + DateTimeFormatter.ofLocalizedDate(FormatStyle.LONG).withZone(ZoneId.systemDefault()).format(Instant.parse(a.listed)) + ".";
        } catch (DateTimeParseException e) {
            // it does without
        }
        l.addView(ui.quiet((a.licence.isEmpty() || a.licence.startsWith("See") ? "" : a.licence + " licence.") + day), ui.at(Ui.FULL, Ui.WRAP, 0, 18));
        if (!a.homepage.isEmpty()) l.addView(ui.linkTo("Website", () -> web(a.homepage)), ui.at(Ui.WRAP, Ui.WRAP, 0, 6));
        if (!a.source.isEmpty()) l.addView(ui.linkTo("Source code", () -> web(a.source)), ui.at(Ui.WRAP, Ui.WRAP, 0, 0));
        return l;
    }

    // ------------------------------------------------------------ doing

    /** The hub itself goes last: Android stops it to put the new one on. */
    private App[] last(List<App> l) {
        List<App> o = new ArrayList<>(l);
        o.sort((a, b) -> Boolean.compare(a.pack.equals(getPackageName()), b.pack.equals(getPackageName())));
        return o.toArray(new App[0]);
    }

    private void get(App... apps) {
        if (getPackageManager().canRequestPackageInstalls()) { Carrier.fetch(this, apps); return; }
        after = apps;
        new AlertDialog.Builder(this).setTitle("Let EDX Hub put apps on").setMessage("Android asks once whether an app may install others. On the next screen, switch it on for EDX Hub, then come back.")
                .setPositiveButton("Next", (d, w) -> {
                    try {
                        startActivityForResult(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES, Uri.parse("package:" + getPackageName())), MAY_INSTALL);
                    } catch (ActivityNotFoundException e) {
                        say("This device doesn't let other stores put apps on.");
                    }
                }).setNegativeButton("Not now", null).show();
    }

    @Override protected void onActivityResult(int what, int how, Intent i) {
        if (what != MAY_INSTALL || after == null) return;
        App[] a = after;
        after = null;
        if (getPackageManager().canRequestPackageInstalls()) Carrier.fetch(this, a);
    }

    /** For "there's an update", and how a download is getting on while you're elsewhere. Asked once. */
    private void mayTell() {
        if (Build.VERSION.SDK_INT < 33 || checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED || hub.prefs.getBoolean("asked", false)) return;
        hub.prefs.edit().putBoolean("asked", true).apply();
        requestPermissions(new String[] { Manifest.permission.POST_NOTIFICATIONS }, 2);
    }

    private void replace(App a) {
        new AlertDialog.Builder(this).setTitle("This " + a.name + " came from somewhere else").setMessage("It's signed with another key than the store's, such as an old test version, so Android won't update it. You'd have to remove it first, and that deletes whatever it has saved. Save anything you want to keep.")
                .setPositiveButton("Remove it", (d, w) -> remove(a)).setNegativeButton("Keep it", null).show();
    }

    private void remove(App a) { startActivity(new Intent(Intent.ACTION_DELETE, Uri.parse("package:" + a.pack))); }

    private void start(App a) {
        Intent i = getPackageManager().getLaunchIntentForPackage(a.pack);
        if (i == null) { say(a.name + " doesn't have a window to open."); return; }
        startActivity(i);
    }

    private void web(String url) {
        if (!url.startsWith("https://")) return;
        try {
            startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(url)));
        } catch (ActivityNotFoundException e) {
            say("There's no browser on this device.");
        }
    }

    private void say(String s) { new AlertDialog.Builder(this).setMessage(s).setPositiveButton("OK", null).show(); }
}
