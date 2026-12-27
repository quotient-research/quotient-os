package main

import (
	"strings"
	"testing"
)

func TestScreenSaysWhatIsKnownAboutTheClaim(t *testing.T) {
	link := "http://den.local/setup?code=ABCD-EFGH"
	unclaimed := parseSetupCode([]byte(`{"claimed":false,"setup_code":"ABCD-EFGH","setup_link":"` + link + `"}`))
	claimed := parseSetupCode([]byte(`{"claimed":true}`))
	for _, c := range []struct {
		name, health string
		claim        claim
		want, not    string
	}{
		{"unclaimed", "healthy", unclaimed, link, "is claimed"},
		{"claimed", "healthy", claimed, "is claimed. Open the Terminal app", "setup code"},
		{"claimed, still starting", "starting", claimed, "Wait until its status is healthy", "setup code"},
		{"not known, healthy", "healthy", claim{}, "If this Mainframe isn't claimed yet", "is claimed."},
		{"not known, starting", "starting", claim{}, "If this Mainframe isn't claimed yet", "is claimed."},
	} {
		got := render(state{name: "den", health: c.health, claim: c.claim})
		if !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%s: want %q and not %q in:\n%s", c.name, c.want, c.not, got)
		}
	}
}

func TestSetupLinkFallsBackToTheAddress(t *testing.T) {
	got := parseSetupCode([]byte(`{"claimed":false,"setup_link_ip":"http://192.0.2.7:9191/setup?code=ABCD-EFGH"}`))
	if got.Link != "http://192.0.2.7:9191/setup?code=ABCD-EFGH" || got.Claimed {
		t.Errorf("got %+v", got)
	}
}
