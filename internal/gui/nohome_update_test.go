package gui

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/update"
)

// This tree is a build that doesn't call home (update.CallsHome): its
// updater asks for no release, even under a version a release would be
// sent from, so the Version row reads as a build from source's does (no
// check, no error), and a fresh install asks for no Stable version. A test
// that wants a check names a feed of its own (MAGPIE_UPDATE_FEED).
func TestNoHomeUpdatesNothing(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	t.Setenv("USERPROFILE", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(h, ".cache"))
	t.Setenv("MAGPIE_UPDATE_FEED", "")
	oldV := Version
	Version = "0.1.6632"
	t.Cleanup(func() { Version = oldV })
	// a fresh install would ask for Stable's version before the check
	freshInstall.Store(true)
	t.Cleanup(func() { freshInstall.Store(false) })
	oldStable, oldEvery := latestStable, latestEvery
	latestStable = func(context.Context) (*update.Release, error) {
		t.Error("a build that doesn't call home asked for Stable's release")
		return nil, errors.New("a test reaches no network")
	}
	latestEvery = latestStable
	t.Cleanup(func() { latestStable, latestEvery = oldStable, oldEvery })

	o := updates
	u := &updater{}
	updates = u
	t.Cleanup(func() { updates = o })
	mux := http.NewServeMux()
	updateRoutes(mux, &quitCount{})
	post := func(path, in string) updateJSON {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(in)))
		var j updateJSON
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &j) != nil {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return j
	}

	// Settings' Check
	if j := post("/api/update/check", "{}"); j.State != "source" || j.Error != "" {
		t.Fatalf("Check: %+v", j)
	}
	// the clock's check: the same
	u.checkByClock()
	if j := u.json(); j.State != "source" || j.Error != "" {
		t.Fatalf("the clock's check: %+v", j)
	}
}
