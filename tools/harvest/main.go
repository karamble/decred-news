// Copyright (c) 2026 The Decred developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

// harvest collects the public record of a range of months into
// data/YYYYMM.json, the facts a Decred Journal issue is written from:
// merged pull requests, commits, releases and new repositories on GitHub
// (sources.json), chain figures, treasury spends, Politeia votes and
// consensus agendas (the dcrdata-rs API at data.dcr.pw), and the uploads
// of the followed YouTube channels.
//
//	go run ./tools/harvest -from 2024-01 -to 2024-12
//
// GitHub is read through the gh command (its own login and User-Agent);
// data.dcr.pw with the HTTP library's default User-Agent; YouTube through
// yt-dlp (its own User-Agent).
//
// Each upload of the range but a Short is transcribed into
// transcripts/<id>.txt: yt-dlp fetches the audio (throttled), ffmpeg makes
// it 16 kHz mono, voxtype (whisper, the model pinned in
// tools/harvest/voxtype.toml) writes the text, and the audio is deleted,
// before the next upload is read. A monthly run takes the month's uploads
// from the channel's public feed and downloads only those; a backfill of
// older months walks the whole upload list (see loadVideos). If YouTube asks to sign in to prove the
// requests are not a bot, the YouTube part stops: no sign-in, no
// workaround. Transcripts are kept out of the repository; they are
// read to write the issue's gist of each video, never published.
//
// -videos-only adds the uploads, and their transcripts, to data files that
// exist already and changes nothing else in them.
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const api = "https://data.dcr.pw/api/v1"

var client = &http.Client{Timeout: 60 * time.Second}

type sources struct {
	Orgs     []string `json:"orgs"`
	Repos    []string `json:"repos"`
	Personal []string `json:"personal"`
	YouTube  []string `json:"youtube"` // channel ids (UC...)
}

// Month is one data file.
type Month struct {
	Month       string       `json:"month"` // 2024-01
	From        string       `json:"from"`
	To          string       `json:"to"`
	HarvestedAt string       `json:"harvestedAt"`
	Chain       Chain        `json:"chain"`
	Treasury    []TreasuryTx `json:"treasury"`
	Proposals   []Proposal   `json:"proposals"`
	Agendas     []Agenda     `json:"agendas"`
	PRs         []PR         `json:"pullRequests"`
	Commits     []RepoCommit `json:"commits"`
	Releases    []Release    `json:"releases"`
	NewRepos    []Repo       `json:"newRepos"`
	Videos      []Video      `json:"videos"`
	People      []Person     `json:"contributors"`
	Notes       []string     `json:"notes,omitempty"`
}

// Chain is the month's network figures from the daily chart series.
type Chain struct {
	HeightStart         int64   `json:"heightStart"`
	HeightEnd           int64   `json:"heightEnd"`
	Blocks              int64   `json:"blocks"`
	Transactions        int64   `json:"transactions"`
	TicketsBought       int64   `json:"ticketsBought"`
	Votes               int64   `json:"votes"`
	Revocations         int64   `json:"revocations"`
	IssuedDCR           float64 `json:"issuedDcr"`
	SupplyEndDCR        float64 `json:"supplyEndDcr"`
	FeesDCR             float64 `json:"feesDcr"`
	TicketPriceStartDCR float64 `json:"ticketPriceStartDcr"`
	TicketPriceEndDCR   float64 `json:"ticketPriceEndDcr"`
	TicketPriceMinDCR   float64 `json:"ticketPriceMinDcr"`
	TicketPriceMaxDCR   float64 `json:"ticketPriceMaxDcr"`
	PoolStart           int64   `json:"ticketPoolStart"`
	PoolEnd             int64   `json:"ticketPoolEnd"`
	DifficultyChangePct float64 `json:"difficultyChangePct"`
	AvgPriceUSD         float64 `json:"avgPriceUsd,omitempty"` // the month's average DCR/USDT price, complete months only
}

type TreasuryTx struct {
	Kind      string  `json:"kind"`
	Height    int64   `json:"height"`
	Date      string  `json:"date"`
	AmountDCR float64 `json:"amountDcr"`
	TxID      string  `json:"txid"`
	URL       string  `json:"url"`
}

