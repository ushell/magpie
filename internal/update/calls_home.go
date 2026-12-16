package update

import (
	"errors"
	"os"
	"strings"
)

// CallsHome says whether this build of magpie, on its own, talks to
// usemagpie.ai and PostHog: the day's count and what goes with it
// (internal/stats), the plugins' counts, the partners list
// (internal/provider), the update feed and the release notes. This tree is
// built for one computer and reports nothing, so it is false: none of that
// is asked or sent, whatever the version, the settings and the
// environment. What the user asks for still goes (a share, a like, a page
// of the site opened), and so do the public lists a price and a name are
// read from (models.dev, the exchange rates).
//
// A test that reads what a feed would give names a stand-in of its own
// (MAGPIE_UPDATE_FEED, MAGPIE_NOTES_FEED, MAGPIE_STATS_HOST, MAGPIE_SITE_HOST,
// MAGPIE_PARTNERS, or this package's siteFeed and notesFeed), and that is
// read whatever this says: feedRead and notesRead know one by its address,
// which is never the site's own.
const CallsHome = false

// ErrNoHome is what the feed and the notes answer in a build that doesn't
// call home: asked for nothing.
var ErrNoHome = errors.New("this build of magpie doesn't ask usemagpie.ai for updates or release notes")

// AsksForReleases says whether this build asks for a release on its own:
// one that calls home, or one with a feed a test names (MAGPIE_UPDATE_FEED).
func AsksForReleases() bool {
	return CallsHome || os.Getenv("MAGPIE_UPDATE_FEED") != ""
}

// feedRead says whether feed is asked: always where releases are asked for;
// otherwise only a stand-in a test names (this package's siteFeed, or the
// address latestAt is given), never the site's own.
func feedRead(feed string) bool {
	return AsksForReleases() || !strings.HasPrefix(feed, Site+"/api/latest")
}

// notesRead is feedRead for the notes (MAGPIE_NOTES_FEED, notesFeed).
func notesRead() bool {
	return CallsHome || os.Getenv("MAGPIE_NOTES_FEED") != "" || !strings.HasPrefix(NotesFeed(), Site+"/api/notes")
}
