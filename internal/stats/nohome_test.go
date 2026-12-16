package stats

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yetone/magpie/internal/settings"
)

// This tree is a build that doesn't call home (update.CallsHome): the day's
// count, what goes with it, and the plugins' counts are neither sent nor
// asked, whatever the version and the settings. These tests name no
// stand-in (MAGPIE_STATS_HOST, MAGPIE_SITE_HOST), turn nothing off, and
// refuse every request: a test never reaches the network, and these ask
// for none.

// refused is http's default transport for a test: it refuses every request
// and keeps each one.
type refused struct {
	mu  sync.Mutex
	got []string
}

func (r *refused) RoundTrip(req *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.got = append(r.got, req.Method+" "+req.URL.Redacted())
	r.mu.Unlock()
	return nil, errors.New("a test reaches no network")
}

// all is every request handed over so far.
func (r *refused) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.got...)
}

// noStandIn is this build as a computer gets it: folders of the test's own,
// the switches off, and no stand-in named.
func noStandIn(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("MAGPIE_NO_STATS", "")
	t.Setenv("MAGPIE_STATS_HOST", "")
	t.Setenv("MAGPIE_SITE_HOST", "")
}

// refuseAll makes http's default transport refuse every request and keep
// each one.
func refuseAll(t *testing.T) *refused {
	t.Helper()
	r := &refused{}
	old := http.DefaultTransport
	http.DefaultTransport = r
	t.Cleanup(func() { http.DefaultTransport = old })
	return r
}

func askedNothing(t *testing.T, r *refused) {
	t.Helper()
	if got := r.all(); len(got) > 0 {
		t.Fatalf("a build that doesn't call home asked:\n%s", strings.Join(got, "\n"))
	}
}

// The day's event isn't sent, for a version a release would send it under,
// and no id is made for this computer.
func TestNoHomeSendsNothing(t *testing.T) {
	noStandIn(t)
	r := refuseAll(t)
	if err := Send(context.Background(), "0.1.6632", "app", time.Now()); err != nil {
		t.Fatal(err)
	}
	askedNothing(t, r)
	for _, f := range []string{"install-id", "stats-sent"} {
		if _, err := os.Stat(filepath.Join(settings.Dir(), f)); !os.IsNotExist(err) {
			t.Errorf("%s was written (%v)", f, err)
		}
	}
}

// Run, which sends the day's event for as long as magpie runs, ends at
// once.
func TestNoHomeRunEndsAtOnce(t *testing.T) {
	noStandIn(t)
	done := make(chan struct{})
	go func() {
		Run("0.1.6632", "app")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run is still going: it would send the day's count in an hour")
	}
}

// Discover's counts aren't asked: an empty board, and no error.
func TestNoHomeAsksForNoPluginCounts(t *testing.T) {
	noStandIn(t)
	r := refuseAll(t)
	board, err := PluginCounts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	askedNothing(t, r)
	if board.Plugins == nil || board.Servers == nil || len(board.Plugins) != 0 || len(board.Servers) != 0 {
		t.Fatalf("want an empty board, got %+v", board)
	}
}

// A stand-in a test names is read whatever the build says: the counts come
// from MAGPIE_SITE_HOST.
func TestNoHomeReadsStandInCounts(t *testing.T) {
	noStandIn(t)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Write([]byte(`{"plugins":{"acme":{"users":3,"likes":1}}}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("MAGPIE_SITE_HOST", srv.URL)
	board, err := PluginCounts(context.Background())
	if err != nil || board.Plugins["acme"].Users != 3 {
		t.Fatalf("the stand-in's counts didn't come: %+v %v", board, err)
	}
}