type Proposal struct {
	Token       string  `json:"token"`
	Name        string  `json:"name"`
	Author      string  `json:"author"`
	Domain      string  `json:"domain,omitempty"`
	AmountUSD   float64 `json:"amountUsd,omitempty"`
	Event       string  `json:"event"` // published, vote started, vote ended
	Outcome     string  `json:"outcome,omitempty"`
	Yes         int64   `json:"yes,omitempty"`
	No          int64   `json:"no,omitempty"`
	ApprovalPct float64 `json:"approvalPct,omitempty"`
	TurnoutPct  float64 `json:"turnoutPct,omitempty"`
	QuorumMet   bool    `json:"quorumMet,omitempty"`
	Date        string  `json:"date"`
	URL         string  `json:"url"`
	Summary     string  `json:"summary,omitempty"` // the start of the proposal text
}

type Agenda struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Event       string `json:"event"`
	Status      string `json:"status"`
	Date        string `json:"date"`
}

type PR struct {
	Repo     string   `json:"repo"`
	Number   int      `json:"number"`
	Title    string   `json:"title"`
	Author   string   `json:"author"`
	MergedAt string   `json:"mergedAt"`
	Labels   []string `json:"labels,omitempty"`
	Body     string   `json:"body,omitempty"`
	URL      string   `json:"url"`
}

type RepoCommit struct {
	Repo     string         `json:"repo"`
	Count    int            `json:"count"`
	Authors  []string       `json:"authors"`
	ByAuthor map[string]int `json:"byAuthor"`
	Shown    []Commit       `json:"shown"` // the newest, up to 40
}

type Commit struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	URL     string `json:"url"`
}

type Release struct {
	Repo        string `json:"repo"`
	Tag         string `json:"tag"`
	Name        string `json:"name"`
	Prerelease  bool   `json:"prerelease"`
	PublishedAt string `json:"publishedAt"`
	Body        string `json:"body,omitempty"`
	URL         string `json:"url"`
}

type Repo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	CreatedAt   string `json:"createdAt"`
	URL         string `json:"url"`
}

// Video is one upload of a followed YouTube channel: a video, a Short or a
// past live stream.
type Video struct {
	Channel     string `json:"channel"`
	ID          string `json:"id"`
	Title       string `json:"title"`
	Date        string `json:"date"` // YYYY-MM-DD, UTC: published, or streamed for a live stream
	Seconds     int    `json:"seconds"`
	Kind        string `json:"kind"` // video, short or live
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
}

// Person is one contributor of the month. Core is true when they have
// merged work or commits in a repository of a followed org (decred): the
// issue thanks the core contributors first, then the community and
// ecosystem ones.
type Person struct {
	Login   string `json:"login"`
	PRs     int    `json:"pullRequests"`
	Commits int    `json:"commits"`
	Core    bool   `json:"core"`
}

