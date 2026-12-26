// Copyright (c) 2026 The Decred developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

// check validates new-style issues against WRITING.md and their data files:
// front matter, house style, length, that every link in the issue is one
// the month's data file holds (or the data file itself), and that the Media
// section lists every upload of the data file, with a gist of one or two
// paragraphs for each one but Shorts.
//
//	go run ./tools/check journal/202402.md [more...]
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	linkRE    = regexp.MustCompile(`\]\((https?://[^)\s]+)\)`)
	monthRE   = regexp.MustCompile(`(?m)^month: (\d{4})-(\d{2})$`)
	required  = []string{"title: ", "month: ", "summary: ", "highlights:"}
	forbidden = []string{"\u2014", "\u2013", "\u2018", "\u2019", "\u201c", "\u201d"}
)

func main() {
	failed := false
	for _, path := range os.Args[1:] {
		for _, p := range check(path) {
			fmt.Printf("%s: %s\n", path, p)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
	fmt.Println("ok")
}

func check(path string) []string {
	var problems []string
	b, err := os.ReadFile(path)
	if err != nil {
		return []string{err.Error()}
	}
	s := string(b)
	if !strings.HasPrefix(s, "---\n") {
		return []string{"no front matter"}
	}
	end := strings.Index(s[4:], "\n---\n")
	if end < 0 {
		return []string{"front matter not closed"}
	}
	fm, body := s[4:4+end], s[4+end+5:]
	for _, k := range required {
		if !strings.Contains(fm, k) {
			problems = append(problems, "front matter lacks "+strings.TrimSpace(k))
		}
	}
	m := monthRE.FindStringSubmatch(fm)
	if m == nil {
		return append(problems, "month is not YYYY-MM")
	}
	if want := m[1] + m[2] + ".md"; filepath.Base(path) != want {
		problems = append(problems, "file name should be "+want)
	}
	if n := strings.Count(fm, "\n  - "); n < 3 || n > 5 {
		problems = append(problems, fmt.Sprintf("%d highlights, want 3 to 5", n))
	}
	for _, f := range forbidden {
		if strings.Contains(s, f) {
			problems = append(problems, fmt.Sprintf("contains %q (house style is ASCII)", f))
		}
	}
	if strings.Contains(body, "\n# ") || strings.HasPrefix(body, "# ") {
		problems = append(problems, "the body has an H1; the page renders the title")
	}
	media := section(body, "Media")
	words := len(strings.Fields(body)) - len(strings.Fields(media))
	if words < 300 || words > 2000 {
		problems = append(problems, fmt.Sprintf("%d words without Media, want about 800 to 1500", words))
	}
	problems = append(problems, gists(media)...)
	dataPath := filepath.Join(filepath.Dir(path), "..", "data", m[1]+m[2]+".json")
	data, err := os.ReadFile(dataPath)
	if err != nil {
		return append(problems, "no data file "+dataPath)
	}
	extra, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "..", "data", m[1]+m[2]+".draft.md"))
	self := "https://github.com/karamble/decred-news/blob/master/data/" + m[1] + m[2] + ".json"
	for _, l := range linkRE.FindAllStringSubmatch(body, -1) {
		u := l[1]
		if u == self || bytes.Contains(data, []byte(`"`+u+`"`)) || bytes.Contains(extra, []byte(u)) {
			continue
		}
		problems = append(problems, "link not in the data file: "+u)
	}
	var d struct {
		Videos []struct {
			URL string `json:"url"`
		} `json:"videos"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return append(problems, "data file: "+err.Error())
	}
	for _, v := range d.Videos {
		if !strings.Contains(media, "("+v.URL+")") {
			problems = append(problems, "video of the data file not in Media: "+v.URL)
		}
	}
	return problems
}

// section returns the body of the "## name" section, or "".
func section(body, name string) string {
	i := strings.Index(body, "\n## "+name+"\n")
	if i < 0 {
		return ""
	}
	rest := body[i+len(name)+5:]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// gists checks the videos of the Media section: each title line
// ("**[Title](url)** ...") is followed by one or two paragraphs of at most
// 200 words. Shorts share one "Shorts:" line and have no gist.
func gists(media string) []string {
	var problems []string
	title, paras, words := "", 0, 0
	done := func() {
		if title == "" {
			return
		}
		if paras < 1 || paras > 2 || words > 200 {
			problems = append(problems, fmt.Sprintf("gist of %s: %d paragraphs, %d words; want 1 or 2 paragraphs, at most 200 words", title, paras, words))
		}
		title, paras, words = "", 0, 0
	}
	for _, p := range strings.Split(media, "\n\n") {
		p = strings.TrimSpace(p)
		switch {
		case p == "":
		case strings.HasPrefix(p, "**["):
			done()
			title = p
			if i := strings.Index(p, "]("); i > 0 {
				title = p[3:i]
			}
		case strings.HasPrefix(p, "#"), strings.HasPrefix(p, "Shorts:"):
			done()
		case title != "":
			paras++
			words += len(strings.Fields(p))
		}
	}
	done()
	return problems
}
