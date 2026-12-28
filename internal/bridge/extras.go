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
