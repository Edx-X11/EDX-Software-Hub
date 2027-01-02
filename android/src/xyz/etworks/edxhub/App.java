package xyz.etworks.edxhub;

import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** One app in the store, with the download that fits this phone, and what this phone has of it. */
final class App {
    static final int NOT_HERE = 0, UP_TO_DATE = 1, OLDER = 2, SOMEBODY_ELSES = 3;

    final String id, alias, name, summary, shelf, homepage, source, licence, version, listed, words, icon, iconSum, shot;
    final String[] about;
    final String url, sum, signer, pack, needs;
    final long size, code;
    volatile int state;
    volatile String here = "";

    private App(JSONObject a, JSONObject b) throws JSONException {
        id = a.getString("id");
        alias = a.getString("alias");
        name = a.getString("name");
        summary = a.getString("summary");
        shelf = a.getString("shelf");
        homepage = a.optString("homepage");
        source = a.optString("source");
        licence = a.optString("licence");
        version = a.getString("version");
        listed = a.optString("listed");
        shot = a.optString("shot");
        JSONObject i = a.getJSONObject("icon");
        icon = i.getString("url");
        iconSum = i.getString("sha256");
        about = strings(a.optJSONArray("about"));
        words = (name + " " + summary + " " + shelf + " " + String.join(" ", strings(a.optJSONArray("words")))).toLowerCase(java.util.Locale.ROOT);
        url = b.getString("url");
        sum = b.getString("sha256");
        size = b.getLong("size");
        signer = b.getString("signer");
        pack = b.getString("package");
        code = b.getLong("code");
        needs = b.optString("needs");
        if (!sum.matches("[0-9a-f]{64}") || size <= 0) throw new JSONException("no checksum");
    }

    /** Null if there's nothing in it for this phone. */
    static App of(JSONObject a, String[] abis) throws JSONException {
        JSONArray bs = a.getJSONArray("builds");
        for (int k = 0; k <= abis.length; k++) {
            String want = k == abis.length ? "any" : abis[k].equals("arm64-v8a") ? "arm64" : abis[k].equals("x86_64") ? "amd64" : abis[k].startsWith("armeabi") ? "arm" : "386";
            for (int i = 0; i < bs.length(); i++) {
                JSONObject b = bs.getJSONObject(i);
                if (b.getString("platform").equals("android/" + want) && b.has("package")) return new App(a, b);
            }
        }
        return null;
    }

    private static String[] strings(JSONArray a) {
        String[] o = new String[a == null ? 0 : a.length()];
        for (int i = 0; i < o.length; i++) o[i] = a.optString(i);
        return o;
    }

    String megabytes() { return megabytes(size); }

    static String megabytes(long n) { return n >= 10_000_000 ? Math.round(n / 1e6) + " MB" : String.format(java.util.Locale.getDefault(), "%.1f MB", Math.max(n / 1e6, 0.1)); }
}
