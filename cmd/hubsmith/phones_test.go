package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
)

func sized(bs ...[]byte) []byte {
	var o []byte
	for _, b := range bs {
		o = append(binary.LittleEndian.AppendUint32(o, uint32(len(b))), b...)
	}
	return o
}

// apk makes the smallest file that's signed the way an Android app is.
func apk(t testing.TB, who string) []byte {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: who}, NotBefore: time.Now(), NotAfter: time.Now().AddDate(40, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, c, c, pub, priv)
	if err != nil {
		t.Fatal(err)
	}
	v := sized(sized(sized(sized([]byte("digests"), sized(der)))))
	var pair []byte
	pair = binary.LittleEndian.AppendUint64(pair, uint64(len(v)+4))
	pair = binary.LittleEndian.AppendUint32(pair, 0x7109871a)
	pair = append(pair, v...)
	n := uint64(len(pair) + 24)
	o := append([]byte("PK stuff"), binary.LittleEndian.AppendUint64(nil, n)...)
	o = append(o, pair...)
	o = binary.LittleEndian.AppendUint64(o, n)
	o = append(o, "APK Sig Block 42"...)
	list := uint32(len(o))
	o = append(o, "the list of files"...)
	o = append(o, "PK\x05\x06"...)
	o = append(o, make([]byte, 12)...)
	o = binary.LittleEndian.AppendUint32(o, list)
	return append(o, 0, 0)
}

func put(t testing.TB, b []byte) string {
	p := filepath.Join(t.TempDir(), "app")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestWhoSignedAnAndroidApp(t *testing.T) {
	one := apk(t, "EDX Clock")
	a, err := signer(put(t, one))
	if err != nil || len(a) != 64 {
		t.Fatal(a, err)
	}
	if b, _ := signer(put(t, one)); b != a {
		t.Error("the same signer came out different")
	}
	if b, err := signer(put(t, apk(t, "EDX Clock"))); err != nil || b == a {
		t.Error("another key with the same name should be another signer", err)
	}
	for _, who := range []string{"Android Debug", "EDX Quill (test key)"} {
		if _, err := signer(put(t, apk(t, who))); !errors.Is(err, errTestKey) {
			t.Error(who, err)
		}
	}
	for i := range one { // cut short anywhere, it's refused and nothing breaks
		signer(put(t, one[:i]))
	}
}

const info = `<?xml version="1.0"?><!DOCTYPE plist PUBLIC "x" "y"><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>a.b.c</string><key>CFBundleVersion</key><string>7</string>
<key>CFBundleShortVersionString</key><string>1.2</string><key>MinimumOSVersion</key><string>15.0</string><key>UIDeviceFamily</key><array><integer>1</integer></array><key>LSRequiresIPhoneOS</key><true/>
<key>Deep</key><dict><key>CFBundleIdentifier</key><string>not.this.one</string></dict><key>NSCameraUsageDescription</key><string>To &amp; fro</string></dict></plist>`

func ipa(t testing.TB, plist []byte) string {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	w, _ := z.Create("Payload/App.app/Extra.bundle/Info.plist")
	w.Write([]byte("not this one"))
	w, _ = z.Create("Payload/App.app/Info.plist")
	w.Write(plist)
	z.Close()
	return put(t, b.Bytes())
}

func TestWhatAnIPhoneAppSays(t *testing.T) {
	i, v, err := iphone(ipa(t, []byte(info)))
	if err != nil || v != "1.2" || i.Bundle != "a.b.c" || i.Build != "7" || i.Oldest != "15.0" || i.Asks["NSCameraUsageDescription"] != "To & fro" || len(i.Asks) != 1 {
		t.Fatal(i, v, err)
	}
	o := catalog.Build{Kind: "ipa"}
	if phone(&o, ipa(t, []byte(info)), "1.3") == nil {
		t.Error("an app that says it's another version has to be refused, as AltStore would")
	}
	c := &catalog.Catalogue{Apps: []catalog.App{{Name: "App", Version: "1.2", Builds: []catalog.Build{{Platform: "ios/any", Kind: "ipa", IPhone: i}}}, {Name: "No phone", Builds: []catalog.Build{{Platform: "any/any"}}}}}
	b, err := altstore(c, "https://example.org")
	var got struct {
		Apps []struct {
			BundleIdentifier string
			AppPermissions   struct {
				Entitlements []string
				Privacy      map[string]string
			}
		}
	}
	if err != nil || json.Unmarshal(b, &got) != nil || len(got.Apps) != 1 || got.Apps[0].BundleIdentifier != "a.b.c" || got.Apps[0].AppPermissions.Entitlements == nil || len(got.Apps[0].AppPermissions.Privacy) != 1 {
		t.Error(string(b), err)
	}
}

func FuzzManifest(f *testing.F) {
	f.Add([]byte("\x03\x00\x08\x00\x40\x00\x00\x00\x01\x00\x1c\x00\x30\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x20\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x08\x08manifest\x00"))
	f.Fuzz(func(t *testing.T, b []byte) { manifest(b) })
}

func FuzzPlist(f *testing.F) {
	f.Add([]byte(info))
	f.Add([]byte("bplist00\xd1\x01\x02Qa\x10\x07\x08\x0b\x0d\x00\x00\x00\x00\x00\x00\x01\x01\x00\x00\x00\x00\x00\x00\x00\x03\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x0f"))
	f.Fuzz(func(t *testing.T, b []byte) { plist(b) })
}

func FuzzSigner(f *testing.F) {
	f.Add(apk(f, "x"))
	f.Fuzz(func(t *testing.T, b []byte) { signer(put(t, b)) })
}
