package xpeng

import (
	"errors"
	"net/url"
)

// Software is what XPENG says about the car's software.
type Software struct {
	Version string
	Name    string
	Notes   string // address of the release notes
	Latest  string // the version offered, Version when there is none, "" when unknown
}

type softwareInfo struct {
	UpgradeID int    `json:"upgradeId"`
	Version   string `json:"osVersion"`
	Name      string `json:"osName"`
	Notes     string `json:"releaseNotesUrl"`
}

// noUpgrade is the code for a car that has no update waiting.
const noUpgrade = 14000002

// Software reads the installed version and the one offered. It never contacts
// the car.
func (c *Client) Software(v Vehicle) (Software, error) {
	vin := url.QueryEscape(v.VIN)
	var now, next softwareInfo
	if err := c.optional(request{method: "GET", path: "/ota/remote/v1/vehicle/getOsVersion?vin=" + vin}, &now); err != nil {
		return Software{}, err
	}
	if now.Version == "" {
		return Software{}, errors.New("XPENG sent no software version")
	}
	s := Software{Version: now.Version, Name: now.Name, Notes: now.Notes}
	err := c.optional(request{method: "GET", path: "/ota/remote/v1/vehicle/getUpgradeInfo?vin=" + vin + "&upgradeId=0"}, &next)
	var api *APIError
	switch {
	case errors.As(err, &api) && api.Code == noUpgrade, err == nil && next.UpgradeID == 0:
		s.Latest = s.Version
	case err != nil:
		return s, err
	case next.Version != "":
		s.Latest, s.Name, s.Notes = next.Version, next.Name, next.Notes
	}
	return s, nil
}
