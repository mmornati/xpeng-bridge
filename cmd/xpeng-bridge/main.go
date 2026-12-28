// Command xpeng-bridge copies an XPENG car's state to Home Assistant over MQTT.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	_ "time/tzdata" // the image has no time zone files

	mqtt "github.com/eclipse/paho.mqtt.golang"

	"github.com/mmornati/xpeng-bridge/grafana"
	"github.com/mmornati/xpeng-bridge/internal/bridge"
	"github.com/mmornati/xpeng-bridge/internal/export"
	"github.com/mmornati/xpeng-bridge/internal/portal"
	"github.com/mmornati/xpeng-bridge/internal/web"
	"github.com/mmornati/xpeng-bridge/internal/xpeng"
)

const broker = "iot-app-global.xiaopeng.com:8885"

// version is set when the image is built.
var version = "dev"

func main() {
	run := serve
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "probe":
			run = probe
		case "fields":
			run = fields
		case "ask":
			run = ask
		case "ask-full":
			run = askFull
		case "grafana-files":
			run = grafanaFiles
		case "reset-password":
			run = resetPassword
		case "version":
			fmt.Println(version)
			return
		default:
			fmt.Fprintln(os.Stderr, "usage: xpeng-bridge [probe|fields|ask|ask-full|reset-password|grafana-files folder|version]")
			os.Exit(2)
		}
	}
	if err := run(); err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// grafanaFiles writes the dashboards in a folder that Grafana reads.
func grafanaFiles() error {
	if len(os.Args) != 3 {
		return errors.New("grafana-files needs the folder to write to")
	}
	return grafana.Write(os.Args[2])
}

// probe checks the certificate against XPENG's servers. It uses no account.
func probe() error {
	dir, _ := certDir()
	lines, err := checkServers(dir)
	for _, l := range lines {
		fmt.Println(l)
	}
	return err
}

// checkServers opens a connection to both XPENG servers with the certificate.
func checkServers(dir string) (lines []string, err error) {
	api, _ := url.Parse(xpeng.BaseURL)
	var errs []error
	for _, addr := range []string{api.Host + ":443", broker} {
		host, _, _ := net.SplitHostPort(addr)
		cfg, err := xpeng.TLSConfig(dir, host)
		if err != nil {
			return nil, err
		}
		c, err := tls.DialWithDialer(&net.Dialer{Timeout: 15 * time.Second}, "tcp", addr, cfg)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", addr, err))
			continue
		}
		s := c.ConnectionState()
		lines = append(lines, fmt.Sprintf("%s: OK, %s, %s, certificate until %s", addr, tls.VersionName(s.Version),
			tls.CipherSuiteName(s.CipherSuite), s.PeerCertificates[0].NotAfter.Format(time.DateOnly)))
		c.Close()
	}
	return lines, errors.Join(errs...)
}

var private = regexp.MustCompile(`(^|[._])((?i:vin|lat|latitude|lon|longitude|uid|phone|address|email|token|id))([._]|$)|[a-z](Id|Vin|Uid|Phone|Email|Token|Address)$`)

