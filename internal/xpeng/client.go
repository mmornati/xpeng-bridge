package xpeng

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// BaseURL is the API host of the global (non-China) XPENG app.
	BaseURL = "https://apps-global.xiaopeng.com"

	appSecret  = "d0j2mgd15qqoblq2"
	appID      = "xp_app_norway_android"
	clientInfo = "ve=3.11.0;br=samsung;mo=SM-G975F;st=1;sv=16;no=null;pn=com.xiaopeng.globalcarinfo;cn=gp;re=;ma=;" +
		"ro=Other;me=0.00G;cp=arm64-v8a;cr=0;nt=WIFI;t=%d;gp=;ln=de;ulc=de;rg=DE;tz=Europe/Berlin;di=%s"
	passwordKey = "MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQC/prgqbRz8BxqtvxXv/snWv663" +
		"gDw25wLSsmFoQIGnopy7Pd2rTJLFVSyu84hy3OvYbjrDs/uvTAt/LwHREJnsNX+X" +
		"VM504/9aYTa+Te4RrBv7qIyx/tnWy/InhE1d+9yKRSHSvqvFXBmWu6J/jqDOQutz" +
		"Y9Bmit2sg9KF8x31HwIDAQAB"

	// CaptchaID identifies the app's slider puzzle.
	CaptchaID = "f6c14777879d4a75b683b29be6709db6"
)

// ErrCaptcha means XPENG wants a person to solve the slider.
var ErrCaptcha = errors.New("captcha required")

// ErrLoginRequired means the session is dead and only a new login can fix it.
var ErrLoginRequired = errors.New("login required")

// APIError is a refusal from XPENG.
type APIError struct {
	Path string
	HTTP int
	Code int64
	Msg  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s: HTTP %d, code %d, %s", e.Path, e.HTTP, e.Code, e.Msg)
}

// refreshable reports codes that a token refresh can fix.
func (e *APIError) refreshable() bool { return e.Code >= 12010101 && e.Code <= 12010106 }

func (e *APIError) expired() bool {
	return e.refreshable() || e.Code >= 12010201 && e.Code <= 12010207 || e.Code == 12001101 || e.Code == 12110009
}

// Session is everything that must survive a restart. The device id never
// changes: a new one makes XPENG see a new phone.
type Session struct {
	DeviceID   string    `json:"device_id"`
	TeeID      string    `json:"tee_id,omitempty"`
	TeeVersion int       `json:"tee_version,omitempty"`
	WrappedKey string    `json:"wrapped_key,omitempty"`
	UID        string    `json:"uid,omitempty"`
	Access     string    `json:"access,omitempty"`
	Refresh    string    `json:"refresh,omitempty"`
	LoginAt    time.Time `json:"login_at,omitzero"`
	RefreshAt  time.Time `json:"refresh_at,omitzero"`
	// RetryAt is when the program last logged in again by itself.
	RetryAt time.Time `json:"retry_at,omitzero"`
	// Account is the email of the account the session belongs to.
	Account string `json:"account,omitempty"`
}

// Client talks to the XPENG API for one account. It is safe for concurrent use;
// calls are serialised because a refresh token is valid only once.
type Client struct {
	HTTP *http.Client
	Base string
	// Messages reaches the message centre, which has a public certificate. When
	// nil, there are no messages.
	Messages *http.Client
	// MessagesBase is its address.
	MessagesBase string
	// Save persists the session every time it changes.
	Save func(Session) error

	mu   sync.Mutex
	s    Session
	pool [][]byte
	xid  string
	seq  int
}

// NewDeviceID returns a random device id.
func NewDeviceID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// NewClient restores a session.
func NewClient(h *http.Client, s Session, save func(Session) error) (*Client, error) {
	c := &Client{HTTP: h, Base: BaseURL, MessagesBase: messagesURL, Save: save, s: s}
	if s.WrappedKey != "" {
		pool, err := KeyPool(s.WrappedKey, s.DeviceID)
		if err != nil {
			return nil, fmt.Errorf("saved session: %w", err)
		}
		c.pool = pool
	}
	return c, nil
}

