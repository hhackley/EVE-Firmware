package glass

import (
	"fmt"
	"regexp"
)

// A display projection. There is deliberately no fetch, installer or restart interface.
type ReleasePhase uint8

const (
	Available ReleasePhase = iota
	Downloading
	Downloaded
	Checking
	ChecksumOK
	Authentic
	Compatible
	Approved
	Installed
	RestartNeeded
)

type Release struct {
	Version                                                                          string
	Phase                                                                            ReleasePhase
	Progress                                                                         int
	Invalid, Interrupted, Mismatch, Unsigned, Incompatible, Denied, Failed, Recovery bool
}

var releaseVersion = regexp.MustCompile("^[0-9]{1,4}[.][0-9]{1,4}[.][0-9]{1,4}$")

func (r Release) Status() (string, bool) {
	if !releaseVersion.MatchString(r.Version) || r.Invalid || r.Phase > RestartNeeded || r.Progress < 0 || r.Progress > 100 || r.Phase >= Downloaded && r.Progress != 100 {
		return "Invalid metadata", false
	}
	switch {
	case r.Interrupted:
		return "Download interrupted", false
	case r.Phase >= Checking && r.Mismatch:
		return "Checksum mismatch", false
	case r.Phase >= ChecksumOK && r.Unsigned:
		return "Publisher unverified", false
	case r.Phase >= Authentic && r.Incompatible:
		return "Incompatible", false
	case r.Phase >= Compatible && r.Denied:
		return "Authorization required", false
	case r.Phase >= Approved && r.Recovery:
		return "Recovery required", false
	case r.Phase >= Approved && r.Failed:
		return "Installation failed", false
	}
	return [...]string{"Update available", "Downloading", "Downloaded", "Verifying", "Checksum verified", "Publisher verified", "Compatible", "Install authorized", "Installed", "Restart required"}[r.Phase], r.Phase < RestartNeeded
}
func (r *Release) Step() {
	if _, ok := r.Status(); !ok {
		return
	}
	r.Phase++
	if r.Phase == Downloading {
		r.Progress = 48
	} else {
		r.Progress = 100
	}
}
func (m Model) updateCards() (string, []homeCard) {
	a := m.Admin
	if m.Nav.route() == "Updates" {
		return "Updates", []homeCard{item("Installed version", fallback(m.Firmware, "Unavailable")), item("Native channel", fallback(a.Channel, "Unconfigured")), item("EVE distribution", "Blocked"), item("Release service", "No check performed"), link("Release simulation", "Offline sample only")}
	}
	r := a.Release
	status, can := r.Status()
	if status == "Invalid metadata" {
		return "Release simulation", []homeCard{item("Rejected", status)}
	}
	proof := func(p ReleasePhase) string {
		if r.Phase >= p && !r.Interrupted && !r.Mismatch && !(p >= Authentic && r.Unsigned) && !(p >= Compatible && r.Incompatible) && !(p >= Approved && r.Denied) {
			return "Verified"
		}
		return "No assurance"
	}
	list := []homeCard{item("Sample version", r.Version), item("Release notes", "Terminal compatibility test"), item("Status", status), item("Download", fmt.Sprintf("%d%%", r.Progress)), item("Checksum", proof(ChecksumOK)), item("Publisher", proof(Authentic)), item("Compatibility", proof(Compatible)), item("Install permission", choose(proof(Approved) == "Verified", "Simulated approval", "Not granted"))}
	if can {
		list = append(list, link("Advance simulation", "No device changes"))
	}
	return "Release simulation", list
}
