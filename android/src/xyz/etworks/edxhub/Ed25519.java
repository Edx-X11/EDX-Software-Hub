package xyz.etworks.edxhub;

import java.math.BigInteger;
import java.security.GeneralSecurityException;
import java.security.MessageDigest;
import java.util.Arrays;

/**
 * Checks an Ed25519 signature (RFC 8032). Android only learnt to do it in version 13, and the store's list has to be
 * checked on every phone. This only ever checks: there's no secret here, so it doesn't matter how long it takes.
 */
final class Ed25519 {
    private Ed25519() {}

    private static final BigInteger TWO = BigInteger.valueOf(2), P = TWO.pow(255).subtract(BigInteger.valueOf(19));
    private static final BigInteger L = TWO.pow(252).add(new BigInteger("27742317777372353535851937790883648493"));
    private static final BigInteger D = BigInteger.valueOf(-121665).multiply(BigInteger.valueOf(121666).modInverse(P)).mod(P);
    private static final BigInteger ROOT = TWO.modPow(P.subtract(BigInteger.ONE).shiftRight(2), P);   // of -1
    private static final BigInteger[] BASE;
    static {
        byte[] b = new byte[32];
        Arrays.fill(b, (byte) 0x66);
        b[0] = 0x58;
        BASE = point(b);
    }

    static boolean verify(byte[] key, byte[] message, byte[] sig) {
        if (key.length != 32 || sig.length != 64) return false;
        BigInteger[] a = point(key);
        BigInteger s = number(Arrays.copyOfRange(sig, 32, 64));
        if (a == null || s.compareTo(L) >= 0) return false;
        byte[] r = Arrays.copyOf(sig, 32), hash;
        try {
            MessageDigest m = MessageDigest.getInstance("SHA-512");
            m.update(r);
            m.update(key);
            hash = m.digest(message);
        } catch (GeneralSecurityException e) {
            return false;
        }
        // S times the base point, less the hash times the key, has to come back to R
        BigInteger[] minus = { P.subtract(a[0]).mod(P), a[1], a[2], P.subtract(a[3]).mod(P) };
        return MessageDigest.isEqual(bytes(add(times(s, BASE), times(number(hash).mod(L), minus))), r);
    }

    private static BigInteger number(byte[] little) {
        byte[] big = new byte[little.length];
        for (int i = 0; i < big.length; i++) big[i] = little[big.length - 1 - i];
        return new BigInteger(1, big);
    }

    /** A point as x, y, z and t, from its 32 bytes. Null if there's no such point. */
    private static BigInteger[] point(byte[] b) {
        byte[] c = b.clone();
        boolean odd = (c[31] & 128) != 0;
        c[31] &= 127;
        BigInteger y = number(c);
        if (y.compareTo(P) >= 0) return null;
        BigInteger yy = y.multiply(y).mod(P), u = yy.subtract(BigInteger.ONE).mod(P), v = D.multiply(yy).add(BigInteger.ONE).mod(P);
        BigInteger xx = u.multiply(v.modInverse(P)).mod(P), x = xx.modPow(P.add(BigInteger.valueOf(3)).shiftRight(3), P);
        if (!x.multiply(x).mod(P).equals(xx)) x = x.multiply(ROOT).mod(P);
        if (!x.multiply(x).mod(P).equals(xx) || x.signum() == 0 && odd) return null;
        if (x.testBit(0) != odd) x = P.subtract(x);
        return new BigInteger[] { x, y, BigInteger.ONE, x.multiply(y).mod(P) };
    }

    private static BigInteger[] add(BigInteger[] p, BigInteger[] q) {
        BigInteger a = p[1].subtract(p[0]).multiply(q[1].subtract(q[0])).mod(P), b = p[1].add(p[0]).multiply(q[1].add(q[0])).mod(P);
        BigInteger c = p[3].multiply(TWO).multiply(D).mod(P).multiply(q[3]).mod(P), d = p[2].multiply(TWO).multiply(q[2]).mod(P);
        BigInteger e = b.subtract(a), f = d.subtract(c), g = d.add(c), h = b.add(a);
        return new BigInteger[] { e.multiply(f).mod(P), g.multiply(h).mod(P), f.multiply(g).mod(P), e.multiply(h).mod(P) };
    }

    private static BigInteger[] times(BigInteger n, BigInteger[] p) {
        BigInteger[] r = { BigInteger.ZERO, BigInteger.ONE, BigInteger.ONE, BigInteger.ZERO };
        for (int i = n.bitLength() - 1; i >= 0; i--) {
            r = add(r, r);
            if (n.testBit(i)) r = add(r, p);
        }
        return r;
    }

    private static byte[] bytes(BigInteger[] p) {
        BigInteger z = p[2].modInverse(P), x = p[0].multiply(z).mod(P), y = p[1].multiply(z).mod(P);
        byte[] big = y.toByteArray(), o = new byte[32];
        for (int i = 0; i < big.length && i < 32; i++) o[i] = big[big.length - 1 - i];
        if (x.testBit(0)) o[31] |= (byte) 128;
        return o;
    }
}