func main() {
	from := flag.String("from", "", "first month, YYYY-MM")
	to := flag.String("to", "", "last month, YYYY-MM (default: from)")
	out := flag.String("out", "data", "output directory")
	videosOnly := flag.Bool("videos-only", false, "only add the YouTube uploads (and their transcripts) to existing data files")
	retryTranscripts := flag.Bool("retry-transcripts", false, "only fetch the missing transcripts of the uploads in the data files")
	doTranscribe := flag.Bool("transcribe", true, "download the audio of each upload but Shorts and transcribe it")
	transcripts := flag.String("transcripts", "transcripts", "directory of the transcripts (kept out of git)")
	flag.DurationVar(&ytPause, "yt-pause", ytPause, "least wait between two YouTube uploads")
	flag.Parse()
	if *to == "" {
		*to = *from
	}
	start, err := time.Parse("2006-01", *from)
	if err != nil {
		log.Fatalf("-from: %v", err)
	}
	end, err := time.Parse("2006-01", *to)
	if err != nil || end.Before(start) {
		log.Fatalf("-to must be a month not before -from")
	}
	var src sources
	b, err := os.ReadFile("sources.json")
	if err != nil {
		log.Fatal(err)
	}
	if err := json.Unmarshal(b, &src); err != nil {
		log.Fatal(err)
	}
	rangeEnd := end.AddDate(0, 1, 0)

	if *retryTranscripts {
		missing := 0
		for m := start; !m.After(end); m = m.AddDate(0, 1, 0) {
			var mo struct {
				Videos []Video `json:"videos"`
			}
			b, err := os.ReadFile(filepath.Join(*out, m.Format("200601")+".json"))
			if err != nil {
				log.Fatal(err)
			}
			if err := json.Unmarshal(b, &mo); err != nil {
				log.Fatal(err)
			}
			for _, v := range mo.Videos {
				f, err := transcript(v, *transcripts)
				if err != nil {
					log.Fatalf("%s: %v", v.ID, err)
				}
				if f != "" {
					log.Print(f)
					missing++
				}
			}
		}
		log.Printf("transcripts still missing: %d", missing)
		return
	}

	log.Printf("uploads of %d YouTube channels", len(src.YouTube))
	dir := *transcripts
	if !*doTranscribe {
		dir = ""
	}
	// -videos-only writes each month's list as soon as the walk is past it
	// (a margin of three days for streams dated before they came out), so
	// the months come in one by one, newest first.
	spliced := map[string]bool{}
	splice := func(sofar []Video, upTo time.Time) {
		for m := start; !m.After(end); m = m.AddDate(0, 1, 0) {
			key := m.Format("200601")
			if spliced[key] || !m.After(upTo) {
				continue
			}
			vs := videosIn(sofar, m, m.AddDate(0, 1, 0))
			if err := spliceVideos(filepath.Join(*out, key+".json"), vs); err != nil {
				log.Fatal(err)
			}
			spliced[key] = true
			log.Printf("%s: %d videos", m.Format("2006-01"), len(vs))
		}
	}
	var progress func([]Video, time.Time)
	if *videosOnly {
		progress = func(sofar []Video, d time.Time) { splice(sofar, d.Add(3*24*time.Hour)) }
	}
	loadKnownVideos(*out)
	videos, unread, failed, err := loadVideos(src.YouTube, start, rangeEnd, dir, progress)
	videoNotes := append(append([]string{}, unread...), failed...)
	if err != nil {
		if *videosOnly {
			log.Fatalf("videos: %v", err)
		}
		log.Printf("videos: %v", err)
		videoNotes = append(videoNotes, "videos: "+err.Error())
	}
	if *videosOnly {
		for _, n := range videoNotes {
			log.Print(n)
		}
		if len(unread) > 0 {
			log.Fatal("some uploads could not be read; the months not written yet are left as they are")
		}
		splice(videos, start.Add(-time.Nanosecond))
		return
	}

	log.Print("chain series")
	days, err := loadDays()
	if err != nil {
		log.Fatalf("charts: %v", err)
	}
	log.Print("treasury, agendas, proposals")
	treasury, err := loadTreasury(days)
	if err != nil {
		log.Fatalf("treasury: %v", err)
	}
	agendas, err := loadAgendas(days)
	if err != nil {
		log.Fatalf("agendas: %v", err)
	}
	props, err := loadProposals(days, start, rangeEnd)
	if err != nil {
		log.Fatalf("proposals: %v", err)
	}
	log.Print("repositories")
	repos, created, err := loadRepos(src)
	if err != nil {
		log.Fatalf("repos: %v", err)
	}
	log.Printf("releases of %d repositories", len(repos))
	releases := loadReleases(repos, start, rangeEnd)
	log.Printf("commits of %d personal repositories", len(src.Personal))
	commits := loadCommits(src.Personal, start, rangeEnd)

	if err := os.MkdirAll(*out, 0o755); err != nil {
		log.Fatal(err)
	}
	for m := start; !m.After(end); m = m.AddDate(0, 1, 0) {
		next := m.AddDate(0, 1, 0)
		mo := Month{
			Month: m.Format("2006-01"), From: m.Format(time.DateOnly), To: next.AddDate(0, 0, -1).Format(time.DateOnly),
			HarvestedAt: time.Now().UTC().Format(time.RFC3339),
			Chain:       chainFor(days, m, next),
			Treasury:    []TreasuryTx{}, Proposals: []Proposal{}, Agendas: []Agenda{}, PRs: []PR{},
			Commits: []RepoCommit{}, Releases: []Release{}, NewRepos: []Repo{}, Videos: []Video{}, People: []Person{},
		}
		if p, err := monthPrice(m); err != nil {
			mo.Notes = append(mo.Notes, "average price: "+err.Error())
		} else {
			mo.Chain.AvgPriceUSD = p
		}
		in := func(t time.Time) bool { return !t.Before(m) && t.Before(next) }
		for _, t := range treasury {
			if d, _ := time.Parse(time.DateOnly, t.Date); in(d) {
				mo.Treasury = append(mo.Treasury, t)
			}
		}
		for _, p := range props {
			if d, _ := time.Parse(time.DateOnly, p.Date); in(d) {
				mo.Proposals = append(mo.Proposals, p)
			}
		}
		for _, a := range agendas {
			if d, _ := time.Parse(time.DateOnly, a.Date); in(d) {
				mo.Agendas = append(mo.Agendas, a)
			}
		}
		for _, r := range created {
			if d, _ := time.Parse(time.RFC3339, r.CreatedAt); in(d) {
				mo.NewRepos = append(mo.NewRepos, r)
			}
		}
		for _, r := range releases {
			if d, _ := time.Parse(time.RFC3339, r.PublishedAt); in(d) {
				mo.Releases = append(mo.Releases, r)
			}
		}
		log.Printf("%s: pull requests", mo.Month)
		prs, err := searchPRs(src, m, next)
		if err != nil {
			mo.Notes = append(mo.Notes, "pull request search failed: "+err.Error())
		}
		if prs != nil {
			mo.PRs = prs
		}
		mo.Commits = commitsFor(commits, m, next)
		mo.People = people(mo.PRs, mo.Commits, src.Orgs)
		mo.Videos = videosIn(videos, m, next)
		mo.Notes = append(mo.Notes, videoNotes...)
		if err := write(filepath.Join(*out, m.Format("200601")+".json"), mo); err != nil {
			log.Fatal(err)
		}
		log.Printf("%s: %d PRs, %d releases, %d proposals, %d treasury, %d commit repos, %d videos",
			mo.Month, len(mo.PRs), len(mo.Releases), len(mo.Proposals), len(mo.Treasury), len(mo.Commits), len(mo.Videos))
	}
}

