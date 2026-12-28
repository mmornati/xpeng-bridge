package portal

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/mmornati/xpeng-bridge/internal/export"
)

const (
	every   = 7 * 24 * time.Hour // between two requests
	again   = 24 * time.Hour     // after a request that failed, and between two checks of the session
	retry   = time.Hour          // after an error on the way
	look    = 5 * time.Minute    // while XPENG prepares the file
	patient = 48 * time.Hour     // after that a request is given up
)

// State is what has to survive a restart. The cookies give access to the account.
type State struct {
	Cookies     map[string]string `json:"cookies,omitempty"`
	SignedOut   bool              `json:"signed_out"`       // a person has to sign in again
	Record      string            `json:"record,omitempty"` // the request under way
	RequestedAt time.Time         `json:"requested_at"`
	NextAt      time.Time         `json:"next_at"`
	ImportedAt  time.Time         `json:"imported_at"`
	Points      int               `json:"points"` // written by the last import
	Error       string            `json:"error,omitempty"`
}

// Status is what may be shown.
type Status struct {
	On         bool      `json:"on"`
	SignedOut  bool      `json:"signedOut"`
	Waiting    bool      `json:"waiting"` // XPENG prepares a file
	NextAt     time.Time `json:"nextAt"`
	ImportedAt time.Time `json:"importedAt"`
	Points     int       `json:"points"`
	Error      string    `json:"error"`
}

// Portal asks for an export every week. It sends nothing before Connect.
type Portal struct {
	Site    string
	Locale  string        // the website's version, such as fr-FR
	VIN     string        // needed when the account sees several cars
	Pause   time.Duration // before the second try of Connect
	Web     *http.Client
	Files   *http.Client
	Import  func(context.Context, *export.Data) (export.Summary, error)
	Save    func(State) error
	Changed func(Status) // may be nil

	wake  chan struct{}
	work  sync.Mutex // one thing at a time; guards state
	state State

	mu    sync.Mutex // guards shown, which is read while work goes on
	shown Status
}

