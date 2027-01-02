package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"unicode/utf16"

	"github.com/Edx-X11/EDX-Software-Hub/internal/catalog"
)

// ------------------------------------------------------------------ Android

var errTestKey = errors.New("it's signed with a test key, so nobody could update it later. It joins once it has a lasting one")

// signer reads who signed an APK. Android only lets an app be updated by whoever signed the copy that's on the phone, so an
// app whose signer changes, or is a throwaway one, would strand everybody who has it.
func signer(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	bad := errors.New("it isn't an Android app with a modern signature")
	// The end of a zip says where its list of files starts, and the signature is just before that.
	n := min(st.Size(), 22+65535)
	end := make([]byte, n)
	if _, err := f.ReadAt(end, st.Size()-n); err != nil {
		return "", err
	}
	i := bytes.LastIndex(end, []byte("PK\x05\x06"))
	if i < 0 || i+22 > len(end) {
		return "", bad
	}
	list := int64(binary.LittleEndian.Uint32(end[i+16:]))
	foot := make([]byte, 24)
	if list < 32 || list > st.Size() {
		return "", bad
	}
	if _, err := f.ReadAt(foot, list-24); err != nil || string(foot[8:]) != "APK Sig Block 42" {
		return "", bad
	}
	size := int64(binary.LittleEndian.Uint64(foot))
	if size < 24 || size > 16<<20 || size > list {
		return "", bad
	}
	block := make([]byte, size-24)
	if _, err := f.ReadAt(block, list-size); err != nil {
		return "", err
	}
	part := func(b []byte) (in, rest []byte, ok bool) { // a length, then that many bytes
		if len(b) < 4 {
			return nil, nil, false
		}
		n := uint64(binary.LittleEndian.Uint32(b))
		if n > uint64(len(b)-4) {
			return nil, nil, false
		}
		return b[4 : 4+n], b[4+n:], true
	}
	for len(block) >= 12 {
		n := binary.LittleEndian.Uint64(block)
		if n < 4 || n > uint64(len(block)-8) {
			return "", bad
		}
		id, v := binary.LittleEndian.Uint32(block[8:]), block[12:8+n]
		block = block[8+n:]
		if id != 0x7109871a && id != 0xf05368c0 && id != 0x1b93ad61 { // versions 2, 3 and 3.1
			continue
		}
		all, _, ok1 := part(v)
		one, _, ok2 := part(all)
		data, _, ok3 := part(one)
		_, rest, ok4 := part(data) // the digests
		certs, _, ok5 := part(rest)
		der, _, ok6 := part(certs)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 {
			return "", bad
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			return "", bad
		}
		who := strings.ToLower(c.Subject.CommonName)
		if who == "android debug" || strings.Contains(who, "test key") {
			return "", errTestKey
		}
		s := sha256.Sum256(der)
		return hex.EncodeToString(s[:]), nil
	}
	return "", bad
}

// ------------------------------------------------------------------ iPhone and iPad

// iphone reads what an IPA says about itself, which AltStore compares with the store's list before it installs anything.
func iphone(file string) (*catalog.IPhone, string, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, "", err
	}
	defer z.Close()
	for _, f := range z.File {
		if ok, _ := path.Match("Payload/*.app/Info.plist", f.Name); !ok {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return nil, "", err
		}
		b, err := io.ReadAll(io.LimitReader(r, 1<<20))
		r.Close()
		if err != nil {
			return nil, "", err
		}
		v, err := plist(b)
		if err != nil {
			return nil, "", err
		}
		d, _ := v.(map[string]any)
		s := func(k string) string { t, _ := d[k].(string); return t }
		i := &catalog.IPhone{Bundle: s("CFBundleIdentifier"), Build: s("CFBundleVersion"), Oldest: s("MinimumOSVersion")}
		if i.Bundle == "" || i.Build == "" {
			return nil, "", errors.New("its Info.plist has no name or version")
		}
		for k, v := range d {
			if t, ok := v.(string); ok && strings.HasSuffix(k, "UsageDescription") {
				if i.Asks == nil {
					i.Asks = map[string]string{}
				}
				i.Asks[k] = t
			}
		}
		return i, s("CFBundleShortVersionString"), nil
	}
	return nil, "", errors.New("it isn't an iPhone app")
}

