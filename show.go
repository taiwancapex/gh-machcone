package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

const most = 10 // rows of a list; the page has the rest

// These types hold only what is printed. Anything the site adds or leaves out later is fine.
type pack struct {
	System, Name string
	Total        int
}
type item struct {
	Repo, Title, URL string
	Why              []string
}
type account struct {
	Login, Name                   string
	At                            time.Time
	Merged, Read, Repos, Reviewed int
	Projects                      []struct {
		Repo     string
		PRs      int
		Own      bool
		Packages []pack
	}
	Waiting  *struct{ Yours, Reviews, Answers []item }
	Openings []item
	Wanted   *struct{ Openings []item }
	Source   string
}
type project struct {
	Repo, About           string
	At                    time.Time
	Merged, Read, Unnamed int
	People                []struct {
		Login, Last string
		PRs         int
	}
	Packages []pack
	Source   string
}

func showAccount(w io.Writer, m account, page string) {
	who := clean(m.Login)
	if m.Name != "" && m.Name != m.Login {
		who = clean(m.Name) + " (" + who + ")"
	}
	fmt.Fprintln(w, who)
	if m.Merged == 0 {
		fmt.Fprintln(w, "No public pull request merged into somebody else's project yet.")
	} else {
		more := ""
		if m.Read < m.Merged {
			more = "more than "
		}
		fmt.Fprintf(w, "%s merged into %s%s owned by others, %s reviewed there\n", count(m.Merged, "public pull request"), more, count(m.Repos, "project"), number(m.Reviewed))
	}

	// One row for each project, with its most used package, as on the page.
	var rows [][]string
	var totals []int
	for _, p := range m.Projects {
		if len(p.Packages) == 0 {
			continue
		}
		top, work := p.Packages[0], number(p.PRs)
		if p.Own {
			work = "own project"
		}
		rows, totals = insert(rows, totals, []string{number(top.Total), clean(top.Name), registry(top.System), clean(p.Repo), work}, top.Total)
	}
	table(w, "Packages that build on this work", []string{"DEPENDENTS", "PACKAGE", "REGISTRY", "PROJECT", "MERGED"}, rows)

	if m.Waiting != nil {
		var turn [][]string
		add := func(list []item, why func(item) string) {
			for _, i := range list {
				turn = append(turn, []string{why(i), short(i.Title), clean(i.URL)})
			}
		}
		add(m.Waiting.Yours, reasons)
		add(m.Waiting.Reviews, func(item) string { return "review asked" })
		add(m.Waiting.Answers, func(item) string { return "needs a review" })
		table(w, "Waiting on GitHub", nil, turn)
	}
	next := m.Openings
	if m.Wanted != nil {
		next = append(next[:len(next):len(next)], m.Wanted.Openings...)
	}
	var open [][]string
	for _, i := range next {
		open = append(open, []string{short(i.Title), clean(i.URL)})
	}
	table(w, "Open issues that ask for help", nil, open)
	foot(w, m.At, m.Source, page, len(rows) > 0)
}

func showProject(w io.Writer, p project, page string) {
	fmt.Fprintln(w, clean(p.Repo))
	if p.About != "" {
		fmt.Fprintln(w, clean(p.About))
	}
	fmt.Fprintf(w, "%s merged", count(p.Merged, "pull request"))
	if p.Read < p.Merged {
		fmt.Fprintf(w, "; the latest %s were read", number(p.Read))
	}
	fmt.Fprintln(w)
	var rows, people [][]string
	for _, k := range p.Packages {
		rows = append(rows, []string{number(k.Total), clean(k.Name), registry(k.System)})
	}
	table(w, "Its packages", []string{"DEPENDENTS", "PACKAGE", "REGISTRY"}, rows)
	for _, h := range p.People {
		people = append(people, []string{clean(h.Last), clean(h.Login), number(h.PRs)})
	}
	table(w, "Who had work merged, latest first", []string{"LAST", "ACCOUNT", "MERGED"}, people)
	foot(w, p.At, p.Source, page, len(rows) > 0)
}

// foot leaves the meaning of the counts to the page, which knows how the site counts today.
func foot(w io.Writer, at time.Time, source, page string, counts bool) {
	fmt.Fprintln(w)
	if !at.IsZero() {
		fmt.Fprintf(w, "Read on %s", day(at))
		if source != "" && counts {
			fmt.Fprintf(w, ", dependents from %s", clean(source))
		}
		fmt.Fprint(w, ". ")
	}
	if counts {
		fmt.Fprint(w, "Everything, and how it is counted:\n")
	} else {
		fmt.Fprint(w, "The whole page:\n")
	}
	fmt.Fprintln(w, page)
}

func table(w io.Writer, title string, head []string, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	fmt.Fprintf(w, "\n%s\n", title)
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if head != nil {
		fmt.Fprintln(t, "  "+strings.Join(head, "\t"))
	}
	for _, r := range rows[:min(most, len(rows))] {
		fmt.Fprintln(t, "  "+strings.Join(r, "\t"))
	}
	t.Flush()
	if len(rows) > most {
		fmt.Fprintf(w, "  and %d more on the page\n", len(rows)-most)
	}
}

// insert keeps the rows in falling order of their totals, and equal ones as they came.
func insert(rows [][]string, totals []int, row []string, total int) ([][]string, []int) {
	i := len(rows)
	for i > 0 && totals[i-1] < total {
		i--
	}
	rows, totals = append(rows, nil), append(totals, 0)
	copy(rows[i+1:], rows[i:])
	copy(totals[i+1:], totals[i:])
	rows[i], totals[i] = row, total
	return rows, totals
}

func markdown(base string, t target) string {
	alt := "Where my code went"
	if t.project() {
		alt = "Who builds this"
	}
	return fmt.Sprintf("[![%s](%s/card/%s.svg)](%s/%s/%s)", alt, base, t, base, t.key(), t)
}

func reasons(i item) string {
	words := map[string]string{"changes": "changes requested", "conflict": "conflict", "checks": "checks failed", "approved": "approved"}
	var out []string
	for _, k := range i.Why {
		if words[k] != "" {
			out = append(out, words[k])
		}
	}
	if out == nil {
		return "your turn"
	}
	return strings.Join(out, ", ")
}

func registry(system string) string {
	if name := map[string]string{"NPM": "npm", "PYPI": "PyPI", "CARGO": "crates.io", "MAVEN": "Maven"}[system]; name != "" {
		return name
	}
	return clean(system)
}

func number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func count(n int, one string) string {
	if n != 1 {
		one += "s"
	}
	return number(n) + " " + one
}

// clean takes out what could steer a terminal: titles come from strangers.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case !unicode.IsPrint(r):
			return -1
		}
		return r
	}, s)
}

func short(title string) string {
	r := []rune(strings.TrimSpace(clean(title)))
	if len(r) > 60 {
		return strings.TrimSpace(string(r[:57])) + "..."
	}
	return string(r)
}