// Session returns a copy of the current session.
func (c *Client) Session() Session {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.s
}

// LoggedIn reports whether tokens are present. XPENG may still refuse them.
func (c *Client) LoggedIn() bool { return c.Session().Access != "" }

func gsonEscape(v any) string {
	b, _ := json.Marshal(v)
	return strings.NewReplacer("=", `\u003d`, "'", `\u0027`).Replace(string(b))
}

func encryptPassword(pw string) (string, error) {
	der, _ := base64.StdEncoding.DecodeString(passwordKey)
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return "", err
	}
	ct, err := rsa.EncryptPKCS1v15(rand.Reader, pub.(*rsa.PublicKey), []byte(pw))
	if err != nil {
		return "", err
	}
	// The app wraps base64 at 76 characters and ends it with a newline.
	s, out := base64.StdEncoding.EncodeToString(ct), ""
	for len(s) > 76 {
		out, s = out+s[:76]+"\n", s[76:]
	}
	return out + s + "\n", nil
}

func uuid4() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type envelope struct {
	Code int64           `json:"code"`
	Msg  string          `json:"msg"`
	Desc string          `json:"desc"`
	Data json.RawMessage `json:"data"`
}

type request struct {
	method     string // POST when empty
	base       string // another XPENG server than Client.Base
	path, body string
	signed     bool // sealed with the key set
	authed     bool // carries the account's tokens
	ptoken     string
}

func (r request) verb() string {
	if r.method == "" {
		return "POST"
	}
	return r.method
}

func (c *Client) address(r request) string {
	if r.base != "" {
		return r.base + r.path
	}
	return c.Base + r.path
}

func (c *Client) headers(r request, now time.Time) (map[string]string, error) {
	c.seq = (c.seq + 1) % 10000
	h := map[string]string{
		"Xp-Appid": appID, "Xp-Brand": "XPENG", "Xp-Client-Encoding": "None", "Xp-Client-Type": "1",
		"Xp-Uid": "0", "Xp-Client": fmt.Sprintf(clientInfo, now.UnixMilli(), c.s.DeviceID),
		"Xp-Nonce": fmt.Sprintf("%d%04d", now.UnixMilli(), c.seq), "Xp-Encryption-Type": "2", "Xp-Tee-Version": "2",
	}
	address := c.address(r)
	if r.signed {
		h["Xp-Tee-Id"], h["Xp-Tee-Version"] = c.s.TeeID, fmt.Sprint(c.s.TeeVersion)
		extra := ""
		if r.authed {
			h["Xp-Uid"] = c.s.UID
			access, err := c.unseal(c.s.Access)
			if err != nil {
				return nil, fmt.Errorf("access token: %w", err)
			}
			refresh, err := c.unseal(c.s.Refresh)
			if err != nil {
				return nil, fmt.Errorf("refresh token: %w", err)
			}
			extra = "&accessToken=" + access + "&refreshToken=" + refresh
		} else {
			h["Xp-Xid"] = c.xid
			if r.ptoken != "" {
				h["Xp-Ptoken"], h["Xp-Ptokentype"] = r.ptoken, "1"
			}
		}
		inner, _ := json.Marshal(map[string]string{"xpSign": Sign(appSecret, Canonical(r.verb(), r.body, h, address))})
		nonce, iv := uuid4(), make([]byte, 12)
		rand.Read(iv)
		n, err := rand.Int(rand.Reader, big.NewInt(int64(min(10, len(c.pool)))))
		if err != nil {
			return nil, err
		}
		i := int(n.Int64())
		h["Xp-Authorization"], err = Authorization(c.s.TeeID, c.s.DeviceID, i, c.pool[i],
			[]byte(nonce+base64.StdEncoding.EncodeToString(inner)+extra), c.s.TeeVersion, len(nonce), now.UnixMilli(), iv)
		if err != nil {
			return nil, err
		}
	}
	h["Xp-Signature"] = Sign(appSecret, Canonical(r.verb(), r.body, h, address))
	h["Accept"], h["Content-Type"] = "application/json", "application/json; charset=utf-8"
	h["User-Agent"] = "com.xiaopeng.globalcarinfo/3.11.0 (8801; SM-G975F; Android; 16; samsung; " + c.s.DeviceID + "; androidstore)"
	h["Mockfilter"], h["Language"], h["Country"], h["Client-Type"] = "1", "de-DE", "DE", "APP"
	return h, nil
}