// plist reads Apple's settings files, in words or in bytes. Only what an Info.plist needs: dates and data are skipped.
func plist(b []byte) (any, error) {
	if !bytes.HasPrefix(b, []byte("bplist00")) {
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			if s, ok := t.(xml.StartElement); ok && s.Name.Local != "plist" {
				return xmlValue(d, s, 0)
			}
		}
	}
	bad := errors.New("a damaged plist")
	if len(b) < 40 {
		return nil, bad
	}
	t := b[len(b)-32:]
	wide, ref := int(t[6]), int(t[7])
	many, top, table := binary.BigEndian.Uint64(t[8:]), binary.BigEndian.Uint64(t[16:]), binary.BigEndian.Uint64(t[24:])
	if wide < 1 || wide > 8 || ref < 1 || ref > 8 || many > uint64(len(b)) || table > uint64(len(b)) || table+many*uint64(wide) > uint64(len(b)) {
		return nil, bad
	}
	num := func(at, n int) (v int, ok bool) {
		if at < 0 || n < 1 || n > 8 || at+n > len(b) {
			return 0, false
		}
		for _, c := range b[at : at+n] {
			v = v<<8 | int(c)
		}
		return v, v >= 0
	}
	left := 100_000 // how many things are read before giving up, so a loop can't go on for ever
	var read func(i, deep int) (any, error)
	read = func(i, deep int) (any, error) {
		if left--; left < 0 || deep > 50 || i < 0 || uint64(i) >= many {
			return nil, bad
		}
		at, ok := num(int(table)+i*wide, wide)
		if !ok || at >= len(b) {
			return nil, bad
		}
		kind, n := b[at]>>4, int(b[at]&15)
		at++
		if n == 15 && kind >= 4 {
			if at >= len(b) {
				return nil, bad
			}
			w := 1 << (b[at] & 15)
			if n, ok = num(at+1, w); !ok {
				return nil, bad
			}
			at += 1 + w
		}
		if n > len(b) {
			return nil, bad
		}
		switch kind {
		case 5:
			if at+n > len(b) {
				return nil, bad
			}
			return string(b[at : at+n]), nil
		case 6:
			if at+2*n > len(b) {
				return nil, bad
			}
			u := make([]uint16, n)
			for k := range u {
				u[k] = binary.BigEndian.Uint16(b[at+2*k:])
			}
			return string(utf16.Decode(u)), nil
		case 10, 13:
			o := map[string]any{}
			for k := range n {
				a, ok := num(at+k*ref, ref)
				if !ok {
					return nil, bad
				}
				v, err := read(a, deep+1)
				if err != nil {
					return nil, err
				}
				if kind == 13 {
					if a, ok = num(at+(n+k)*ref, ref); !ok {
						return nil, bad
					}
					name, _ := v.(string)
					if o[name], err = read(a, deep+1); err != nil {
						return nil, err
					}
				}
			}
			return o, nil
		}
		return nil, nil
	}
	return read(int(top), 0)
}

func xmlValue(d *xml.Decoder, s xml.StartElement, deep int) (any, error) {
	if deep > 50 {
		return nil, errors.New("a damaged plist")
	}
	switch s.Name.Local {
	case "string", "key":
		var t string
		err := d.DecodeElement(&t, &s)
		return t, err
	case "dict":
		o, name := map[string]any{}, ""
		for {
			t, err := d.Token()
			if err != nil {
				return nil, err
			}
			switch t := t.(type) {
			case xml.EndElement:
				return o, nil
			case xml.StartElement:
				v, err := xmlValue(d, t, deep+1)
				if err != nil {
					return nil, err
				}
				if t.Name.Local == "key" {
					name, _ = v.(string)
				} else {
					o[name] = v
				}
			}
		}
	}
	return nil, d.Skip()
}

// altstore writes the list AltStore and SideStore read. They sign each app with the phone owner's own Apple account, which
// is why ours can come without a signature.
func altstore(c *catalog.Catalogue, url string) ([]byte, error) {
	type version struct {
		Version string `json:"version"`
		Build   string `json:"buildVersion"`
		Date    string `json:"date"`
		URL     string `json:"downloadURL"`
		Size    int64  `json:"size"`
		SHA256  string `json:"sha256"`
		Oldest  string `json:"minOSVersion,omitempty"`
	}
	type app struct {
		Name      string    `json:"name"`
		Bundle    string    `json:"bundleIdentifier"`
		Developer string    `json:"developerName"`
		Subtitle  string    `json:"subtitle"`
		About     string    `json:"localizedDescription"`
		Icon      string    `json:"iconURL"`
		Tint      string    `json:"tintColor"`
		Versions  []version `json:"versions"`
		Asks      struct {
			Entitlements []string          `json:"entitlements"`
			Privacy      map[string]string `json:"privacy"`
		} `json:"appPermissions"`
	}
	o := struct {
		Name     string `json:"name"`
		ID       string `json:"identifier"`
		Subtitle string `json:"subtitle"`
		Icon     string `json:"iconURL"`
		Website  string `json:"website"`
		Tint     string `json:"tintColor"`
		Apps     []app  `json:"apps"`
		News     []any  `json:"news"`
	}{"EDX Hub", "xyz.etworks.hub", "Free apps from Glasgow", url + "/edx-logo.png", url + "/", "#933f53", []app{}, []any{}}
	for _, a := range c.Apps {
		b := a.Build("ios", "any")
		if b == nil || b.IPhone == nil {
			continue
		}
		i := app{Name: a.Name, Bundle: b.IPhone.Bundle, Developer: "Maddie/Matta (E_DX)", Subtitle: a.Summary, Icon: a.Icon.URL, Tint: "#933f53"}
		i.About = a.Summary + "."
		for _, l := range a.About {
			i.About += "\n\n• " + l
		}
		i.Versions = []version{{a.Version, b.IPhone.Build, a.Listed.Format("2006-01-02T15:04:05Z"), b.URL, b.Size, b.SHA256, b.IPhone.Oldest}}
		i.Asks.Entitlements, i.Asks.Privacy = []string{}, b.IPhone.Asks
		if i.Asks.Privacy == nil {
			i.Asks.Privacy = map[string]string{}
		}
		o.Apps = append(o.Apps, i)
	}
	return json.MarshalIndent(o, "", " ")
}

// phone looks inside a phone app once it's downloaded, and fills in what its phone will want to know.
func phone(o *catalog.Build, file, version string) (err error) {
	switch o.Kind {
	case "apk":
		o.Signer, err = signer(file)
	case "ipa":
		var v string
		if o.IPhone, v, err = iphone(file); err == nil && v != version {
			err = fmt.Errorf("it says it's %s, not %s", v, version)
		}
	}
	return err
}
