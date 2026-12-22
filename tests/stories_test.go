package tests

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func TestEventStoryOnlyOnDetails(t *testing.T) {
	base := bootArticleService(t, func(db *sql.DB) error {
		_, err := db.Exec("CREATE TABLE event_bodies(event_id INTEGER PRIMARY KEY REFERENCES events(id),body_markdown TEXT NOT NULL); INSERT INTO event_bodies VALUES(2,'Full story')")
		return err
	})
	for _, path := range []string{"/api/events/2?lang=en", "/api/events/url/2008-11-01/bitcoin-whitepaper-published/?lang=en"} {
		var r struct{ Data map[string]any }
		if code := getFrom(t, base, path, &r); code != 200 || r.Data["body_markdown"] != "Full story" || r.Data["description"] != "Satoshi Nakamoto publishes the bitcoin whitepaper." {
			t.Errorf("%s: %d %#v", path, code, r.Data)
		}
	}
	for _, path := range []string{"/api/events/3?lang=en", "/api/events?lang=en", "/api/search?lang=en&q=bitcoin", "/public/v1/events?lang=en", "/public/v2/events?lang=en"} {
		var raw json.RawMessage
		if code := getFrom(t, base, path, &raw); code != 200 || strings.Contains(string(raw), "body_markdown") || strings.Contains(string(raw), "Full story") {
			t.Errorf("unexpected story or status %d on %s", code, path)
		}
	}
}

func TestInvalidStoryIsNotMissing(t *testing.T) {
	base := bootArticleService(t, func(db *sql.DB) error {
		_, err := db.Exec("CREATE TABLE event_bodies(event_id INTEGER PRIMARY KEY,body_markdown TEXT); INSERT INTO event_bodies VALUES(2,'   ')")
		return err
	})
	if code := getFrom(t, base, "/api/events/2?lang=en", nil); code != 500 {
		t.Errorf("bad body returned %d", code)
	}
}