// New restores a saved state.
func New(s State) *Portal {
	// A redirection would carry the session elsewhere: none is followed.
	client := func(limit time.Duration) *http.Client {
		return &http.Client{Timeout: limit, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	p := &Portal{Site: Site, Locale: "fr-FR", Pause: 3 * time.Second, Web: client(30 * time.Second), Files: client(10 * time.Minute), wake: make(chan struct{}, 1), state: s}
	p.show()
	return p
}

func (p *Portal) show() {
	s := p.state
	p.mu.Lock()
	defer p.mu.Unlock()
	p.shown = Status{On: len(s.Cookies) > 0, SignedOut: s.SignedOut, Waiting: s.Record != "", NextAt: s.NextAt, ImportedAt: s.ImportedAt, Points: s.Points, Error: s.Error}
}

// Status tells where things stand.
func (p *Portal) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.shown
}

func (p *Portal) keep() error {
	p.show()
	if p.Changed != nil {
		p.Changed(p.Status())
	}
	return p.Save(p.state)
}

// Connect takes the session's cookie, once the website has accepted it.
func (p *Portal) Connect(ctx context.Context, text string) error {
	cookies, err := parseCookies(text)
	if err != nil {
		return err
	}
	p.work.Lock()
	defer p.work.Unlock()
	before := p.state.Cookies
	p.state.Cookies = cookies
	_, err = p.vehicle(ctx)
	if errors.Is(err, ErrBroken) { // often gone the second time
		select {
		case <-ctx.Done():
		case <-time.After(p.Pause):
		}
		_, err = p.vehicle(ctx)
	}
	if err != nil {
		slog.Warn("export: not connected", "error", err)
		p.state.Cookies = before
		return err
	}
	p.state.SignedOut, p.state.Error = false, ""
	slog.Info("export: connected to XPENG's website")
	select {
	case p.wake <- struct{}{}:
	default:
	}
	return p.keep()
}

// Disconnect forgets the session. The dates stay, so that connecting again does
// not send a request too early.
func (p *Portal) Disconnect() error {
	p.work.Lock()
	defer p.work.Unlock()
	p.state.Cookies, p.state.SignedOut, p.state.Record, p.state.Error = nil, false, "", ""
	return p.keep()
}

// Run works until ctx ends.
func (p *Portal) Run(ctx context.Context) {
	for {
		wait := p.step(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-p.wake:
		case <-time.After(wait):
		}
	}
}

// step does what is due and gives the time until the next step.
func (p *Portal) step(ctx context.Context, now time.Time) time.Duration {
	p.work.Lock()
	defer p.work.Unlock()
	if len(p.state.Cookies) == 0 || p.state.SignedOut {
		return again // Connect wakes it
	}
	before, cookies := p.state, maps.Clone(p.state.Cookies)
	wait, err := p.next(ctx, now)
	if ctx.Err() != nil {
		return 0 // the program stops: the same step is done after the restart
	}
	p.state.Error = ""
	if err != nil {
		p.state.Error = err.Error()
		p.state.SignedOut = errors.Is(err, ErrSignedOut)
		slog.Warn("export", "error", err)
	}
	if p.state.SignedOut != before.SignedOut || p.state.Error != before.Error || p.state.Record != before.Record ||
		!p.state.NextAt.Equal(before.NextAt) || !p.state.ImportedAt.Equal(before.ImportedAt) || !maps.Equal(p.state.Cookies, cookies) {
		if err := p.keep(); err != nil {
			slog.Error("export: state not saved", "error", err)
		}
	}
	return wait
}

func (p *Portal) next(ctx context.Context, now time.Time) (time.Duration, error) {
	switch {
	case p.state.Record != "":
		return p.collect(ctx, now)
	case now.Before(p.state.NextAt):
		// Reading the page now and then keeps the session, and tells early when it ends
		_, err := p.vehicle(ctx)
		if err != nil && !errors.Is(err, ErrSignedOut) {
			return retry, err
		}
		return max(time.Minute, min(again, p.state.NextAt.Sub(now))), err
	}
	v, err := p.vehicle(ctx)
	if err != nil {
		return retry, err
	}
	days := 14 // twice the interval: a week can be missed
	if now.Sub(p.state.ImportedAt) > 13*24*time.Hour {
		days = 30
	}
	// Saved first: whatever happens next, one request a day at most
	p.state.NextAt = now.Add(again)
	if err := p.keep(); err != nil {
		return retry, err
	}
	record, err := p.submit(ctx, v, days)
	if err != nil {
		return again, err
	}
	slog.Info("export: asked for", "days", days)
	p.state.Record, p.state.RequestedAt, p.state.NextAt = record, now, now.Add(every)
	return look, nil
}

// collect waits for the file and imports it.
func (p *Portal) collect(ctx context.Context, now time.Time) (time.Duration, error) {
	giveUp := func(reason string) (time.Duration, error) {
		p.state.Record, p.state.NextAt = "", now.Add(again)
		return again, errors.New(reason)
	}
	late := now.Sub(p.state.RequestedAt) > patient
	status, err := p.status(ctx, p.state.Record)
	switch {
	case errors.Is(err, ErrSignedOut):
		return again, err
	case err != nil && late:
		return giveUp("the file could not be fetched for two days: " + err.Error())
	case err != nil:
		return retry, err
	}
	switch status {
	case "AVAILABLE", "DOWNLOADED":
	case "FAILED", "EXPIRED":
		return giveUp("XPENG could not prepare the file")
	default: // PENDING, GENERATING, or not listed yet
		if late {
			return giveUp("XPENG has not prepared the file in two days")
		}
		return look, nil
	}
	done, ok := export.Begin()
	if !ok {
		return look, nil // a person is importing a file
	}
	defer done()
	data, err := p.download(ctx, p.state.Record)
	var sum export.Summary
	if err == nil {
		sum, err = p.Import(ctx, data)
	}
	switch {
	case errors.Is(err, ErrSignedOut):
		return again, err
	case err != nil && late:
		return giveUp("the file could not be imported for two days: " + err.Error())
	case err != nil:
		return retry, err
	}
	slog.Info("export added", "stretches", sum.Added, "known", sum.Known, "points", sum.Points)
	p.state.Record, p.state.ImportedAt, p.state.Points = "", now, sum.Points
	return min(again, max(time.Minute, p.state.NextAt.Sub(now))), nil
}
