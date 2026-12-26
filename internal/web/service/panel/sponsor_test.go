package panel

import (
	"testing"
	"time"
)

func TestActiveSponsorsFiltersWindowsAndLogos(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	from := now.Add(-time.Hour)
	until := now.Add(time.Hour)
	disabled := false
	raw := &SponsorList{
		Contact: "https://example.com/contact",
		Sponsors: []Sponsor{
			{ID: "active", Slots: []string{"dashboard"}, From: &from, Until: until, Link: "https://example.com", Logo: "acme.png"},
			{ID: "disabled", Enable: &disabled, Slots: []string{"login"}, Until: until, Link: "https://example.com"},
			{ID: "expired", Slots: []string{"page"}, Until: now.Add(-time.Minute), Link: "https://example.com"},
			{ID: "badlogo", Slots: []string{"page"}, Until: until, Link: "https://example.com", Logo: "../bad.png"},
		},
	}
	active := activeSponsors(raw, now)
	if len(active.Sponsors) != 2 || active.Contact != "https://example.com/contact" {
		t.Fatalf("active sponsors = %+v", active)
	}
	if active.Sponsors[0].Logo != "/sponsors/logo/acme.png" || active.Sponsors[1].Logo != "" {
		t.Fatalf("sponsor logos = %+v", active.Sponsors)
	}
}
