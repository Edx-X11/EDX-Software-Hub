package catalog

import (
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"1.10.0", "1.9.9", true}, {"1.0", "1.0.0", false}, {"1.0.0", "1.0", false}, {"2.0.0", "2.0.0-rc1", true}, {"2.0.0-rc1", "2.0.0", false}, {"2.0.0-rc.10", "2.0.0-rc.9", true}, {"v1.2", "1.1", true}, {"1.1", "1.1", false}, {"0.1.253", "0.1.25", true}} {
		if Newer(x.a, x.b) != x.want {
			t.Errorf("Newer(%s, %s) should be %v", x.a, x.b, x.want)
		}
	}
}

func TestPaths(t *testing.T) {
	for p, want := range map[string]bool{"a/b": true, "a b/c.exe": true, "../a": false, "a/../../b": false, "/a": false, `a\b`: false, "C:/a": false, "": false, ".": false, "a//b": false, "a/../b": false} {
		if CleanPath(p) != want {
			t.Errorf("CleanPath(%q) should be %v", p, want)
		}
	}
	for p, want := range map[string]bool{"{config}/edx-quill": true, "{config}/": false, "{config}": false, "{home}/x": false, "{data}/../x": false, "/etc": false, "{config}/.": false} {
		if DataPath(p) != want {
			t.Errorf("DataPath(%q) should be %v", p, want)
		}
	}
}

func TestSeal(t *testing.T) {
	a, b := strings.Repeat("ab", 32), strings.Repeat("ac", 32)
	if len(words) != 64 || len(Seal(a)) != 4 || strings.Join(Seal(a), "") == strings.Join(Seal(b), "") || Seal("zz") != nil {
		t.Error("seals are off")
	}
	if TartanSVG("x", a, 10, 10, 2) != TartanSVG("x", a, 10, 10, 2) || TartanSVG("x", a, 10, 10, 2) == TartanSVG("x", b, 10, 10, 2) {
		t.Error("the same file should always get the same cloth, and another file another")
	}
}

func FuzzOpen(f *testing.F) {
	f.Add([]byte(`{"format":1,"apps":[{"id":"a.b.c","alias":"ab","name":"n","version":"1"}]}`))
	f.Fuzz(func(t *testing.T, b []byte) { Open(b, b, make([]byte, 32)) })
}
