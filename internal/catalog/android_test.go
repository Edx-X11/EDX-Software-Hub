package catalog

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// The Android app has its own copy of the seals, the tartans and the signature check, in Java. This writes down what they
// should come to, and android/test/Check.java compares. Run with UPDATE=1 after changing any of them.
func TestTheAndroidAppsAnswers(t *testing.T) {
	var o strings.Builder
	for i := range 200 {
		s := sha256.Sum256([]byte{byte(i)})
		sum := hex.EncodeToString(s[:])
		var c strings.Builder
		for _, x := range sett(Tartan(sum)) {
			for range x.Threads {
				c.WriteString(x.Colour[1:])
			}
		}
		h := sha256.Sum256([]byte(c.String()))
		fmt.Fprintf(&o, "seal\t%s\t%s\t%x\n", sum, strings.Join(Seal(sum), " "), h)
	}
	priv := ed25519.NewKeyFromSeed(make([]byte, 32))
	data := []byte(`{"format":1}`)
	var s Signature
	json.Unmarshal(Sign(data, priv), &s)
	b := base64.StdEncoding.EncodeToString
	fmt.Fprintf(&o, "list\t%s\t%s\t%s\n", b(priv.Public().(ed25519.PublicKey)), b(message(data)), s.Sig)
	const p = "../../android/test/answers.txt"
	if os.Getenv("UPDATE") != "" {
		os.WriteFile(p, []byte(o.String()), 0o644)
	}
	if was, err := os.ReadFile(p); err != nil || strings.ReplaceAll(string(was), "\r\n", "\n") != o.String() {
		t.Error("the seals or signatures changed, so the Android app's copy has to change too", err)
	}
}
