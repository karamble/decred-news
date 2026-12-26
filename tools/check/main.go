// Copyright (c) 2026 The Decred developers
// Use of this source code is governed by an ISC
// license that can be found in the LICENSE file.

// check validates new-style issues against WRITING.md and their data files:
// front matter, house style, length, and that every link in the issue is
// one the month's data file holds (or the data file itself).
//
//	go run ./tools/check journal/202402.md [more...]
package main

import (
	"bytes"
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
	words := len(strings.Fields(body))
	if words < 300 || words > 2000 {
		problems = append(problems, fmt.Sprintf("%d words, want about 800 to 1500", words))
	}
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
	return problems
}
