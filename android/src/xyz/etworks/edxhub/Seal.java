package xyz.etworks.edxhub;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.List;

/** A download's four Scots words and its tartan, the same ones the website and edxhub show. See internal/catalog. */
final class Seal {
    private Seal() {}

    private static final String[] WORDS = ("auld bairn bannock ben birk blether bonnie bothy brae braw brig burn "
            + "cairn canny ceilidh clachan clype coorie corrie couthy craig crannog crabbit dreich "
            + "drookit drover dyke eerie fankle firth gallus glaikit glen gloaming gowan haar "
            + "haver heather hoolet kelpie ken kirk kist laird laverock linn loch lum "
            + "machair moss muckle neep neuk peerie ptarmigan puffin rowan scunner selkie skelf "
            + "smirr strath thistle whin").split(" ");
    private static final int[] GROUNDS = { 0x3b1a2a, 0x4a2735, 0x2b3a44, 0x33402f, 0x4b3148, 0x5a2536 };
    private static final int[] MIDDLES = { 0x933f53, 0xc46b78, 0x4f6a7a, 0x647a52, 0x7d6291, 0xa8624a };
    private static final int[] LINES = { 0xf3c1c9, 0xfff4f6, 0xe3b66f, 0xa9c7cf, 0xe7a3ad, 0xc3cf9b };

    static String hex(byte[] b) {
        StringBuilder o = new StringBuilder();
        for (byte x : b) o.append(Character.forDigit(x >> 4 & 15, 16)).append(Character.forDigit(x & 15, 16));
        return o.toString();
    }

    static MessageDigest sha256() {
        try {
            return MessageDigest.getInstance("SHA-256");
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);   // every Android has it
        }
    }

    static String words(String sum) {
        int n = Integer.parseInt(sum.substring(0, 6), 16);
        return WORDS[n >> 18 & 63] + " " + WORDS[n >> 12 & 63] + " " + WORDS[n >> 6 & 63] + " " + WORDS[n & 63];
    }

    /** One whole repeat of the cloth, a colour a thread. */
    static int[] threads(String sum) {
        byte[] b = sha256().digest(("tartan:" + sum).getBytes(StandardCharsets.UTF_8));
        int[] at = { 0 };
        java.util.function.IntUnaryOperator n = m -> (b[at[0]++] & 255) % m;
        int g = GROUNDS[n.applyAsInt(6)], m = MIDDLES[n.applyAsInt(6)], l = LINES[n.applyAsInt(6)], m2 = MIDDLES[n.applyAsInt(6)];
        while (m2 == m) m2 = MIDDLES[n.applyAsInt(6)];
        List<int[]> s = new ArrayList<>();
        s.add(new int[] { g, 10 + n.applyAsInt(12) });
        s.add(new int[] { m, 4 + n.applyAsInt(9) });
        s.add(new int[] { g, 2 + n.applyAsInt(4) });
        if (n.applyAsInt(2) == 0) {
            s.add(new int[] { l, 1 + n.applyAsInt(2) });
            s.add(new int[] { g, 2 + n.applyAsInt(3) });
        }
        s.add(new int[] { m2, 5 + n.applyAsInt(10) });
        switch (n.applyAsInt(3)) {
            case 0: s.add(new int[] { g, 2 }); s.add(new int[] { l, 1 }); s.add(new int[] { g, 2 }); break;
            case 1: s.add(new int[] { l, 2 }); s.add(new int[] { m, 3 + n.applyAsInt(4) }); break;
            default: s.add(new int[] { g, 3 + n.applyAsInt(5) }); s.add(new int[] { l, 1 + n.applyAsInt(2) });
        }
        for (int i = s.size() - 2; i > 0; i--) s.add(s.get(i));
        int many = 0;
        for (int[] x : s) many += x[1];
        int[] o = new int[many];
        int k = 0;
        for (int[] x : s) for (int i = 0; i < x[1]; i++) o[k++] = 0xff000000 | x[0];
        return o;
    }
}