func write(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// --- data.dcr.pw

func getJSON(path string, out any) error {
	resp, err := client.Get(api + path)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func postJSON(path string, body, out any) error {
	b, _ := json.Marshal(body)
	resp, err := client.Post(api+path, "application/json", bytes.NewReader(b))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// day is one UTC day of chain figures, with the height of its last block.
type day struct {
	Date       time.Time
	Blocks     int64 `json:"block_count"`
	Txs        int64 `json:"tx_count"`
	Tickets    int64 `json:"ticket_count"`
	Votes      int64 `json:"vote_count"`
	Revokes    int64 `json:"revoke_count"`
	Fees       int64 `json:"total_fees_atoms"`
	Issued     int64 `json:"issued_atoms"`
	Bits       int64 `json:"last_bits"`
	SBits      int64 `json:"last_sbits"`
	Pool       int64 `json:"last_pool_size"`
	LastHeight int64
	Supply     int64
}

type days []day

func loadDays() (days, error) {
	var raw [][2]json.RawMessage
	if err := getJSON("/charts", &raw); err != nil {
		return nil, err
	}
	out := make(days, 0, len(raw))
	var height, supply int64 = -1, 0
	for _, r := range raw {
		var n int64
		if err := json.Unmarshal(r[0], &n); err != nil {
			return nil, err
		}
		var d day
		if err := json.Unmarshal(r[1], &d); err != nil {
			return nil, err
		}
		d.Date = time.Unix(n*86400, 0).UTC()
		height += d.Blocks
		supply += d.Issued
		d.LastHeight, d.Supply = height, supply
		out = append(out, d)
	}
	return out, nil
}

// dateOf is the UTC day a block height falls on.
func (ds days) dateOf(height int64) time.Time {
	i := sort.Search(len(ds), func(i int) bool { return ds[i].LastHeight >= height })
	if i == len(ds) {
		return ds[len(ds)-1].Date
	}
	return ds[i].Date
}

// difficulty is the target's inverse, enough to compare two days.
func difficulty(bits int64) float64 {
	exp := uint(bits >> 24)
	mant := big.NewInt(bits & 0x007fffff)
	t := new(big.Int)
	if exp <= 3 {
		t.Rsh(mant, 8*(3-exp))
	} else {
		t.Lsh(mant, 8*(exp-3))
	}
	f, _ := new(big.Float).SetInt(t).Float64()
	if f == 0 {
		return 0
	}
	return 1 / f
}

func chainFor(ds days, m, next time.Time) Chain {
	var c Chain
	var first, last *day
	var prev *day
	for i := range ds {
		d := &ds[i]
		if d.Date.Before(m) {
			prev = d
			continue
		}
		if !d.Date.Before(next) {
			break
		}
		if first == nil {
			first = d
			c.TicketPriceMinDCR = math.Inf(1)
		}
		last = d
		c.Blocks += d.Blocks
		c.Transactions += d.Txs
		c.TicketsBought += d.Tickets
		c.Votes += d.Votes
		c.Revocations += d.Revokes
		c.IssuedDCR += float64(d.Issued) / 1e8
		c.FeesDCR += float64(d.Fees) / 1e8
		p := float64(d.SBits) / 1e8
		c.TicketPriceMinDCR = math.Min(c.TicketPriceMinDCR, p)
		c.TicketPriceMaxDCR = math.Max(c.TicketPriceMaxDCR, p)
	}
	if first == nil {
		return c
	}
	open := first
	if prev != nil {
		open = prev
		// The range covers the price the month opened at, so the start
		// never falls outside it.
		p := float64(prev.SBits) / 1e8
		c.TicketPriceMinDCR = math.Min(c.TicketPriceMinDCR, p)
		c.TicketPriceMaxDCR = math.Max(c.TicketPriceMaxDCR, p)
	}
	c.HeightStart = open.LastHeight + 1
	if prev == nil {
		c.HeightStart = first.LastHeight - first.Blocks + 1
	}
	c.HeightEnd = last.LastHeight
	c.SupplyEndDCR = float64(last.Supply) / 1e8
	c.TicketPriceStartDCR = float64(open.SBits) / 1e8
	c.TicketPriceEndDCR = float64(last.SBits) / 1e8
	c.PoolStart, c.PoolEnd = open.Pool, last.Pool
	if a, b := difficulty(open.Bits), difficulty(last.Bits); a > 0 {
		c.DifficultyChangePct = round1((b/a - 1) * 100)
	}
	c.IssuedDCR, c.FeesDCR = round2(c.IssuedDCR), round2(c.FeesDCR)
	return c
}

func round1(f float64) float64 { return math.Round(f*10) / 10 }
func round2(f float64) float64 { return math.Round(f*100) / 100 }

func loadTreasury(ds days) ([]TreasuryTx, error) {
	var t struct {
		Events []struct {
			Kind   string `json:"kind"`
			Height int64  `json:"height"`
			Amount int64  `json:"amount_atoms"`
			TxID   string `json:"txid"`
		} `json:"recent_events"`
	}
	if err := getJSON("/treasury", &t); err != nil {
		return nil, err
	}
	var out []TreasuryTx
	for _, e := range t.Events {
		if e.Kind != "TSpend" && e.Amount < 100*1e8 {
			continue // dust treasury adds
		}
		out = append(out, TreasuryTx{Kind: e.Kind, Height: e.Height, Date: ds.dateOf(e.Height).Format(time.DateOnly),
			AmountDCR: round2(float64(e.Amount) / 1e8), TxID: e.TxID, URL: "https://data.dcr.pw/tx/" + e.TxID})
	}
	return out, nil
}

func loadAgendas(ds days) ([]Agenda, error) {
	var raw []struct {
		ID          string `json:"id"`
		Description string `json:"description"`
		Status      string `json:"status"`
		StartTime   int64  `json:"start_time"`
		Activation  int64  `json:"activation_height"`
	}
	if err := getJSON("/agendas", &raw); err != nil {
		return nil, err
	}
	var out []Agenda
	for _, a := range raw {
		if a.StartTime > 0 {
			out = append(out, Agenda{ID: a.ID, Description: a.Description, Status: a.Status, Event: "voting window opened",
				Date: time.Unix(a.StartTime, 0).UTC().Format(time.DateOnly)})
		}
		if a.Activation > 0 {
			out = append(out, Agenda{ID: a.ID, Description: a.Description, Status: a.Status, Event: "activated",
				Date: ds.dateOf(a.Activation).Format(time.DateOnly)})
		}
	}
	return out, nil
}

func loadProposals(ds days, start, end time.Time) ([]Proposal, error) {
	var tokens []string
	for page := 1; ; page++ {
		var inv struct {
			Vetted map[string][]string `json:"vetted"`
		}
		if err := postJSON("/politeia/records/v1/inventory", map[string]any{"state": 2, "status": 2, "page": page}, &inv); err != nil {
			return nil, err
		}
		got := inv.Vetted["public"]
		tokens = append(tokens, got...)
		if len(got) < 20 {
			break
		}
	}
	type summary struct {
		Status    int   `json:"status"`
		Start     int64 `json:"startblockheight"`
		End       int64 `json:"endblockheight"`
		Eligible  int64 `json:"eligibletickets"`
		QuorumPct int64 `json:"quorumpercentage"`
		PassPct   int64 `json:"passpercentage"`
		Results   []struct {
			ID    string `json:"id"`
			Votes int64  `json:"votes"`
		} `json:"results"`
	}
	type record struct {
		Timestamp int64  `json:"timestamp"`
		Username  string `json:"username"`
		Files     []struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		} `json:"files"`
	}
	var out []Proposal
	for i := 0; i < len(tokens); i += 5 {
		batch := tokens[i:min(i+5, len(tokens))]
		var sums struct {
			Summaries map[string]summary `json:"summaries"`
		}
		if err := postJSON("/politeia/ticketvote/v1/summaries", map[string]any{"tokens": batch}, &sums); err != nil {
			return nil, err
		}
		reqs := []map[string]any{}
		for _, t := range batch {
			reqs = append(reqs, map[string]any{"token": t, "filenames": []string{"proposalmetadata.json", "index.md"}})
		}
		var recs struct {
			Records map[string]record `json:"records"`
		}
		if err := postJSON("/politeia/records/v1/records", map[string]any{"requests": reqs}, &recs); err != nil {
			return nil, err
		}
		for _, t := range batch {
			r := recs.Records[t]
			s := sums.Summaries[t]
			var meta struct {
				Name   string `json:"name"`
				Amount int64  `json:"amount"`
				Domain string `json:"domain"`
			}
			var text string
			for _, f := range r.Files {
				b, _ := base64.StdEncoding.DecodeString(f.Payload)
				switch f.Name {
				case "proposalmetadata.json":
					_ = json.Unmarshal(b, &meta)
				case "index.md":
					text = excerpt(string(b), 1200)
				}
			}
			base := Proposal{Token: t, Name: meta.Name, Author: r.Username, Domain: meta.Domain,
				AmountUSD: float64(meta.Amount) / 100, URL: "https://proposals.decred.org/record/" + t}
			published := time.Unix(r.Timestamp, 0).UTC()
			if r.Timestamp > 0 && !published.Before(start) && published.Before(end) {
				p := base
				p.Event, p.Date, p.Summary = "published", published.Format(time.DateOnly), text
				out = append(out, p)
			}
			if s.Start > 0 {
				d := ds.dateOf(s.Start)
				if !d.Before(start) && d.Before(end) {
					p := base
					p.Event, p.Date, p.Summary = "vote started", d.Format(time.DateOnly), text
					out = append(out, p)
				}
			}
			if s.End > 0 && (s.Status == 5 || s.Status == 6) {
				d := ds.dateOf(s.End)
				if !d.Before(start) && d.Before(end) {
					p := base
					p.Event, p.Date, p.Summary = "vote ended", d.Format(time.DateOnly), text
					p.Outcome = map[int]string{5: "approved", 6: "rejected"}[s.Status]
					for _, res := range s.Results {
						switch res.ID {
						case "yes":
							p.Yes = res.Votes
						case "no":
							p.No = res.Votes
						}
					}
					if cast := p.Yes + p.No; cast > 0 {
						p.ApprovalPct = round1(float64(p.Yes) / float64(cast) * 100)
						if s.Eligible > 0 {
							p.TurnoutPct = round1(float64(cast) / float64(s.Eligible) * 100)
							p.QuorumMet = cast*100 >= s.Eligible*s.QuorumPct
						}
					}
					out = append(out, p)
				}
			}
		}
	}
	return out, nil
}

// monthPrice is the month's average DCR/USDT price (the rate used for
// contractor invoices); 0 while the month is not complete.
func monthPrice(m time.Time) (float64, error) {
	resp, err := client.Get(fmt.Sprintf("https://dcrwages.jholdstock.uk/api/prices/%d/%d", m.Year(), int(m.Month())))
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var p struct {
		Avg      float64 `json:"avg_usdt_dcr_price"`
		Complete bool    `json:"complete_month"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return 0, err
	}
	if !p.Complete {
		return 0, nil
	}
	return round2(p.Avg), nil
}

// --- GitHub through gh

func gh(args ...string) ([]json.RawMessage, error) {
	cmd := exec.Command("gh", append([]string{"api"}, args...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gh api %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	dec := json.NewDecoder(bytes.NewReader(out))
	var items []json.RawMessage
	for {
		var v json.RawMessage
		if err := dec.Decode(&v); err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, nil
}

type ghRepo struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	CreatedAt   string `json:"created_at"`
	HTMLURL     string `json:"html_url"`
	Fork        bool   `json:"fork"`
	Private     bool   `json:"private"`
}

// loadRepos lists every repository the journal follows, and the ones among
// them that are not forks (for "new repositories").
func loadRepos(src sources) ([]string, []Repo, error) {
	var names []string
	var created []Repo
	add := func(r ghRepo) {
		if r.Private {
			return
		}
		names = append(names, r.FullName)
		if !r.Fork {
			created = append(created, Repo{Name: r.FullName, Description: r.Description, CreatedAt: r.CreatedAt, URL: r.HTMLURL})
		}
	}
	for _, org := range src.Orgs {
		items, err := gh("--paginate", "orgs/"+org+"/repos?per_page=100", "--jq", ".[]")
		if err != nil {
			return nil, nil, err
		}
		for _, it := range items {
			var r ghRepo
			if json.Unmarshal(it, &r) == nil {
				add(r)
			}
		}
	}
	for _, full := range append(append([]string{}, src.Repos...), src.Personal...) {
		items, err := gh("repos/" + full)
		if err != nil || len(items) == 0 {
			log.Printf("skip %s: %v", full, err)
			continue
		}
		var r ghRepo
		if json.Unmarshal(items[0], &r) == nil {
			add(r)
		}
	}
	return names, created, nil
}

func loadReleases(repos []string, start, end time.Time) []Release {
	var out []Release
	for _, full := range repos {
		items, err := gh("--paginate", "repos/"+full+"/releases?per_page=100", "--jq", ".[]")
		if err != nil {
			log.Printf("releases %s: %v", full, err)
			continue
		}
		for _, it := range items {
			var r struct {
				Tag        string `json:"tag_name"`
				Name       string `json:"name"`
				Draft      bool   `json:"draft"`
				Prerelease bool   `json:"prerelease"`
				Published  string `json:"published_at"`
				Body       string `json:"body"`
				URL        string `json:"html_url"`
			}
			if json.Unmarshal(it, &r) != nil || r.Draft {
				continue
			}
			t, err := time.Parse(time.RFC3339, r.Published)
			if err != nil || t.Before(start) || !t.Before(end) {
				continue
			}
			out = append(out, Release{Repo: full, Tag: r.Tag, Name: r.Name, Prerelease: r.Prerelease,
				PublishedAt: r.Published, Body: excerpt(r.Body, 6000), URL: r.URL})
		}
	}
	return out
}

type rawCommit struct {
	repo string
	c    Commit
}

func loadCommits(repos []string, start, end time.Time) []rawCommit {
	var out []rawCommit
	since, until := start.Format(time.RFC3339), end.Format(time.RFC3339)
	for _, full := range repos {
		items, err := gh("--paginate", "repos/"+full+"/commits?per_page=100&since="+since+"&until="+until, "--jq", ".[]")
		if err != nil {
			log.Printf("commits %s: %v", full, err)
			continue
		}
		for _, it := range items {
			var c struct {
				SHA    string `json:"sha"`
				URL    string `json:"html_url"`
				Commit struct {
					Message string `json:"message"`
					Author  struct {
						Name string `json:"name"`
						Date string `json:"date"`
					} `json:"author"`
				} `json:"commit"`
				Author *struct {
					Login string `json:"login"`
				} `json:"author"`
			}
			if json.Unmarshal(it, &c) != nil {
				continue
			}
			who := c.Commit.Author.Name
			if c.Author != nil && c.Author.Login != "" {
				who = c.Author.Login
			}
			// A personal repository counts its owner's own work only: imported
			// and forked repositories carry their upstream history.
			if owner, _, _ := strings.Cut(full, "/"); !strings.EqualFold(who, owner) {
				continue
			}
			msg, _, _ := strings.Cut(c.Commit.Message, "\n")
			out = append(out, rawCommit{repo: full, c: Commit{SHA: c.SHA[:min(12, len(c.SHA))], Message: msg, Author: who,
				Date: c.Commit.Author.Date, URL: c.URL}})
		}
	}
	return out
}

func commitsFor(all []rawCommit, m, next time.Time) []RepoCommit {
	by := map[string]*RepoCommit{}
	var order []string
	for _, rc := range all {
		t, err := time.Parse(time.RFC3339, rc.c.Date)
		if err != nil || t.Before(m) || !t.Before(next) {
			continue
		}
		r := by[rc.repo]
		if r == nil {
			r = &RepoCommit{Repo: rc.repo, ByAuthor: map[string]int{}}
			by[rc.repo] = r
			order = append(order, rc.repo)
		}
		r.Count++
		r.ByAuthor[rc.c.Author]++
		if !contains(r.Authors, rc.c.Author) {
			r.Authors = append(r.Authors, rc.c.Author)
		}
		if len(r.Shown) < 40 {
			r.Shown = append(r.Shown, rc.c)
		}
	}
	out := make([]RepoCommit, 0, len(order))
	for _, name := range order {
		out = append(out, *by[name])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// searchPRs finds the month's merged pull requests in the followed orgs and
// repositories (GitHub search allows 30 queries a minute; one query per
// month here, paged).
func searchPRs(src sources, m, next time.Time) ([]PR, error) {
	allowed := map[string]bool{}
	q := []string{"is:pr", "is:merged", "merged:" + m.Format(time.DateOnly) + ".." + next.AddDate(0, 0, -1).Format(time.DateOnly)}
	for _, o := range src.Orgs {
		q = append(q, "org:"+o)
	}
	for _, r := range append(append([]string{}, src.Repos...), src.Personal...) {
		allowed[strings.ToLower(r)] = true
	}
	for _, r := range src.Repos {
		q = append(q, "repo:"+r)
	}
	users := map[string]bool{}
	for _, r := range src.Personal {
		owner, _, _ := strings.Cut(r, "/")
		users[owner] = true
	}
	for u := range users {
		q = append(q, "user:"+u)
	}
	time.Sleep(2500 * time.Millisecond)
	items, err := gh("--paginate", "-X", "GET", "search/issues", "-f", "q="+strings.Join(q, " "), "-f", "per_page=100", "--jq", ".items[]")
	if err != nil {
		return nil, err
	}
	var out []PR
	for _, it := range items {
		var p struct {
			Number int    `json:"number"`
			Title  string `json:"title"`
			URL    string `json:"html_url"`
			Body   string `json:"body"`
			Repo   string `json:"repository_url"`
			User   struct {
				Login string `json:"login"`
			} `json:"user"`
			Labels []struct {
				Name string `json:"name"`
			} `json:"labels"`
			PR struct {
				MergedAt string `json:"merged_at"`
			} `json:"pull_request"`
		}
		if json.Unmarshal(it, &p) != nil {
			continue
		}
		repo := strings.TrimPrefix(p.Repo, "https://api.github.com/repos/")
		owner, _, _ := strings.Cut(repo, "/")
		if users[owner] && !allowed[strings.ToLower(repo)] {
			continue // a personal repository that is not about Decred
		}
		var labels []string
		for _, l := range p.Labels {
			labels = append(labels, l.Name)
		}
		out = append(out, PR{Repo: repo, Number: p.Number, Title: p.Title, Author: p.User.Login, MergedAt: p.PR.MergedAt,
			Labels: labels, Body: excerpt(p.Body, 600), URL: p.URL})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Repo != out[j].Repo {
			return out[i].Repo < out[j].Repo
		}
		return out[i].MergedAt < out[j].MergedAt
	})
	return out, nil
}

// people lists the month's contributors: the core ones (work in a repository
// of orgs) first, then the rest, each group by amount of work.
func people(prs []PR, commits []RepoCommit, orgs []string) []Person {
	inOrg := func(repo string) bool {
		for _, o := range orgs {
			if strings.HasPrefix(repo, o+"/") {
				return true
			}
		}
		return false
	}
	by := map[string]*Person{}
	get := func(l string) *Person {
		if by[l] == nil {
			by[l] = &Person{Login: l}
		}
		return by[l]
	}
	for _, p := range prs {
		if strings.HasSuffix(p.Author, "[bot]") {
			continue
		}
		who := get(p.Author)
		who.PRs++
		who.Core = who.Core || inOrg(p.Repo)
	}
	for _, rc := range commits {
		for name, n := range rc.ByAuthor {
			who := get(name)
			who.Commits += n
			who.Core = who.Core || inOrg(rc.Repo)
		}
	}
	out := make([]Person, 0, len(by))
	for _, p := range by {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Core != out[j].Core {
			return out[i].Core
		}
		if out[i].PRs+out[i].Commits != out[j].PRs+out[j].Commits {
			return out[i].PRs+out[i].Commits > out[j].PRs+out[j].Commits
		}
		return out[i].Login < out[j].Login
	})
	return out
}

var (
	htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)
	blankRuns   = regexp.MustCompile(`\n{3,}`)
)

// excerpt trims a Markdown text to n runes without template comments.
func excerpt(s string, n int) string {
	s = htmlComment.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r", "")
	s = blankRuns.ReplaceAllString(strings.TrimSpace(s), "\n\n")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}