func (c *Client) unseal(token string) (string, error) {
	pt, n, err := OpenEnvelope(token, c.pool)
	if err != nil {
		return "", err
	}
	return string(pt[n:]), nil
}

var xidCookie = regexp.MustCompile(`XP-Xid=([^;]+)`)

func (c *Client) send(r request) (json.RawMessage, error) {
	h, err := c.headers(r, time.Now())
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(r.verb(), c.address(r), strings.NewReader(r.body))
	if err != nil {
		return nil, err
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	name, _, _ := strings.Cut(r.path, "?") // the query can hold the VIN: keep it out of the logs
	client := c.HTTP
	if r.base != "" {
		client = c.Messages
	}
	resp, err := client.Do(req)
	var failed *url.Error
	if errors.As(err, &failed) {
		return nil, fmt.Errorf("%s: %w", name, failed.Err)
	}
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	if x := resp.Header.Get("Xp-Xid"); x != "" {
		c.xid = x
	} else if m := xidCookie.FindStringSubmatch(strings.Join(resp.Header.Values("Set-Cookie"), ";")); m != nil {
		c.xid = m[1]
	}
	var e envelope
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, &APIError{name, resp.StatusCode, 0, "answer is not JSON"}
	}
	if resp.StatusCode >= 400 || e.Code != 0 && e.Code != 200 {
		if e.Code == 12040101 || e.Code == 12040106 {
			return nil, ErrCaptcha
		}
		if e.Code == 12110009 { // the key set was withdrawn: fetch another at the next login
			c.pool = nil
		}
		return nil, &APIError{name, resp.StatusCode, e.Code, strings.TrimSpace(e.Desc + " " + e.Msg)}
	}
	return c.open(e.Data)
}

// open decrypts the answer when XPENG sealed it.
func (c *Client) open(data json.RawMessage) (json.RawMessage, error) {
	var s struct {
		SData string          `json:"sData"`
		JSON  json.RawMessage `json:"json"`
	}
	if len(data) == 0 || data[0] != '{' || json.Unmarshal(data, &s) != nil {
		return data, nil
	}
	if s.SData != "" {
		pt, n, err := OpenEnvelope(s.SData, c.pool)
		if err != nil {
			return nil, fmt.Errorf("sealed answer: %w", err)
		}
		if i := bytes.IndexAny(pt[n:], "{["); i >= 0 {
			return json.RawMessage(pt[n+i:]), nil
		}
		return nil, errors.New("sealed answer holds no JSON")
	}
	if len(s.JSON) > 0 {
		var text string
		if json.Unmarshal(s.JSON, &text) == nil {
			return json.RawMessage(text), nil
		}
		return s.JSON, nil
	}
	return data, nil
}

func (c *Client) bootstrap() error {
	data, err := c.send(request{path: "/gateway/v1/secure/teeIndiv4OverseaApp", body: `{"version":"2"}`})
	if err != nil {
		return err
	}
	var t struct {
		TeeID   string      `json:"teeId"`
		Key     string      `json:"secreteKey"`
		Version json.Number `json:"version"`
		CT      any         `json:"ct"`
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return err
	}
	if t.CT != nil {
		return errors.New("XPENG now uses a key exchange this program does not support")
	}
	pool, err := KeyPool(t.Key, c.s.DeviceID)
	if err != nil {
		return err
	}
	v, err := t.Version.Int64()
	if err != nil {
		v = 2
	}
	s := c.s
	s.TeeID, s.WrappedKey, s.TeeVersion = t.TeeID, t.Key, int(v)
	// Tokens are sealed with the key set they were issued under.
	s.UID, s.Access, s.Refresh = "", "", ""
	if err := c.Save(s); err != nil {
		return err
	}
	c.s, c.pool = s, pool
	return nil
}

