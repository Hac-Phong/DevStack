package stack

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestExtraCatalog(t *testing.T) {
	e := engine(t)
	for _, id := range []string{"bun@1.5.0", "mailpit@1.35.1", "adminer@6.3.4", "meilisearch@1.60.2"} {
		found := false
		for _, p := range e.packages() {
			if p.ID() == id && strings.HasPrefix(p.URL, "https://") && regexp.MustCompile("^[0-9a-f]{64}$").MatchString(p.SHA) {
				found = true
			}
		}
		if !found {
			t.Fatal(id)
		}
		if os.Getenv("DEVSTACK_TEST_DOWNLOADS") == "1" {
			if err := e.install(id); err != nil {
				t.Error(id, err)
			}
		}
	}
}
func TestCacheSafety(t *testing.T) {
	e := engine(t)
	p := e.packages()[0]
	unknown := e.path("packages", "other.zip")
	for _, path := range []string{unknown, e.path("packages", p.cacheName())} {
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run(t, e, "clean-cache")
	if !exists(unknown) || !exists(e.path("packages", p.cacheName())) {
		t.Fatal("unrelated files removed")
	}
	m := downloadMeter{engine: e, id: "test", total: 10}
	m.Write([]byte("12345"))
	if !strings.Contains(e.Do([]string{"progress"}).Text, "50%") {
		t.Fatal("missing progress")
	}
}
