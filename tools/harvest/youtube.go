// Copyright (c) 2026 The Decred developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// errBotCheck is YouTube asking to sign in to prove the requests are not a
// bot. The harvest stops its YouTube part there: it never signs in or works
// around the check, and it never writes a list it could not read in full.
var errBotCheck = errors.New("YouTube asks to sign in to confirm this is not a bot; stopped (no sign-in, no workaround)")

// errNotPublic marks an upload that is not a public release (yet): a stream
// that is live now or still to come, a members-only or private video.
var errNotPublic = errors.New("not a public release")

// knownVideos are the uploads the data files already list, by id. The walk
// takes them from there instead of asking YouTube again, so a backfill that
// was stopped (by a bot check, say) resumes with only the requests it still
// needs.
var knownVideos = map[string]Video{}

// loadKnownVideos fills knownVideos from the data files in dir.
func loadKnownVideos(dir string) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m struct {
			Videos []Video `json:"videos"`
		}
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		for _, v := range m.Videos {
			knownVideos[v.ID] = v
		}
	}
}

// ytPause is the least wait between two uploads. When an upload is
// transcribed, the transcription spaces the requests by minutes anyway.
var ytPause = 8 * time.Second

// ytThrottle keeps each yt-dlp call slow: a pause between its own requests
// and the audio at about the speed of playback.
var ytThrottle = []string{"--sleep-requests", "1", "--limit-rate", "2M"}

// voxtypeConfig pins the transcription model, so the result does not
// depend on the dictation settings of whoever runs the harvest.
const voxtypeConfig = "tools/harvest/voxtype.toml"