// local calls the running container's own API.
func local(method, path string, out any) error {
	saved, err := loadSettings()
	if err != nil {
		return err
	}
	pw, err := saved.secret("LOGIN_PASSWORD")
	if err != nil {
		return err
	}
	_, port, err := net.SplitHostPort(env("LISTEN", ":8080"))
	if err != nil {
		return err
	}
	req, _ := http.NewRequest(method, "http://127.0.0.1:"+port+path, nil)
	req.SetBasicAuth("local", pw)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return fmt.Errorf("%s: %s", resp.Status, b)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ask sends the car one passive query, through the running container.
func ask() error { return local("POST", "/api/ask", &struct{}{}) }

// askFull asks the car for its whole state once. It wakes a sleeping car.
func askFull() error { return local("POST", "/api/ask-full", &struct{}{}) }

// fields prints what the running container has read, without the position or
// anything that identifies the car, so that the output can be shared.
func fields() error {
	var list []bridge.Reading
	if err := local("GET", "/api/fields", &list); err != nil {
		return err
	}
	for _, r := range list {
		if private.MatchString(r.Path) || len(r.Raw) > 24 {
			r.Raw, r.Text = "(hidden)", ""
		}
		fmt.Printf("%s | %s | %s | %s | %s | %s\n", r.Path, r.Name, r.Raw, r.Text, r.Source, r.Changed.Format(time.RFC3339))
	}
	return nil
}

func httpClient(certDir string) (*http.Client, error) {
	u, _ := url.Parse(xpeng.BaseURL)
	cfg, err := xpeng.TLSConfig(certDir, u.Host)
	if err != nil {
		return nil, err
	}
	return clientWith(cfg), nil
}

func clientWith(cfg *tls.Config) *http.Client {
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: &http.Transport{TLSClientConfig: cfg, IdleConnTimeout: 30 * time.Second},
		// Requests carry the account's tokens: never follow them elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func connectHA(c config, b *bridge.Bridge) {
	if c.MQTTURL == "" {
		slog.Warn("MQTT_URL is not set: nothing is sent to Home Assistant")
		return
	}
	o := mqtt.NewClientOptions().AddBroker(c.MQTTURL).SetClientID("xpeng-bridge-"+c.ID).
		SetUsername(c.MQTTUser).SetPassword(c.MQTTPassword).
		SetConnectRetry(true).SetConnectRetryInterval(30*time.Second).
		SetWill(bridge.BridgeTopic(c.ID), "offline", 1, true)
	o.SetOnConnectHandler(func(mqtt.Client) {
		slog.Info("connected to the home broker")
		go b.Announce()
	})
	o.SetConnectionLostHandler(func(_ mqtt.Client, err error) { slog.Warn("home broker lost", "error", err) })
	b.HA = mqtt.NewClient(o)
	b.HA.Connect().WaitTimeout(10 * time.Second)
}

// connectCar opens the live stream. Each connection needs a fresh password.
func connectCar(c config, api *xpeng.Client, b *bridge.Bridge) (mqtt.Client, error) {
	first, err := api.NewMQTTAccount()
	if err != nil {
		return nil, err
	}
	addr := first.Server
	if i := strings.Index(addr, "://"); i >= 0 {
		addr = addr[i+3:]
	}
	if addr == "" {
		addr = broker
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !strings.HasSuffix(host, ".xiaopeng.com") {
		return nil, fmt.Errorf("unexpected broker address %q", addr)
	}
	cfg, err := xpeng.TLSConfig(c.CertDir, host)
	if err != nil {
		return nil, err
	}
	next := &first
	o := mqtt.NewClientOptions().AddBroker("ssl://" + addr).SetClientID(first.ClientID).SetTLSConfig(cfg).
		SetProtocolVersion(4).SetKeepAlive(time.Minute).SetMaxReconnectInterval(10 * time.Minute)
	o.SetCredentialsProvider(func() (string, string) {
		a := next
		next = nil
		if a == nil {
			fresh, err := api.NewMQTTAccount()
			if err != nil {
				slog.Warn("no broker credential", "error", err)
			}
			a = &fresh
		}
		return first.ClientID, a.Password
	})
	o.SetConnectionLostHandler(func(_ mqtt.Client, err error) { slog.Warn("car stream lost", "error", err) })
	topic := "Xmart/Msg/User/" + api.Session().UID
	o.SetOnConnectHandler(func(m mqtt.Client) {
		slog.Info("connected to the car stream")
		m.Subscribe(topic, 1, func(_ mqtt.Client, msg mqtt.Message) { b.OnFrame(msg.Payload()) })
	})
	m := mqtt.NewClient(o)
	t := m.Connect()
	if !t.WaitTimeout(40 * time.Second) {
		m.Disconnect(0)
		return nil, errors.New("car stream: timeout")
	}
	return m, t.Error()
}

func pick(list []xpeng.Vehicle, vin string) (xpeng.Vehicle, error) {
	if vin == "" && len(list) == 1 {
		return list[0], nil
	}
	for _, v := range list {
		if vin != "" && v.VIN == vin {
			return v, nil
		}
	}
	if vin == "" && len(list) > 1 {
		return xpeng.Vehicle{}, errors.New("the account has several cars: set XPENG_VIN")
	}
	return xpeng.Vehicle{}, errors.New("the account does not see the car: check that it is shared")
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	slog.Info("starting", "version", version)
	s, err := loadSettings()
	if err != nil {
		return err
	}
	c, err := s.config()
	if err = errors.Join(err, c.checkCertificate()); err != nil {
		err = serveSetup(ctx, s, err)
	} else {
		time.Local = c.Zone
		err = run(ctx, c)
	}
	if !errors.Is(err, errRestart) {
		return err
	}
	slog.Info("starting again with the new settings")
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// The same process starts over. If it cannot, it ends and Docker starts it.
	return syscall.Exec(self, os.Args, os.Environ())
}

// run starts what the configuration turns on: the car's live data, the exports
// from XPENG, or both.
func run(ctx context.Context, c config) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	b := &bridge.Bridge{ID: c.ID, Texts: c.Texts, Live: c.Live, Exports: c.VMURL != "", Heartbeat: c.Heartbeat, Stalled: make(chan struct{}, 1)}
	pages := &web.Server{PagePassword: c.PagePassword, Texts: c.Texts, Live: c.Live, Setup: &setup{restart: func() { cancel(errRestart) }}}
	var car *live
	var err error
	if c.Live {
		if car, err = newLive(c, b, pages); err != nil {
			return err
		}
	}
	connectHA(c, b)
	if c.VMURL != "" {
		pages.Import = func(ctx context.Context, d *export.Data) (export.Summary, error) {
			sum, err := export.Import(ctx, c.VMURL, d)
			if sum.Skipped > 0 {
				slog.Warn("rows left out of the export, their time is not in seconds", "rows", sum.Skipped)
			}
			if len(sum.Unusable) > 0 {
				slog.Warn("columns without a usable value in the export", "columns", sum.Unusable)
			}
			if len(sum.Missing) > 0 {
				slog.Warn("columns not found in the export", "missing", sum.Missing)
			}
			return sum, err
		}
		pages.Download = func(ctx context.Context, from, to time.Time) (io.ReadCloser, error) {
			return export.Download(ctx, c.VMURL, from, to)
		}
		if pages.Portal, err = newPortal(c, b, pages.Import); err != nil {
			return err
		}
		go pages.Portal.Run(ctx)
	}
	slog.Info("pages ready", "listen", c.Listen, "live", c.Live, "exports", c.VMURL != "")
	var work func(context.Context, <-chan error) error
	if car != nil {
		work = car.run
	}
	err = serveUntil(ctx, c.Listen, pages.Handler(), work)
	if err != nil && !errors.Is(err, errRestart) {
		return err
	}
	if b.HA != nil {
		b.HA.Publish(bridge.BridgeTopic(c.ID), 1, true, "offline").WaitTimeout(2 * time.Second)
		b.HA.Disconnect(250)
	}
	return err
}

// live reads the car through the API of the XPENG app.
type live struct {
	c        config
	api      *xpeng.Client
	b        *bridge.Bridge
	valid    atomic.Bool // XPENG still accepts the session
	loggedIn chan struct{}
}

// newLive opens the saved session, and completes the bridge and the pages.
func newLive(c config, b *bridge.Bridge, pages *web.Server) (*live, error) {
	st := store(filepath.Join(c.DataDir, "session.json"))
	session, err := st.load()
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(session.Account, c.Email) {
		if session.Account != "" { // another account now: its login starts afresh, on the same device
			session = xpeng.Session{DeviceID: session.DeviceID}
		}
		session.Account = c.Email
		if err := st.save(session); err != nil {
			return nil, err
		}
	}
	h, err := httpClient(c.CertDir)
	if err != nil {
		return nil, err
	}
	api, err := xpeng.NewClient(h, session, st.save)
	if err != nil {
		return nil, err
	}
	public, err := xpeng.PublicTLSConfig(c.CertDir)
	if err != nil {
		return nil, err
	}
	api.Messages = clientWith(public)
	values := filepath.Join(c.DataDir, "values.json")
	b.Save = func(s bridge.Snapshot) error { return writeJSON(values, s) }
	b.Restore(lastValues(values))
	if c.VMURL != "" {
		b.History = bridge.NewHistory(c.VMURL)
	}
	l := &live{c: c, api: api, b: b, loggedIn: make(chan struct{}, 1)}
	l.valid.Store(api.LoggedIn())
	pages.Client, pages.Email, pages.Password = api, c.Email, c.Password
	pages.Valid, pages.Readings, pages.Ask, pages.AskFull = l.valid.Load, b.Readings, b.Ask, b.AskFull
	pages.Done = func() {
		slog.Info("logged in")
		l.valid.Store(true)
		select {
		case l.loggedIn <- struct{}{}:
		default:
		}
	}
	return l, nil
}

// run reads the car until the context ends or the pages fail.
func (l *live) run(ctx context.Context, failed <-chan error) error {
	c, api, b := l.c, l.api, l.b
	w := &worker{c: c, api: api, b: b}
	defer w.close()
	b.SetSession(l.valid.Load(), api.Session().LoginAt)
	for {
		var next <-chan time.Time
		if l.valid.Load() {
			err := w.step()
			if errors.Is(err, xpeng.ErrLoginRequired) {
				since := api.Session().LoginAt
				slog.Warn("session ended", "lasted", time.Since(since).Round(time.Minute), "error", err)
				err := api.LoginAgain(c.Email, c.Password, time.Now())
				if err == nil {
					slog.Info("logged in again without a captcha")
					w.close()
					b.SetSession(true, api.Session().LoginAt)
					continue
				}
				slog.Error("open the login page", "error", err)
				l.valid.Store(false)
				b.SetSession(false, since)
				w.close()
				continue
			}
			if err != nil {
				slog.Warn("update failed, will retry", "error", err)
			}
			next = time.After(c.Cloud)
		}
		select {
		case <-next:
		case <-b.Stalled:
			slog.Warn("the car stream delivers nothing, opening a new one")
			w.close()
		case <-l.loggedIn:
			w.close()
			b.SetSession(true, api.Session().LoginAt)
		case err := <-failed:
			return err
		case <-ctx.Done():
			return nil
		}
	}
}

// newPortal prepares the automatic exports. They stay off until a person gives a
// session of XPENG's website on the page.
func newPortal(c config, b *bridge.Bridge, add func(context.Context, *export.Data) (export.Summary, error)) (*portal.Portal, error) {
	path := filepath.Join(c.DataDir, "export.json")
	var saved portal.State
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &saved)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("export.json: %w", err)
	}
	p := portal.New(saved)
	p.Locale, p.VIN, p.Import = c.ExportLocale, c.VIN, add
	p.Save = func(s portal.State) error { return writeJSON(path, s) }
	p.Changed = func(s portal.Status) { b.SetExport(s.SignedOut, s.ImportedAt) }
	p.Changed(p.Status())
	return p, nil
}