// Login makes one password attempt. It returns ErrCaptcha when XPENG wants the
// slider; pass its Guardian token on the next call.
func (c *Client) Login(email, password, guardian string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if guardian == "" {
		c.xid = ""
		if c.pool == nil {
			if err := c.bootstrap(); err != nil {
				return err
			}
		}
		if _, err := c.send(request{path: "/sso/app/v7/email/getUserStateByEmail", signed: true,
			body: gsonEscape(map[string]string{"email": email})}); err != nil {
			return err
		}
	}
	if c.pool == nil {
		return errors.New("start the login first")
	}
	pw, err := encryptPassword(password)
	if err != nil {
		return err
	}
	data, err := c.send(request{path: "/sso/app/v7/email/pwdLogin", signed: true, ptoken: guardian,
		body: gsonEscape(map[string]string{"email": email, "password": pw})})
	if err != nil {
		return err
	}
	return c.adopt(data, true)
}

// minSession is how long a session must have lasted before the program may
// replace it: a shorter one means that XPENG, or another phone, ends them.
const minSession = time.Hour

// LoginAgain replaces a session that XPENG ended, with the same device id. It
// tries once per session, restarts included, and never answers a captcha: it
// then returns ErrCaptcha and a person has to log in.
func (c *Client) LoginAgain(email, password string, now time.Time) error {
	c.mu.Lock()
	s := c.s
	if s.LoginAt.IsZero() || now.Sub(s.LoginAt) < minSession || s.RetryAt.After(s.LoginAt) {
		c.mu.Unlock()
		return errors.New("not tried: a person has to log in")
	}
	s.RetryAt = now.UTC()
	err := c.Save(s)
	if err == nil {
		c.s = s
	}
	c.mu.Unlock()
	if err != nil {
		return err
	}
	return c.Login(email, password, "")
}

// SubmitSlider hands XPENG the result of a slider solved by a person.
func (c *Client) SubmitSlider(validate string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pool == nil {
		return errors.New("start the login first")
	}
	b := &bytes.Buffer{}
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(struct {
		Scene    string `json:"sceneType"`
		ID       string `json:"captchaId"`
		Validate string `json:"validate"`
	}{"LGN", CaptchaID, validate})
	_, err := c.send(request{path: "/verification/app/v3/drag/validate", signed: true, body: strings.TrimSpace(b.String())})
	return err
}

