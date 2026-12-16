package provider

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// This tree is a build that doesn't call home (update.CallsHome): the
// partners list isn't fetched from usemagpie.ai, and with no partner listed
// there is nothing to count for one, so the Plugins page's openings aren't
// counted either. Under go test a list is "off" unless named
// (partnersSource), which is what this build has everywhere; these tests
// give partnersSource the running magpie's answer.

// A running magpie of this build lists no partners: the site isn't asked.
func TestNoHomeListsNoPartners(t *testing.T) {
	t.Setenv("MAGPIE_PARTNERS", "")
	if got := partnersSourceFrom(false); got != "off" {
		t.Fatalf("a build that doesn't call home would list the site's partners from %s", got)
	}
}

// A list named for it (MAGPIE_PARTNERS) is read whatever the build says.
func TestNoHomeReadsAStandInPartnersList(t *testing.T) {
	t.Setenv("MAGPIE_PARTNERS", "https://partners.example/list")
	if got := partnersSourceFrom(false); got != "https://partners.example/list" {
		t.Fatalf("list = %q, want the stand-in's", got)
	}
}

// With no list, the Plugins page's openings aren't counted, and no file is
// written for them.
func TestNoHomeCountsNoPagesForNoPartners(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	t.Setenv("DO_NOT_TRACK", "")
	t.Setenv("MAGPIE_NO_STATS", "")
	t.Setenv("MAGPIE_PARTNERS", "off")
	resetPartners()
	t.Cleanup(resetPartners)
	CountPage(PagePlugins)
	CountPartner(PartnerShown, "acme")
	if got := PageCounts(time.Now().Add(24 * time.Hour)); len(got) != 0 {
		t.Fatalf("a build that doesn't call home counted the Plugins page's openings: %v", got)
	}
	if _, err := os.Stat(partnerCountFile()); err == nil {
		t.Fatal("partner counts were written")
	}
}