type worker struct {
	c    config
	api  *xpeng.Client
	b    *bridge.Bridge
	car  xpeng.Vehicle
	live mqtt.Client
	stop chan struct{}
	// pictured is the address of the picture already sent.
	pictured   string
	extrasAt   time.Time // next reading of what rarely changes
	messagesAt time.Time
}

func (w *worker) close() {
	if w.live != nil {
		w.b.SetCar(nil, "", "")
		close(w.stop)
		w.live.Disconnect(250)
		w.live = nil
	}
}

func (w *worker) step() error {
	if w.car.VIN == "" {
		list, err := w.api.Vehicles()
		if err != nil {
			return err
		}
		if w.car, err = pick(list, w.c.VIN); err != nil {
			return err
		}
		slog.Info("car found", "vin", "…"+w.car.VIN[max(0, len(w.car.VIN)-4):])
	}
	data, err := w.api.CloudState(w.car)
	if err != nil {
		return err
	}
	if err := w.b.OnCloudState(data); err != nil {
		return fmt.Errorf("cloud state: %w", err)
	}
	s := w.api.Session()
	slog.Info("cloud state read", "fields", len(w.b.Readings()), "session_age", time.Since(s.LoginAt).Round(time.Minute), "last_refresh", s.RefreshAt.Format(time.RFC3339))
	if w.c.CarMQTT != "off" && w.live == nil {
		m, err := connectCar(w.c, w.api, w.b)
		if err != nil {
			return err
		}
		w.live, w.stop = m, make(chan struct{})
		w.b.SetCar(m, s.UID, w.car.VIN)
		if w.c.CarMQTT == "query" {
			go w.b.Poll(w.c.Parked, w.c.Active, w.stop)
		}
		if w.c.CarMQTT == "follow" {
			go w.b.Follow(w.stop)
		}
	}
	if now := time.Now(); now.After(w.extrasAt) {
		w.extrasAt = now.Add(extrasEvery)
		if err := w.extras(); err != nil {
			w.extrasAt = now.Add(extrasRetry)
			slog.Warn("software version or picture not read, will retry", "error", err)
		}
	}
	if now := time.Now(); now.After(w.messagesAt) {
		w.messagesAt = now.Add(messagesEvery)
		if err := w.messages(); err != nil {
			w.messagesAt = now.Add(extrasRetry)
			slog.Warn("messages not read, will retry", "error", err)
		}
	}
	return nil
}

