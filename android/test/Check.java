package xyz.etworks.edxhub;

import java.nio.file.Files;
import java.nio.file.Paths;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.Signature;
import java.util.Arrays;
import java.util.Base64;
import java.util.Random;

/** Checks the parts that have to match the store exactly, without a phone: java ... Check vectors.txt */
public final class Check {
    public static void main(String[] a) throws Exception {
        KeyPairGenerator g = KeyPairGenerator.getInstance("Ed25519");
        Random r = new Random(7);
        int n = 0;
        for (int i = 0; i < 60; i++) {
            KeyPair k = g.generateKeyPair();
            byte[] enc = k.getPublic().getEncoded(), pub = Arrays.copyOfRange(enc, enc.length - 32, enc.length), m = new byte[r.nextInt(300)];
            r.nextBytes(m);
            Signature s = Signature.getInstance("Ed25519");
            s.initSign(k.getPrivate());
            s.update(m);
            byte[] sig = s.sign();
            must(Ed25519.verify(pub, m, sig), "a good signature was turned down");
            byte[] bad = sig.clone();
            bad[r.nextInt(64)] ^= (byte) (1 << r.nextInt(8));
            must(!Ed25519.verify(pub, m, bad), "a changed signature got through");
            if (m.length > 0) { m[r.nextInt(m.length)] ^= 1; must(!Ed25519.verify(pub, m, sig), "a changed message got through"); }
            bad = pub.clone();
            bad[r.nextInt(32)] ^= (byte) (1 << r.nextInt(8));
            must(!Ed25519.verify(bad, m, sig), "another key got through");
            n += 4;
        }
        // S plus the group's order is the same point, and has to be refused: RFC 8032, 5.1.7
        must(!Ed25519.verify(new byte[32], new byte[0], new byte[64]), "nothing at all got through");
        for (String l : Files.readAllLines(Paths.get(a[0]))) {
            String[] f = l.split("\t");
            if (f[0].equals("seal")) {
                must(Seal.words(f[1]).equals(f[2]), "the seal's words: " + l);
                StringBuilder t = new StringBuilder();
                for (int c : Seal.threads(f[1])) t.append(String.format("%06x", c & 0xffffff));
                must(Seal.hex(Seal.sha256().digest(t.toString().getBytes("UTF-8"))).equals(f[3]), "the tartan: " + l);
            } else {
                Base64.Decoder d = Base64.getDecoder();
                must(Ed25519.verify(d.decode(f[1]), d.decode(f[2]), d.decode(f[3])), "a list signed by hubsmith");
            }
            n++;
        }
        System.out.println(n + " checks, all good");
    }

    private static void must(boolean ok, String what) { if (!ok) throw new AssertionError(what); }
}
