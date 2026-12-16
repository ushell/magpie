package groupshare

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/yetone/magpie/internal/provider"
)

// refusals is a transport no request gets through: each is remembered,
// and answered with an error.
type refusals struct{ asked []string }

func (r *refusals) RoundTrip(req *http.Request) (*http.Response, error) {
	r.asked = append(r.asked, req.Method+" "+req.URL.String())
	return nil, errors.New("a test reaches no network")
}

// imported is a group of this computer's imported from a link on the
// site the test named, as a user's is: what the Routing page's ask for
// the author's newer versions is about.
func imported(t *testing.T) (context.Context, string) {
	t.Helper()
	s := newSite(t)
	ctx := context.Background()
	m, err := Publish(ctx, "mine", Meta{Title: "Theirs", Public: true})
	if err != nil {
		t.Fatal(err)
	}
	p, err := Fetch(ctx, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	res, err := provider.ImportShared(p.Group, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := Imported(res.ID, p); err != nil {
		t.Fatal(err)
	}
	// Publish and Fetch asked the stand-in; what follows counts anew
	s.mu.Lock()
	s.asked = nil
	s.mu.Unlock()
	return ctx, res.ID
}

// This tree is a build that doesn't call home (update.CallsHome): with a
// group imported from a link on the site, the Routing page's own ask for
// its author's newer versions (Updates, once a page load) asks the site
// for nothing, so which shares this computer took is not told. What the
// user asks for still goes (the gallery, a share, a like). A test that
// wants the ask names a site of its own (MAGPIE_SHARE_SITE), and that is
// asked whatever this build does.
func TestNoHomeAsksForNoNewerSharedGroups(t *testing.T) {
	home(t)
	ctx, _ := imported(t)
	// the site as the app names it, with nothing getting through
	t.Setenv("MAGPIE_SHARE_SITE", "")
	oldSite := Site
	Site = func() string { return "https://usemagpie.ai" }
	t.Cleanup(func() { Site = oldSite })
	r := &refusals{}
	oldT := http.DefaultTransport
	http.DefaultTransport = r
	t.Cleanup(func() { http.DefaultTransport = oldT })

	u, err := Updates(ctx)
	if err != nil || len(u) != 0 {
		t.Fatalf("Updates = %v, %v; want none, quietly", u, err)
	}
	if len(r.asked) != 0 {
		t.Fatalf("asked %v", r.asked)
	}
}

// The same ask, to a site a test names, is made: the author's newer
// version is heard of there.
func TestNoHomeAsksAStandInForNewerSharedGroups(t *testing.T) {
	home(t)
	ctx, gid := imported(t)
	if _, err := Publish(ctx, "mine", Meta{Title: "Theirs", Public: true}); err != nil {
		t.Fatal(err)
	}
	// a page load after the hour
	updates.Lock()
	updates.at = updates.at.AddDate(0, 0, -1)
	updates.Unlock()
	u, err := Updates(ctx)
	if err != nil || u[gid].Version != 2 {
		t.Fatalf("Updates = %v, %v; want %s at version 2", u, err, gid)
	}
}