func (w *worker) messages() error {
	list, err := w.api.ListMessages()
	if err != nil {
		return err
	}
	out := make([]bridge.Message, len(list))
	for i, m := range list {
		out[i] = bridge.Message{ID: m.ID, Title: m.Title, Text: m.Text, Category: m.Category, Time: m.Time}
	}
	w.b.AddMessages(out)
	slog.Info("messages read", "count", len(out))
	return nil
}

const (
	messagesEvery = 15 * time.Minute // six requests each time
	extrasEvery   = 6 * time.Hour
	extrasRetry   = time.Hour
)

// extras reads the software version and the picture, from XPENG's servers only.
func (w *worker) extras() error {
	s, err := w.api.Software(w.car)
	if s.Version != "" {
		w.b.SetSoftware(bridge.Software{Installed: s.Version, Latest: s.Latest, Title: s.Name, Notes: s.Notes})
		slog.Info("software version read", "installed", s.Version, "latest", s.Latest)
	}
	address := w.car.Picture()
	if address == "" || address == w.pictured {
		return err
	}
	image, failed := picture(address)
	if failed == nil {
		w.b.SetPicture(image)
		w.pictured = address
	}
	return errors.Join(err, failed)
}

const pictureMax = 5 << 20

// picture downloads the car's picture. The request carries no token.
func picture(address string) ([]byte, error) {
	if !strings.HasPrefix(address, "https://") {
		return nil, errors.New("picture: not an https address")
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Get(address)
	if err != nil {
		return nil, fmt.Errorf("picture: %w", err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, pictureMax+1))
	switch {
	case err != nil:
		return nil, fmt.Errorf("picture: %w", err)
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("picture: %s", resp.Status)
	case len(b) > pictureMax || !strings.HasPrefix(http.DetectContentType(b), "image/"):
		return nil, errors.New("picture: too large or not a picture")
	}
	return b, nil
}