// ytdlp runs yt-dlp with its own User-Agent, without the user's yt-dlp
// config and throttled, and returns its output lines.
func ytdlp(args ...string) ([]string, error) {
	all := append(append([]string{"--ignore-config", "--no-warnings"}, ytThrottle...), args...)
	cmd := exec.Command("yt-dlp", all...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		e := stderr.String()
		switch {
		case strings.Contains(e, "not a bot") || strings.Contains(e, "Sign in to confirm"):
			return nil, errBotCheck
		case strings.Contains(e, "live event will begin"), strings.Contains(e, "Premieres in"),
			strings.Contains(e, "members-only"), strings.Contains(e, "channel's members"),
			strings.Contains(e, "Private video"), strings.Contains(e, "video is private"):
			return nil, fmt.Errorf("%w: %s", errNotPublic, lastLine(e))
		}
		return nil, fmt.Errorf("yt-dlp %s: %v: %s", strings.Join(args, " "), err, lastLine(e))
	}
	var lines []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

// The feed's date of an upload can differ from its date here (a stream is
// dated by when it streamed; the feed by when the recording came out), so
// the feed entries from feedBefore before to feedAfter after the range are
// candidates, and their own details decide.
const (
	feedBefore = 30 * 24 * time.Hour
	feedAfter  = 3 * 24 * time.Hour
)

// loadVideos lists the uploads of the channels published in [start, end).
//
// When the channel's public feed (its 15 latest uploads) reaches back past
// the range, as it does for a monthly run, the feed picks the candidates:
// only their details are read, and only the uploads that turn out to be in
// the range have their audio fetched and transcribed.
//
// Otherwise (a backfill of older months) it walks the uploads playlist
// newest first, one yt-dlp call per upload that reads it and, with dir set
// and no transcript there yet, fetches its audio as well, until three
// uploads in a row are older than start. Uploads newer than the range are
// transcribed too (their transcripts serve the next issue); once an upload
// older than start is seen, no more audio is fetched.
//
// Each transcript is made right away, before the next upload, so the
// requests are spaced by the transcription itself, and kept as it is made,
// so a run that stops can be started again. Shorts are never transcribed.
//
// During the walk, progress (when set) gets the uploads found so far and
// the date of the upload just read: every upload dated after that has been
// read and transcribed. It is no longer called once an upload could not be
// read.
//
// unread lists the uploads that could not be read (the list is incomplete);
// failed the transcripts that could not be made. A bot check ends it with
// an error.
func loadVideos(channels []string, start, end time.Time, dir string, progress func(sofar []Video, d time.Time)) (videos []Video, unread, failed []string, err error) {
	videos = []Video{}
	// handle sorts a yt-dlp error: stop on a bot check, skip what is not a
	// public release, note the rest.
	handle := func(id string, err error) (stop error, skip bool) {
		switch {
		case err == nil:
			return nil, false
		case errors.Is(err, errBotCheck):
			return err, true
		case errors.Is(err, errNotPublic):
			log.Printf("video %s skipped: %v", id, err)
		default:
			log.Printf("video %s: %v", id, err)
			unread = append(unread, "video "+id+": "+err.Error())
		}
		return nil, true
	}
	in := func(v Video) bool {
		d, _ := time.Parse(time.DateOnly, v.Date)
		return !d.Before(start) && d.Before(end)
	}
	for _, ch := range channels {
		if !strings.HasPrefix(ch, "UC") || len(ch) < 10 {
			return nil, nil, nil, fmt.Errorf("youtube %q: want a channel id (UC...)", ch)
		}
		if cands, ok := fromFeed(ch, start, end); ok {
			log.Printf("%s: %d candidates in the feed", ch, len(cands))
			for _, c := range cands {
				lines, err := ytdlp("-j", "--skip-download", "https://www.youtube.com/watch?v="+c.id)
				time.Sleep(ytPause)
				if err == nil {
					var v Video
					if v, err = parseUpload(lines, c.short); err == nil && in(v) {
						videos = append(videos, v)
						if f, err := transcript(v, dir); err != nil {
							return nil, nil, nil, err
						} else if f != "" {
							failed = append(failed, f)
						}
					}
				}
				if stop, _ := handle(c.id, err); stop != nil {
					return nil, nil, nil, stop
				}
			}
			continue
		}
		shorts := map[string]bool{}
		ids, err := ytdlp("--flat-playlist", "--print", "id", "https://www.youtube.com/channel/"+ch+"/shorts")
		if err != nil {
			return nil, nil, nil, err
		}
		for _, id := range ids {
			shorts[id] = true
		}
		ids, err = ytdlp("--flat-playlist", "--print", "id", "https://www.youtube.com/playlist?list=UU"+ch[2:])
		if err != nil {
			return nil, nil, nil, err
		}
		older := 0
	walk:
		for _, id := range ids {
			if k, ok := knownVideos[id]; ok {
				d, _ := time.Parse(time.DateOnly, k.Date)
				switch {
				case !d.Before(end):
					continue
				case d.Before(start):
					if older++; older == 3 {
						break walk
					}
					continue
				default:
					_, err := os.Stat(filepath.Join(dir, id+".txt"))
					if dir == "" || k.Kind == "short" || err == nil {
						videos = append(videos, k)
						older = 0
						if progress != nil && len(unread) == 0 {
							progress(videos, d)
						}
						continue
					}
				}
			}
			v, f, err := walkUpload(id, shorts[id], start, dir, older == 0)
			time.Sleep(ytPause)
			if stop, skip := handle(id, err); stop != nil {
				return nil, nil, nil, stop
			} else if skip {
				continue
			}
			if f != "" {
				failed = append(failed, f)
			}
			d, _ := time.Parse(time.DateOnly, v.Date)
			if in(v) {
				videos = append(videos, v)
			}
			if progress != nil && len(unread) == 0 {
				progress(videos, d)
			}
			if d.Before(start) {
				if older++; older == 3 {
					break
				}
				continue
			}
			older = 0
		}
	}
	sort.Slice(videos, func(i, j int) bool {
		if videos[i].Date != videos[j].Date {
			return videos[i].Date < videos[j].Date
		}
		return videos[i].ID < videos[j].ID
	})
	return videos, unread, failed, nil
}

// feedURL is the channel feed, without the channel id.
var feedURL = "https://www.youtube.com/feeds/videos.xml?channel_id="

type candidate struct {
	id    string
	short bool
}

// fromFeed returns the channel's feed entries from feedBefore before start
// to feedAfter after end, and ok when the feed reaches back past them, so
// that no upload of the range can be missing from it.
func fromFeed(ch string, start, end time.Time) (cands []candidate, ok bool) {
	resp, err := client.Get(feedURL + ch)
	if err != nil {
		log.Printf("%s feed: %v", ch, err)
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("%s feed: %s", ch, resp.Status)
		return nil, false
	}
	var f struct {
		Entries []struct {
			ID        string `xml:"http://www.youtube.com/xml/schemas/2015 videoId"`
			Published string `xml:"published"`
			Link      struct {
				Href string `xml:"href,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&f); err != nil {
		log.Printf("%s feed: %v", ch, err)
		return nil, false
	}
	from, to := start.Add(-feedBefore), end.Add(feedAfter)
	reaches := false
	for _, e := range f.Entries {
		t, err := time.Parse(time.RFC3339, e.Published)
		if err != nil || e.ID == "" {
			log.Printf("%s feed: an entry without id or date", ch)
			return nil, false
		}
		if t.Before(from) {
			reaches = true
			continue
		}
		if t.Before(to) {
			cands = append(cands, candidate{e.ID, strings.Contains(e.Link.Href, "/shorts/")})
		}
	}
	return cands, reaches
}

// transcript fetches the audio of v and transcribes it into dir, unless dir
// is empty, v is a Short or its transcript exists. It returns a note when
// the transcript could not be made, and an error on a bot check.
func transcript(v Video, dir string) (failed string, err error) {
	path := filepath.Join(dir, v.ID+".txt")
	if dir == "" || v.Kind == "short" {
		return "", nil
	}
	if _, err := os.Stat(path); err == nil {
		return "", nil
	}
	tmp, err := os.MkdirTemp("", "harvest-audio-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	_, err = ytdlp("-q", "--no-progress", "-f", "bestaudio", "-o", filepath.Join(tmp, "audio.%(ext)s"), v.URL)
	time.Sleep(ytPause)
	if errors.Is(err, errBotCheck) {
		return "", err
	}
	if err == nil {
		err = transcribeLogged(v, tmp, path)
	}
	if err != nil {
		log.Printf("transcript %s: %v", v.ID, err)
		return "transcript " + v.ID + ": " + err.Error(), nil
	}
	return "", nil
}

// walkUpload reads one upload of the playlist walk and, with dir set, fetch
// true and no transcript there yet, fetches its audio in the same call and
// transcribes it (unless it turns out older than start). failed is a note
// when the transcript could not be made.
func walkUpload(id string, short bool, start time.Time, dir string, fetch bool) (v Video, failed string, err error) {
	url := "https://www.youtube.com/watch?v=" + id
	path := filepath.Join(dir, id+".txt")
	fetch = fetch && dir != "" && !short
	if fetch {
		if _, err := os.Stat(path); err == nil {
			fetch = false
		}
	}
	args := []string{"-j", "--skip-download", url}
	var tmp string
	if fetch {
		if tmp, err = os.MkdirTemp("", "harvest-audio-"); err != nil {
			return Video{}, "", err
		}
		defer os.RemoveAll(tmp)
		args = []string{"-j", "--no-simulate", "--no-progress", "-f", "bestaudio", "-o", filepath.Join(tmp, "audio.%(ext)s"), url}
	}
	lines, err := ytdlp(args...)
	if err != nil && fetch && !errors.Is(err, errBotCheck) && !errors.Is(err, errNotPublic) {
		// The audio failed (YouTube answers a download with 403 now and
		// then): read the details alone, so the list stays complete, and
		// try the audio once more on its own.
		log.Printf("video %s: %v; reading its details alone", id, err)
		time.Sleep(ytPause)
		if lines, err = ytdlp("-j", "--skip-download", url); err != nil {
			return Video{}, "", err
		}
		if v, err = parseUpload(lines, short); err != nil {
			return Video{}, "", err
		}
		if d, _ := time.Parse(time.DateOnly, v.Date); d.Before(start) {
			return v, "", nil
		}
		os.RemoveAll(tmp)
		os.MkdirAll(tmp, 0o700)
		time.Sleep(ytPause)
		if _, err := ytdlp("-q", "--no-progress", "-f", "bestaudio", "-o", filepath.Join(tmp, "audio.%(ext)s"), url); err != nil {
			if errors.Is(err, errBotCheck) {
				return Video{}, "", err
			}
			log.Printf("transcript %s: %v", id, err)
			return v, "transcript " + id + ": " + err.Error(), nil
		}
	} else if err != nil {
		return Video{}, "", err
	} else if v, err = parseUpload(lines, short); err != nil {
		return Video{}, "", err
	}
	if d, _ := time.Parse(time.DateOnly, v.Date); !fetch || d.Before(start) {
		return v, "", nil
	}
	if err := transcribeLogged(v, tmp, path); err != nil {
		log.Printf("transcript %s: %v", v.ID, err)
		return v, "transcript " + v.ID + ": " + err.Error(), nil
	}
	return v, "", nil
}

func transcribeLogged(v Video, tmp, path string) error {
	log.Printf("transcribing %s (%s, %d min)", v.ID, v.Date, (v.Seconds+30)/60)
	began := time.Now()
	if err := transcribeAudio(tmp, path); err != nil {
		return err
	}
	log.Printf("transcribed %s in %s", v.ID, time.Since(began).Round(time.Second))
	return nil
}

type ytInfo struct {
	ID               string  `json:"id"`
	Title            string  `json:"title"`
	Channel          string  `json:"channel"`
	Description      string  `json:"description"`
	Duration         float64 `json:"duration"`
	Timestamp        int64   `json:"timestamp"`
	ReleaseTimestamp int64   `json:"release_timestamp"`
	UploadDate       string  `json:"upload_date"`
	LiveStatus       string  `json:"live_status"`
}

// parseUpload turns yt-dlp's JSON line about an upload into a Video.
func parseUpload(lines []string, short bool) (Video, error) {
	if len(lines) == 0 {
		return Video{}, errors.New("no details")
	}
	var in ytInfo
	if err := json.Unmarshal([]byte(lines[0]), &in); err != nil {
		return Video{}, err
	}
	if in.LiveStatus == "is_live" || in.LiveStatus == "is_upcoming" {
		return Video{}, fmt.Errorf("%w: %s", errNotPublic, in.LiveStatus)
	}
	kind, ts := "video", in.Timestamp
	if in.LiveStatus == "was_live" || in.LiveStatus == "post_live" {
		kind = "live"
		if in.ReleaseTimestamp > 0 {
			ts = in.ReleaseTimestamp
		}
	}
	if short {
		kind = "short"
	}
	var date string
	if ts > 0 {
		date = time.Unix(ts, 0).UTC().Format(time.DateOnly)
	} else if t, err := time.Parse("20060102", in.UploadDate); err == nil {
		date = t.Format(time.DateOnly)
	} else {
		return Video{}, errors.New("no date")
	}
	return Video{
		Channel:     in.Channel,
		ID:          in.ID,
		Title:       in.Title,
		Date:        date,
		Seconds:     int(math.Round(in.Duration)),
		Kind:        kind,
		Description: excerpt(in.Description, 3000),
		URL:         "https://www.youtube.com/watch?v=" + in.ID,
	}, nil
}

// videosIn returns the uploads published in [m, next), oldest first.
func videosIn(all []Video, m, next time.Time) []Video {
	out := []Video{}
	for _, v := range all {
		if d, _ := time.Parse(time.DateOnly, v.Date); !d.Before(m) && d.Before(next) {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// transcribeAudio makes the audio file in tmp 16 kHz mono and writes its
// transcript to path.
func transcribeAudio(tmp, path string) error {
	got, _ := filepath.Glob(filepath.Join(tmp, "audio.*"))
	if len(got) != 1 {
		return fmt.Errorf("the audio download left %d files", len(got))
	}
	wav := filepath.Join(tmp, "speech.wav")
	if b, err := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-i", got[0], "-ar", "16000", "-ac", "1", wav).CombinedOutput(); err != nil {
		return fmt.Errorf("ffmpeg: %v: %s", err, lastLine(string(b)))
	}
	cmd := exec.Command("voxtype", "-c", voxtypeConfig, "transcribe", wav)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	b, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("voxtype: %v: %s", err, lastLine(stderr.String()))
	}
	// voxtype prints a few lines about the file, a blank line, the text.
	text := string(b)
	if i := strings.Index(text, "\n\n"); i >= 0 {
		text = text[i+2:]
	}
	if text = strings.TrimSpace(text); text == "" {
		return errors.New("empty transcript")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(text+"\n"), 0o644)
}

// spliceVideos sets the "videos" list of an existing data file and leaves
// every other byte of it as it is: files harvested before videos were
// collected keep their figures (a new harvest would change them).
func spliceVideos(path string, videos []Video) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("%s: not a JSON object", path)
	}
	type field struct {
		key string
		raw json.RawMessage
	}
	var fields []field
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		fields = append(fields, field{t.(string), raw})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("  ", "  ")
	if videos == nil {
		videos = []Video{}
	}
	if err := enc.Encode(videos); err != nil {
		return err
	}
	list := json.RawMessage(bytes.TrimRight(buf.Bytes(), "\n"))
	set := false
	for i := range fields {
		if fields[i].key == "videos" {
			fields[i].raw, set = list, true
		}
	}
	if !set {
		// Where a new harvest puts it: before the contributors.
		at := len(fields)
		for i, f := range fields {
			if f.key == "contributors" {
				at = i
				break
			}
		}
		fields = append(fields[:at], append([]field{{"videos", list}}, fields[at:]...)...)
	}
	var out bytes.Buffer
	out.WriteString("{\n")
	for i, f := range fields {
		k, _ := json.Marshal(f.key)
		fmt.Fprintf(&out, "  %s: %s", k, f.raw)
		if i < len(fields)-1 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
	}
	out.WriteString("}\n")
	return os.WriteFile(path, out.Bytes(), 0o644)
}
