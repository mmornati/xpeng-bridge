package xpeng

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"testing"
)

// golden.json is produced by xpengtoolkit's Python code from synthetic values,
// so a pass means both implementations emit the same bytes.
type golden struct {
	DeviceID, TeeID, WrappedLegacy, WrappedFoundation, URL, Body, Canonical, Secret, Signature, Plaintext, Authorization string
	Keys                                                                                                                 []string
	Headers                                                                                                              map[string]string
}

func load(t *testing.T) (g golden) {
	t.Helper()
	b, err := os.ReadFile("../../testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestSignature(t *testing.T) {
	g := load(t)
	c := Canonical("POST", g.Body, g.Headers, g.URL)
	if c != g.Canonical {
		t.Fatalf("canonical\n got %s\nwant %s", c, g.Canonical)
	}
	if s := Sign(g.Secret, c); s != g.Signature {
		t.Fatalf("signature %s, want %s", s, g.Signature)
	}
}

func TestKeyPoolAndEnvelope(t *testing.T) {
	g := load(t)
	for name, w := range map[string]string{"legacy": g.WrappedLegacy, "foundation": g.WrappedFoundation} {
		pool, err := KeyPool(w, g.DeviceID)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for i, k := range g.Keys {
			want, _ := base64.StdEncoding.DecodeString(k)
			if !bytes.Equal(pool[i], want) {
				t.Fatalf("%s: key %d differs", name, i)
			}
		}
		a, err := Authorization(g.TeeID, g.DeviceID, 3, pool[3], []byte(g.Plaintext), 2, 36, 1700000000000, bytes.Repeat([]byte("i"), 12))
		if err != nil || a != g.Authorization {
			t.Fatalf("%s: envelope differs (%v)", name, err)
		}
		pt, n, err := OpenEnvelope(g.Authorization, pool)
		if err != nil || string(pt) != g.Plaintext || n != 36 {
			t.Fatalf("%s: open: %v", name, err)
		}
	}
	if _, err := KeyPool(g.WrappedLegacy, "another-device"); err == nil {
		t.Fatal("a wrong device id must not yield keys")
	}
}

func TestPicture(t *testing.T) {
	for appearance, want := range map[string]string{
		`{"pictureLeft":"https://a/l.png","picture":"https://a/p.png"}`: "https://a/l.png",
		`{"picture":"https://a/p.png"}`:                                 "https://a/p.png",
		`null`:                                                          "", `[]`: "", `"x"`: "",
	} {
		var v Vehicle
		if err := json.Unmarshal([]byte(`{"vin":"TESTVIN","vehicleAppearance":`+appearance+`}`), &v); err != nil || v.VIN != "TESTVIN" || v.Picture() != want {
			t.Errorf("%s: %v %q", appearance, err, v.Picture())
		}
	}
	if (Vehicle{}).Picture() != "" {
		t.Error("a picture out of nothing")
	}
}