func (c *Client) adopt(data json.RawMessage, login bool) error {
	var t struct {
		UID     any    `json:"uid"`
		Access  string `json:"accessToken"`
		Refresh string `json:"refreshToken"`
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(&t); err != nil || t.Access == "" {
		return errors.New("XPENG accepted the request but sent no tokens")
	}
	s := c.s
	s.Access = t.Access
	if t.Refresh != "" {
		s.Refresh = t.Refresh
	}
	if t.UID != nil && fmt.Sprint(t.UID) != "" {
		s.UID = fmt.Sprint(t.UID)
	}
	if s.UID == "" || s.Refresh == "" {
		return errors.New("XPENG sent incomplete tokens")
	}
	s.RefreshAt = time.Now().UTC()
	if login {
		s.LoginAt = s.RefreshAt
	}
	// The old refresh token is already spent: keep the new one in memory even
	// if the disk refuses it.
	c.s = s
	return c.Save(s)
}

func (c *Client) refresh() error {
	token, err := c.unseal(c.s.Refresh)
	if err != nil {
		return err
	}
	if i := strings.Index(token, "eyJ"); i > 0 {
		token = token[i:]
	}
	body, _ := json.Marshal(map[string]string{"refreshToken": token})
	data, err := c.send(request{path: "/sso/app/v3/token/refresh", signed: true, authed: true, body: string(body)})
	var api *APIError
	if errors.As(err, &api) && !api.expired() {
		// Some versions of the endpoint read the token from the envelope only.
		data, err = c.send(request{path: "/sso/app/v3/token/refresh", signed: true, authed: true})
	}
	if errors.As(err, &api) && api.expired() {
		return fmt.Errorf("%w: %w", ErrLoginRequired, err)
	}
	if err != nil {
		return fmt.Errorf("token refresh: %w", err)
	}
	return c.adopt(data, false)
}

// call sends an authenticated request, refreshing the tokens at most once.
func (c *Client) call(path, body string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.s.Access == "" || c.pool == nil {
		return nil, ErrLoginRequired
	}
	r := request{path: path, body: body, signed: true, authed: true}
	data, err := c.send(r)
	var api *APIError
	if errors.As(err, &api) && api.refreshable() {
		if err := c.refresh(); err != nil {
			return nil, err
		}
		data, err = c.send(r)
	}
	if errors.As(err, &api) && api.expired() {
		return nil, fmt.Errorf("%w: %w", ErrLoginRequired, err)
	}
	return data, err
}

// optional reads something the program can do without. Unlike call, it never
// refreshes the tokens and never reports ErrLoginRequired: a refusal here, for
// example to an account that does not own the car, must not end the session.
func (c *Client) optional(r request, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.s.Access == "" || c.pool == nil {
		return errors.New("not logged in")
	}
	r.signed, r.authed = true, true
	pool, xid := c.pool, c.xid
	data, err := c.send(r)
	c.pool, c.xid = pool, xid
	if err != nil || len(data) == 0 {
		return err
	}
	return json.Unmarshal(data, out)
}

// Vehicle is one car the account can see.
type Vehicle struct {
	VIN        string          `json:"vin"`
	Type       string          `json:"vehicleTypeCode"`
	Appearance json.RawMessage `json:"vehicleAppearance"`
}

// Picture is the address of the picture the app shows, or "". It is read apart
// from the rest, so that an unexpected shape cannot hide the car.
func (v Vehicle) Picture() string {
	var a struct {
		Left  string `json:"pictureLeft"`
		Other string `json:"picture"`
	}
	if json.Unmarshal(v.Appearance, &a) != nil {
		return ""
	}
	if a.Left != "" {
		return a.Left
	}
	return a.Other
}

// Vehicles lists the cars of the account, shared ones included.
func (c *Client) Vehicles() ([]Vehicle, error) {
	data, err := c.call("/biz/v5/vehicle/v2/myVehicles", "{}")
	if err != nil {
		return nil, err
	}
	var list []Vehicle
	if json.Unmarshal(data, &list) == nil {
		return list, nil
	}
	var wrapped struct {
		Vehicles []Vehicle `json:"vehicles"`
		List     []Vehicle `json:"list"`
	}
	if err := json.Unmarshal(data, &wrapped); err != nil {
		return nil, err
	}
	return append(wrapped.Vehicles, wrapped.List...), nil
}

// CloudState reads the last state the cloud holds. It never contacts the car.
func (c *Client) CloudState(v Vehicle) (json.RawMessage, error) {
	body, _ := json.Marshal(struct {
		VIN  string `json:"vin"`
		Type string `json:"vehicleTypeCode"`
	}{v.VIN, v.Type})
	return c.call("/biz/v5/widget/vehicle/state", string(body))
}

// MQTTAccount is a broker credential. The password lives about a minute and is
// only needed to connect.
type MQTTAccount struct {
	ClientID string `json:"clientId"`
	Password string `json:"password"`
	Server   string `json:"serverSsl"`
}

// NewMQTTAccount asks for a broker credential.
func (c *Client) NewMQTTAccount() (a MQTTAccount, err error) {
	data, err := c.call("/biz/v5/mqtt/createMqttAccount/app", "")
	if err != nil {
		return a, err
	}
	var w struct {
		Account *MQTTAccount `json:"mqttAccount"`
	}
	if json.Unmarshal(data, &w) == nil && w.Account != nil {
		a = *w.Account
	} else if err := json.Unmarshal(data, &a); err != nil {
		return a, err
	}
	if a.ClientID == "" || a.Password == "" {
		return a, errors.New("XPENG sent no broker credential")
	}
	return a, nil
}
