// Package xpeng implements the subset of the XPENG app protocol the bridge
// needs. Ported from xpengtoolkit (MIT, see NOTICE).
package xpeng

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

func md5Hex(s string) string { h := md5.Sum([]byte(s)); return hex.EncodeToString(h[:]) }

// Sign returns the lowercase hex HMAC-SHA256 of msg.
func Sign(secret, msg string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

// Canonical builds the string XPENG signs: method, sorted query and Xp-*
// headers, then the MD5 of the body.
func Canonical(method, body string, headers map[string]string, rawURL string) string {
	method = strings.ToUpper(method)
	params := map[string]string{}
	if u, err := url.Parse(rawURL); err == nil && u.RawQuery != "" {
		for _, item := range strings.Split(u.RawQuery, "&") {
			p := strings.Split(item, "=")
			if len(p) > 1 {
				params[p[0]] = p[1]
			} else {
				params[p[0]] = ""
			}
		}
	}
	for k, v := range headers {
		ku := strings.ToUpper(k)
		if strings.HasPrefix(ku, "XP-") && ku != "XP-SIGNATURE" {
			params[ku] = v
		}
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, len(keys))
	for i, k := range keys {
		pairs[i] = k + "=" + params[k]
	}
	bodyPart := ""
	if body != "" && (method == "POST" || method == "PUT") {
		bodyPart = md5Hex(body)
	}
	return method + "&" + strings.Join(pairs, "&") + "&" + bodyPart
}

func decodeB64(s string) ([]byte, error) {
	s = strings.NewReplacer("-", "+", "_", "/").Replace(strings.Join(strings.Fields(s), ""))
	return base64.RawStdEncoding.DecodeString(strings.TrimRight(s, "="))
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// Authorization seals plaintext in the "OA" envelope sent as Xp-Authorization.
func Authorization(teeID, deviceID string, keyIndex int, key, plaintext []byte, version, nonceLen int, tsMs int64, iv []byte) (string, error) {
	g, err := gcm(key)
	if err != nil {
		return "", err
	}
	if len(iv) != g.NonceSize() || len(teeID) > 255 || len(deviceID) > 255 || keyIndex < 0 || keyIndex > 255 {
		return "", errors.New("invalid envelope field")
	}
	b := append([]byte{byte(len(teeID))}, teeID...)
	b = append(b, 'O', 'A', byte(version), byte(keyIndex), byte(len(deviceID)))
	b = append(b, deviceID...)
	b = append(b, byte(nonceLen))
	b = binary.BigEndian.AppendUint64(b, uint64(tsMs))
	b = append(b, byte(len(iv)))
	b = append(b, iv...)
	return base64.StdEncoding.EncodeToString(g.Seal(b, iv, plaintext, nil)), nil
}

// OpenEnvelope decrypts an "OA" envelope and returns the plaintext and the
// length of its leading nonce.
func OpenEnvelope(value string, pool [][]byte) ([]byte, int, error) {
	raw, err := decodeB64(value)
	if err != nil {
		return nil, 0, err
	}
	if len(raw) < 112 || raw[0] != 0x40 || string(raw[65:67]) != "OA" || raw[69] != 0x20 {
		return nil, 0, errors.New("not an OA envelope")
	}
	ki, nonceLen, ivLen := int(raw[68]), int(raw[102]), int(raw[111])
	if ivLen != 12 || len(raw) < 112+ivLen+16 {
		return nil, 0, errors.New("truncated OA envelope")
	}
	if ki >= len(pool) {
		return nil, 0, fmt.Errorf("key index %d not in pool", ki)
	}
	g, err := gcm(pool[ki])
	if err != nil {
		return nil, 0, err
	}
	pt, err := g.Open(nil, raw[112:112+ivLen], raw[112+ivLen:], nil)
	if err == nil && nonceLen > len(pt) {
		err = errors.New("nonce longer than payload")
	}
	return pt, nonceLen, err
}

// KeyPool unwraps the bootstrap "secreteKey" (AES-ECB under MD5(deviceID)).
func KeyPool(wrapped, deviceID string) ([][]byte, error) {
	ct, err := decodeB64(wrapped)
	if err != nil {
		return nil, err
	}
	if len(ct) == 0 || len(ct)%16 != 0 {
		return nil, errors.New("key set is not block aligned")
	}
	k := md5.Sum([]byte(deviceID))
	block, _ := aes.NewCipher(k[:])
	pt := make([]byte, len(ct))
	for i := 0; i < len(ct); i += 16 {
		block.Decrypt(pt[i:i+16], ct[i:i+16])
	}
	if n := int(pt[len(pt)-1]); n >= 1 && n <= 16 {
		pt = pt[:len(pt)-n]
	}
	return parseKeys(strings.TrimSpace(strings.ReplaceAll(string(pt), "\t", "")))
}

type keyEntry struct {
	Key string `json:"key"`
}

func parseKeys(text string) ([][]byte, error) {
	var entries []string
	if dec := json.NewDecoder(strings.NewReader(text)); json.Valid([]byte(text)) {
		// {"0":"{\"key\":...}"}: the position in the object is the key index.
		if t, err := dec.Token(); err != nil || t != json.Delim('{') {
			return nil, errors.New("key set is not an object")
		}
		for dec.More() {
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			var inner string
			if err := dec.Decode(&inner); err != nil {
				return nil, err
			}
			entries = append(entries, inner)
		}
	} else {
		// {0:{"index":0,"key":...},1:{...}}: not JSON, the keys are bare numbers.
		if !strings.HasPrefix(text, "{0:") {
			return nil, errors.New("key set did not decrypt: wrong device id or new format")
		}
		byIndex, rest := map[int]string{}, text[1:]
		for rest != "" && rest != "}" {
			num, after, ok := strings.Cut(rest, ":")
			i, err := strconv.Atoi(strings.TrimSpace(num))
			if !ok || err != nil {
				return nil, errors.New("unparsable key set")
			}
			var m json.RawMessage
			d := json.NewDecoder(strings.NewReader(after))
			if err := d.Decode(&m); err != nil {
				return nil, err
			}
			byIndex[i] = string(m)
			rest = strings.TrimLeft(after[d.InputOffset():], ", ")
		}
		for i := 0; i < len(byIndex); i++ {
			e, ok := byIndex[i]
			if !ok {
				return nil, fmt.Errorf("key %d missing", i)
			}
			entries = append(entries, e)
		}
	}
	if len(entries) == 0 || len(entries) > 256 {
		return nil, fmt.Errorf("unexpected key count %d", len(entries))
	}
	pool := make([][]byte, len(entries))
	for i, e := range entries {
		var k keyEntry
		if err := json.Unmarshal([]byte(e), &k); err != nil {
			return nil, err
		}
		raw, err := decodeB64(k.Key)
		if err != nil {
			return nil, err
		}
		if _, err := aes.NewCipher(raw); err != nil {
			return nil, err
		}
		pool[i] = raw
	}
	return pool, nil
}
