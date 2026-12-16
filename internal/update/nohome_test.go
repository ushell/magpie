package update

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

// This tree is a build that doesn't call home (CallsHome): on its own it
// asks usemagpie.ai for nothing. Each test here names no stand-in — neither
// MAGPIE_UPDATE_FEED nor MAGPIE_NOTES_FEED, nor this package's siteFeed or
// notesFeed — and the client it hands the package refuses every request and
// keeps each one: a test never reaches the network, and these ask for none.

// refusals is a client's transport that refuses every request and keeps each
// one it was handed.
type refusals struct {
	mu  sync.Mutex
	got []string
}

func (r *refusals) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.got = append(r.got, req.Method+" "+req.URL.Redacted())
	r.mu.Unlock()
	return nil, errors.New("a test reaches no network")
}

// all is every request handed over so far.
func (r *refusals) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.got...)
}

// noHome is this build as a computer gets it: no stand-in named, the update
// source automatic, and every request refused and written down.
func noHome(t *testing.T) *refusals {
	t.Helper()
	t.Setenv("MAGPIE_UPDATE_FEED", "")
	t.Setenv("MAGPIE_NOTES_FEED", "")
	sourceFor(t, "")
	oldFeed, oldNotes, oldClient := siteFeed, notesFeed, client
	siteFeed, notesFeed = Site+"/api/latest", Site+"/api/notes"
	r := &refusals{}
	client = &http.Client{Transport: r}
	t.Cleanup(func() { siteFeed, notesFeed, client = oldFeed, oldNotes, oldClient })
	return r
}

// askedNothing fails when r was handed a request, and unless err is
// ErrNoHome.
func askedNothing(t *testing.T, r *refusals, err error) {
	t.Helper()
	if got := r.all(); len(got) > 0 {
		t.Fatalf("a build that doesn't call home asked:\n%s", strings.Join(got, "\n"))
	}
	if !errors.Is(err, ErrNoHome) {
		t.Fatalf("want ErrNoHome, got %v", err)
	}
}

// The feed isn't asked for a release, on any channel, and nor is GitHub —
// Settings' GitHub only, and the fallback after a failed feed — since a
// release found there would replace this build.
func TestNoHomeAsksForNoRelease(t *testing.T) {
	ctx := context.Background()
	asks := []struct {
		name string
		ask  func() (*Release, error)
	}{
		{"Latest", func() (*Release, error) { return Latest(ctx) }},
		{"LatestIn", func() (*Release, error) { return LatestIn(ctx, "zh") }},
		{"LatestEvery", func() (*Release, error) { return LatestEvery(ctx, "en") }},
		{"LatestStable", func() (*Release, error) { return LatestStable(ctx) }},
	}
	for _, src := range []string{"", settings.UpdateSourceGitHub} {
		for _, a := range asks {
			t.Run("source "+src+" "+a.name, func(t *testing.T) {
				r := noHome(t)
				sourceFor(t, src)
				rel, err := a.ask()
				askedNothing(t, r, err)
				if rel != nil {
					t.Fatalf("answered release %s", rel.Version)
				}
			})
		}
	}
}

// The notes feed isn't asked either, GitHub no more than the site.
func TestNoHomeAsksForNoNotes(t *testing.T) {
	ctx := context.Background()
	asks := []struct {
		name string
		ask  func() error
	}{
		{"NotesBetween", func() error {
			_, err := NotesBetween(ctx, "0.1.6000", "0.1.6632", "en")
			return err
		}},
		{"NotesBetweenTotal", func() error {
			_, _, err := NotesBetweenTotal(ctx, "0.1.6000", "0.1.6632", "en")
			return err
		}},
		{"NotesBack", func() error {
			_, err := NotesBack(ctx, "0.1.6632", 10, "en")
			return err
		}},
	}
	for _, src := range []string{"", settings.UpdateSourceGitHub} {
		for _, a := range asks {
			t.Run("source "+src+" "+a.name, func(t *testing.T) {
				r := noHome(t)
				sourceFor(t, src)
				askedNothing(t, r, a.ask())
			})
		}
	}
}

// A stand-in a test names is read whatever the build says: the feed through
// MAGPIE_UPDATE_FEED, through this package's siteFeed, or as the address
// latestAt is given. A build that calls home reads the site's own as well.
func TestNoHomeReadsAStandInFeed(t *testing.T) {
	for _, by := range []string{"MAGPIE_UPDATE_FEED", "siteFeed", "latestAt's own"} {
		t.Run(by, func(t *testing.T) {
			w := newFallbackWorld(t, "0.1.6633")
			oldFeed := siteFeed
			t.Cleanup(func() { siteFeed = oldFeed })
			feed, _ := liveFeed(t, w, "0.1.6633")
			site := siteFeed
			sourceFor(t, "")
			var (
				rel *Release
				err error
			)
			switch by {
			case "MAGPIE_UPDATE_FEED":
				t.Setenv("MAGPIE_UPDATE_FEED", site)
				siteFeed = Site + "/api/latest"
				rel, err = Latest(context.Background())
			case "siteFeed":
				rel, err = Latest(context.Background())
			case "latestAt's own":
				siteFeed = Site + "/api/latest"
				rel, err = latestAt(context.Background(), site, "", "")
			}
			if err != nil || rel == nil || rel.Version != "0.1.6633" {
				t.Fatalf("the stand-in's release didn't come: %v %+v", err, rel)
			}
			if feed.Load() != 1 {
				t.Fatalf("the stand-in was asked %d times", feed.Load())
			}
		})
	}
}

// The notes likewise, through MAGPIE_NOTES_FEED and through this package's
// notesFeed.
func TestNoHomeReadsStandInNotes(t *testing.T) {
	for _, by := range []string{"MAGPIE_NOTES_FEED", "notesFeed"} {
		t.Run(by, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				rw.Write([]byte(`{"releases":[{"version":"0.1.6633","notes":"what changed"}]}`))
			}))
			t.Cleanup(srv.Close)
			old := notesFeed
			t.Cleanup(func() { notesFeed = old })
			notesFeed = Site + "/api/notes"
			t.Setenv("MAGPIE_NOTES_FEED", "")
			sourceFor(t, "")
			if by == "MAGPIE_NOTES_FEED" {
				t.Setenv("MAGPIE_NOTES_FEED", srv.URL)
			} else {
				notesFeed = srv.URL
			}
			notes, err := NotesBetween(context.Background(), "0.1.6000", "0.1.6633", "")
			if err != nil || len(notes) != 1 || notes[0].Version != "0.1.6633" {
				t.Fatalf("the stand-in's notes didn't come: %v %v", notes, err)
			}
			if hits.Load() != 1 {
				t.Fatalf("the stand-in was asked %d times", hits.Load())
			}
		})
	}
}
