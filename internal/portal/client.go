// Package portal asks XPENG's website for the car's data under the EU Data Act,
// waits for the file and hands it to the history.
//
// The website has its own session, which starts with a captcha. The program never
// answers one: a person signs in with a browser and gives the session's cookie.
package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/export"
)

const (
	// Site is XPENG's public website.
	Site          = "https://www.xpeng.com"
	sessionCookie = "wasxid-xp_website_oversea"
	api           = "/nextApi/dataAct/myData/download/"

	codeOK        = 2000
	codeSignedOut = 12150008
	codeLimit     = 429

	maxAnswer = 4 << 20
)

// everything is the list of what the website offers: "select all".
var everything = []string{"vehicle:dynamics", "vehicle:driver_input", "vehicle:powertrain", "vehicle:battery", "vehicle:access", "vehicle:health"}

var (
	// ErrSignedOut means the website wants a new login.
	ErrSignedOut = errors.New("the website's session has ended")
	// ErrCookie is returned for a text that is not the session's cookie.
	ErrCookie = errors.New("this is not the value of the cookie " + sessionCookie)
	// ErrBroken means the website itself has a problem.
	ErrBroken = errors.New("XPENG's website has a problem")
	errLimit  = errors.New("XPENG's limit of requests for today is reached")
)

// parseCookies accepts the Cookie line a browser sends to the website, of which
// it keeps the session's cookies, or the value of the first one alone.
func parseCookies(text string) (map[string]string, error) {
	text = strings.TrimSpace(text)
	if len(text) >= 7 && strings.EqualFold(text[:7], "cookie:") {
		text = text[7:]
	}
	if !strings.Contains(text, "=") {
		text = sessionCookie + "=" + text
	}
	found := map[string]string{}
	for part := range strings.SplitSeq(text, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		if !strings.HasPrefix(name, "wasx") && name != "deviceid" {
			continue
		}
		c := http.Cookie{Name: name, Value: value}
		if value == "" || c.Valid() != nil || strings.ContainsAny(value, " ,") {
			return nil, ErrCookie
		}
		found[name] = value
	}
	if len(found[sessionCookie]) < 16 {
		return nil, ErrCookie
	}
	return found, nil
}

// bare drops the address from an error: the one of a file gives access to it.
func bare(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		return u.Err
	}
	return err
}

// call sends one request the way the website's own page does.
func (p *Portal) call(ctx context.Context, method, path string, body map[string]any, out any) error {
	_, country, _ := strings.Cut(p.Locale, "-")
	page := p.Site + "/" + strings.ToLower(country) + "/data-act/my-data"
	address := p.Site + path
	var payload io.Reader
	if method == http.MethodGet {
		address += "?" + url.Values{"frontRedirect": {page}}.Encode()
	} else {
		body["frontRedirect"] = page
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, payload)
	if err != nil {
		return err
	}
	// With "application/json" alone in Accept, the website answers 502
	for k, v := range map[string]string{"Accept": "application/json, text/plain, */*", "Content-Type": "application/json", "User-Agent": "xpeng-bridge",
		"country": country, "language": p.Locale, "languageCode": p.Locale, "timezone": time.Local.String(), "Referer": page} {
		req.Header.Set(k, v)
	}
	for name, value := range p.state.Cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	resp, err := p.Web.Do(req)
	if err != nil {
		return fmt.Errorf("XPENG's website: %w", bare(err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return fmt.Errorf("XPENG's website: %w", err)
	}
	var answer struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	err = json.Unmarshal(b, &answer)
	if resp.StatusCode >= 500 || answer.Code >= 500 && answer.Code < 600 {
		return fmt.Errorf("%w (%s, code %d)", ErrBroken, resp.Status, answer.Code)
	}
	if err != nil {
		return fmt.Errorf("XPENG's website answered %s, not in JSON", resp.Status)
	}
	switch answer.Code {
	case codeOK:
	case codeSignedOut:
		return ErrSignedOut
	case codeLimit:
		return errLimit
	default:
		return fmt.Errorf("XPENG's website answered %s, code %d", resp.Status, answer.Code)
	}
	// The website may prolong the session with a new cookie
	for _, c := range resp.Cookies() {
		if strings.HasPrefix(c.Name, "wasx") && c.Value != "" && c.MaxAge >= 0 {
			p.state.Cookies[c.Name] = c.Value
		}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(answer.Data, out); err != nil {
		return fmt.Errorf("XPENG's website: unexpected answer: %w", err)
	}
	return nil
}

type vehicle struct {
	VIN   string `json:"vin"`
	Token string `json:"vinToken"`
}

// vehicle finds the car. It is also how the session is checked.
func (p *Portal) vehicle(ctx context.Context) (vehicle, error) {
	var data struct {
		Vehicles []vehicle `json:"vehicles"`
	}
	if err := p.call(ctx, http.MethodGet, api+"vehicles", nil, &data); err != nil {
		return vehicle{}, err
	}
	for _, v := range data.Vehicles {
		if v.Token != "" && (len(data.Vehicles) == 1 || v.VIN == p.VIN) {
			return v, nil
		}
	}
	if len(data.Vehicles) > 1 {
		return vehicle{}, errors.New("the account has several cars: set XPENG_VIN to one of them")
	}
	return vehicle{}, errors.New("this account may not ask for the car's data: the owner has to authorise it")
}

func (p *Portal) submit(ctx context.Context, v vehicle, days int) (string, error) {
	var data struct {
		Record string `json:"recordNo"`
	}
	// The field is called vin, but the website sends the token in it
	err := p.call(ctx, http.MethodPost, api+"submit", map[string]any{"vin": v.Token, "dataClusters": everything, "timeRange": days}, &data)
	if err == nil && data.Record == "" {
		err = errors.New("XPENG's website gave no number for the request")
	}
	return data.Record, err
}

// status gives what the website says of a request, empty when it is not listed.
func (p *Portal) status(ctx context.Context, record string) (string, error) {
	var list []struct {
		Record string `json:"recordNo"`
		Status string `json:"status"`
	}
	if err := p.call(ctx, http.MethodGet, api+"recentActivities", nil, &list); err != nil {
		return "", err
	}
	for _, a := range list {
		if a.Record == record {
			return a.Status, nil
		}
	}
	return "", nil
}

// download reads the file. It is on another server, which gets no cookie.
func (p *Portal) download(ctx context.Context, record string) (*export.Data, error) {
	var data struct {
		Address string `json:"downloadUrl"`
	}
	if err := p.call(ctx, http.MethodGet, api+"url/"+url.PathEscape(record), nil, &data); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(data.Address, "https://") {
		return nil, errors.New("the file has no https address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, data.Address, nil)
	if err != nil {
		return nil, errors.New("the file has a wrong address")
	}
	resp, err := p.Files.Do(req)
	if err != nil {
		return nil, fmt.Errorf("the file: %w", bare(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the file: %s", resp.Status)
	}
	d := &export.Data{}
	return d, d.Add("export.zip", resp.Body)
}
