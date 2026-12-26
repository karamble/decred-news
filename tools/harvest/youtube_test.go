// Copyright (c) 2026 The Decred developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// An older data file keeps every byte; the list goes before the
// contributors, and a second splice replaces it.
func TestSpliceVideosKeepsTheRest(t *testing.T) {
	now := time.Now().UTC()
	path := filepath.Join(t.TempDir(), "month.json")
	orig := []byte(`{
  "month": "` + now.Format("2006-01") + `",
  "chain": {
    "supplyEndDcr": 16945081.50379713,
    "feesDcr": 78.97
  },
  "commits": [
    {
      "repo": "someone/thing",
      "byAuthor": null
    }
  ],
  "contributors": [],
  "notes": [
    "a < b & c"
  ]
}
`)
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	v := Video{Channel: "Decred", ID: "abc", Title: "Keys & <locks>", Date: now.Format(time.DateOnly), Seconds: 61, Kind: "live", URL: "https://www.youtube.com/watch?v=abc"}
	if err := spliceVideos(path, []Video{v}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	var m struct {
		Videos []Video `json:"videos"`
	}
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatalf("not JSON after the splice: %v\n%s", err, got)
	}
	if len(m.Videos) != 1 || m.Videos[0] != v {
		t.Fatalf("videos %+v, want %+v", m.Videos, v)
	}
	vi, ci := bytes.Index(got, []byte(`"videos"`)), bytes.Index(got, []byte(`"contributors"`))
	if vi < 0 || vi > ci {
		t.Fatalf("videos not before contributors:\n%s", got)
	}
	if !bytes.Contains(got, []byte("Keys & <locks>")) {
		t.Fatalf("title escaped:\n%s", got)
	}
	if err := spliceVideos(path, nil); err != nil {
		t.Fatal(err)
	}
	got, _ = os.ReadFile(path)
	if want := bytes.Replace(orig, []byte(`  "contributors"`), []byte("  \"videos\": [],\n  \"contributors\""), 1); !bytes.Equal(got, want) {
		t.Fatalf("second splice:\n%s\nwant:\n%s", got, want)
	}
}

// The real data files stay byte for byte the same apart from the new list.
func TestSpliceVideosOnTheDataFiles(t *testing.T) {
	files, _ := filepath.Glob("../../data/*.json")
	if len(files) == 0 {
		t.Skip("no data files")
	}
	for _, f := range files {
		orig, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), filepath.Base(f))
		if err := os.WriteFile(path, orig, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := spliceVideos(path, nil); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		got, _ := os.ReadFile(path)
		if bytes.Contains(orig, []byte(`  "videos": `)) {
			var a, b any
			if json.Unmarshal(orig, &a) != nil || json.Unmarshal(got, &b) != nil {
				t.Fatalf("%s: not JSON", f)
			}
			continue
		}
		if want := bytes.Replace(orig, []byte(`  "contributors"`), []byte("  \"videos\": [],\n  \"contributors\""), 1); !bytes.Equal(got, want) {
			t.Errorf("%s changed beyond the videos list", f)
		}
	}
}

// A past live stream is dated by when it streamed, a Short is marked, and
// a stream still to come is not a release.
func TestParseUpload(t *testing.T) {
	now := time.Now().UTC()
	streamed := now.Add(-50 * time.Hour)
	published := now.Add(-2 * time.Hour)
	line := func(fields map[string]any) []string {
		b, _ := json.Marshal(fields)
		return []string{string(b)}
	}
	v, err := parseUpload(line(map[string]any{
		"id": "abc", "title": "Talk", "channel": "Decred", "duration": 4359.4,
		"timestamp": published.Unix(), "release_timestamp": streamed.Unix(), "live_status": "was_live",
	}), false)
	if err != nil {
		t.Fatal(err)
	}
	if v.Kind != "live" || v.Date != streamed.Format(time.DateOnly) || v.Seconds != 4359 || v.URL != "https://www.youtube.com/watch?v=abc" {
		t.Fatalf("live stream read as %+v", v)
	}
	v, err = parseUpload(line(map[string]any{"id": "s", "title": "Short", "timestamp": published.Unix(), "live_status": "not_live"}), true)
	if err != nil || v.Kind != "short" || v.Date != published.Format(time.DateOnly) {
		t.Fatalf("short read as %+v, %v", v, err)
	}
	v, err = parseUpload(line(map[string]any{"id": "u", "upload_date": published.Format("20060102"), "live_status": "is_upcoming"}), false)
	if !errors.Is(err, errNotPublic) {
		t.Fatalf("upcoming stream: %+v, %v", v, err)
	}
}

// The feed picks the entries around the month, marks Shorts, and is only
// used when it reaches back past them.
func TestFromFeed(t *testing.T) {
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	end := start.AddDate(0, 1, 0)
	entry := func(id string, at time.Time, short bool) string {
		link := "https://www.youtube.com/watch?v=" + id
		if short {
			link = "https://www.youtube.com/shorts/" + id
		}
		return `<entry><yt:videoId>` + id + `</yt:videoId><link rel="alternate" href="` + link + `"/><published>` + at.Format(time.RFC3339) + `</published></entry>`
	}
	feed := func(entries ...string) string {
		return `<?xml version="1.0" encoding="UTF-8"?><feed xmlns:yt="http://www.youtube.com/xml/schemas/2015" xmlns="http://www.w3.org/2005/Atom">` + strings.Join(entries, "") + `</feed>`
	}
	var body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, body)
	}))
	defer srv.Close()
	old := feedURL
	feedURL = srv.URL + "/?channel_id="
	defer func() { feedURL = old }()

	body = feed(
		entry("next", end.Add(5*24*time.Hour), false),     // after the window
		entry("late", end.Add(20*time.Hour), false),       // a stream that came out the next day
		entry("mid", start.Add(10*24*time.Hour), false),   // in the month
		entry("short", start.Add(12*24*time.Hour), true),  // a Short in the month
		entry("early", start.Add(-5*24*time.Hour), false), // a stream scheduled before
		entry("old", start.Add(-40*24*time.Hour), false),  // the feed reaches back past the window
	)
	cands, ok := fromFeed("UCtest", start, end)
	if !ok {
		t.Fatal("feed reaching back past the window not used")
	}
	want := []candidate{{"late", false}, {"mid", false}, {"short", true}, {"early", false}}
	if len(cands) != len(want) {
		t.Fatalf("candidates %v, want %v", cands, want)
	}
	for i := range want {
		if cands[i] != want[i] {
			t.Fatalf("candidates %v, want %v", cands, want)
		}
	}

	body = feed(entry("mid", start.Add(10*24*time.Hour), false), entry("early", start.Add(-5*24*time.Hour), false))
	if _, ok := fromFeed("UCtest", start, end); ok {
		t.Fatal("a feed that does not reach back past the window was used")
	}
}
