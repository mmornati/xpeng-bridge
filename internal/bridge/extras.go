package bridge

import (
	"encoding/json"
	"strings"
)

// Software is the state of Home Assistant's update entity. It cannot install
// anything: no command topic is announced.
type Software struct {
	Installed string `json:"installed_version"`
	Latest    string `json:"latest_version,omitempty"`
	Title     string `json:"title,omitempty"`
	Notes     string `json:"release_url,omitempty"`
}

// SetSoftware tells Home Assistant the car's software version.
func (b *Bridge) SetSoftware(s Software) {
	if !strings.HasPrefix(s.Notes, "https://") {
		s.Notes = ""
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.software = &s
	b.publishExtras()
}

// Message is a message of the XPENG app.
type Message struct {
	ID       string `json:"-"`
	Title    string `json:"title"`
	Text     string `json:"message"`
	Category string `json:"category"`
	Time     string `json:"time"`
}

// AddMessages sends the messages that are new, oldest first, so that each one
// can start an automation. The first time, only the latest is sent: the others
// arrived before the program started.
func (b *Bridge) AddMessages(list []Message) {
	b.mu.Lock()
	defer b.mu.Unlock()
	first := b.known == nil
	known := map[string]bool{}
	for i, m := range list {
		known[m.ID] = true
		if b.known[m.ID] || first && i < len(list)-1 {
			continue
		}
		b.message = &m
		b.publishMessage()
	}
	b.known = known
}

func (b *Bridge) publishMessage() {
	if b.message != nil {
		out, _ := json.Marshal(b.message)
		b.publish("xpeng/"+b.ID+"/message", out)
	}
}

// SetPicture gives Home Assistant the picture of the car.
func (b *Bridge) SetPicture(image []byte) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.picture = image
	b.publishExtras()
}

func (b *Bridge) publishExtras() {
	if b.software != nil {
		out, _ := json.Marshal(b.software)
		b.publish("xpeng/"+b.ID+"/software", out)
	}
	if b.picture != nil {
		b.publish("xpeng/"+b.ID+"/picture", b.picture)
	}
}
