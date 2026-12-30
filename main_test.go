package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTarget(t *testing.T) {
	for in, want := range map[string]string{
		"simonw": "simonw", "@simonw": "simonw", " a-b ": "a-b", "serde-rs/serde": "serde-rs/serde",
		"https://github.com/serde-rs/serde/pull/3?x=1#y": "serde-rs/serde", "git@github.com:a/b.git": "a/b",
		"github.com/simonw/": "simonw", "https://machcone.taiwancapex.com/u/simonw": "simonw", "https://machcone.taiwancapex.com/r/a/b": "a/b",
		"": "", "-a": "", "a-": "", "a b": "", "a/..": "", "a/b c": "", "https://example.com/a": "", "\x1b[31m": "", strings.Repeat("a", 40): "",
	} {
		got, err := parseTarget(in)
		if string(got) != want || (err != nil) != (want == "") {
			t.Errorf("%q: got %q, %v", in, got, err)
		}
	}
}

func TestPrivateProjectStaysHere(t *testing.T) {
	for _, in := range []string{
		`{"nameWithOwner":"a/secret","isPrivate":true,"url":"https://github.com/a/secret"}`,
		`{"nameWithOwner":"a/unknown","url":"https://github.com/a/unknown"}`,
		`{"nameWithOwner":"a/b","isPrivate":false,"url":"https://git.example.com/a/b"}`,
	} {
		if got, err := publicProject(in); err == nil {
			t.Errorf("%s gave %q", in, got)
		}
	}
	if got, err := publicProject(`{"nameWithOwner":"a/b","isPrivate":false,"url":"https://github.com/a/b"}`); err != nil || got != "a/b" {
		t.Errorf("got %q, %v", got, err)
	}
}

type step struct {
	code int
	body string
}

// fake answers each request with the next step and remembers what came.
func fake(t *testing.T, steps ...step) (*client, *[]string) {
	var came []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		came = append(came, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(b)))
		if r.Method == http.MethodPost && (r.Header.Get("Origin") != "http://"+r.Host || r.Header.Get("Content-Type") != "application/json") {
			t.Error("the site would refuse this")
		}
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || !strings.HasPrefix(r.Header.Get("User-Agent"), "gh-machcone/") {
			t.Errorf("unexpected headers: %v", r.Header)
		}
		if len(steps) == 0 {
			t.Fatal("one request too many: ", came)
		}
		w.WriteHeader(steps[0].code)
		io.WriteString(w, steps[0].body)
		steps = steps[1:]
	}))
	t.Cleanup(s.Close)
	c := newClient(s.URL)
	c.unit = time.Millisecond
	return c, &came
}

func call(c *client, args ...string) (string, string, error) {
	var out, progress bytes.Buffer
	err := run(context.Background(), args, &out, &progress, c)
	return out.String(), progress.String(), err
}

const finished = `{"login":"ann","name":"Ann","at":"2026-12-26T10:00:00Z","merged":1200,"read":1000,"repos":2,"reviewed":3,"new":{"field":1},
 "projects":[{"repo":"o/small","prs":4,"packages":[{"system":"NPM","name":"small","total":7,"direct":1,"version":"1"}]},{"repo":"o/none","prs":1,"packages":[]},
  {"repo":"ann/big","own":true,"prs":0,"packages":[{"system":"CARGO","name":"big","total":72510},{"system":"NPM","name":"second","total":1}]}],
 "waiting":{"yours":[{"repo":"o/x","title":"bad\u001b[2J title\nhere\u202e","url":"https://github.com/o/x/pull/1","why":["changes","new-kind"]}],"reviews":[],"answers":[]},
 "openings":[{"repo":"o/x","title":"Help","url":"https://github.com/o/x/issues/2"}],"wanted":null}`

func TestAccount(t *testing.T) {
	c, came := fake(t, step{200, finished})
	out, _, err := call(c, "ann")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Ann (ann)", "1,200 public pull requests merged into more than 2 projects", "72,510", "crates.io", "own project", "changes requested  bad[2J title here", "issues/2", c.base + "/u/ann"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if strings.Index(out, "big") > strings.Index(out, "small") || strings.Contains(out, "o/none") || strings.ContainsAny(out, "\x1b\u202e") {
		t.Error(out)
	}
	if len(*came) != 1 || (*came)[0] != "GET /api/map?after=0&u=ann" {
		t.Error(*came)
	}
}

func TestSourceComesFromTheSite(t *testing.T) {
	c, _ := fake(t, step{200, strings.Replace(finished, `"new"`, `"source":"counter.example","new"`, 1)})
	if out, _, _ := call(c, "ann"); !strings.Contains(out, "dependents from counter.example") {
		t.Error(out)
	}
}

func TestProject(t *testing.T) {
	people := strings.Repeat(`{"login":"p","last":"2026-12-01","prs":2},`, 12)
	c, came := fake(t, step{200, `{"repo":"o/x","about":"A thing","at":"2026-12-26T10:00:00Z","merged":30,"read":30,"people":[` + strings.TrimSuffix(people, ",") + `],"packages":[{"system":"PYPI","name":"x","total":5}]}`})
	out, _, err := call(c, "o/x")
	if err != nil || !strings.Contains(out, "PyPI") || !strings.Contains(out, "and 2 more on the page") || !strings.Contains(out, c.base+"/r/o/x") || (*came)[0] != "GET /api/map?after=0&r=o%2Fx" {
		t.Error(out, err, *came)
	}
}

func TestMapIsMadeAndFollowed(t *testing.T) {
	c, came := fake(t, step{404, `{"error":"No map yet.","missing":true}`}, step{202, `{"ahead":2,"wait":1}`}, step{429, `{"error":"Too many requests."}`}, step{202, `{"ahead":0,"say":"Reading","wait":1}`}, step{200, finished})
	out, progress, err := call(c, "ann", "--json")
	if err != nil || !json.Valid([]byte(out)) || !strings.Contains(progress, "2 maps ahead") || !strings.Contains(progress, "Reading") || (*came)[1] != `POST /api/map {"u":"ann"}` || len(*came) != 5 {
		t.Error(progress, err, *came)
	}
}

func TestErrorsOfTheSite(t *testing.T) {
	for _, steps := range [][]step{
		{{410, `{"error":"This account asked not to be mapped."}`}},
		{{404, `{"missing":true}`}, {429, `{"error":"This account asked not to be mapped."}`}},
	} {
		c, _ := fake(t, steps...)
		if out, _, err := call(c, "ann"); err == nil || !strings.Contains(err.Error(), "asked not to be mapped") || out != "" {
			t.Error(out, err)
		}
	}
	c, _ := fake(t, step{200, "<html>"}, step{200, "<html>"}, step{200, "<html>"}, step{200, "<html>"}, step{200, "<html>"}, step{200, "<html>"})
	if _, _, err := call(c, "ann"); err == nil {
		t.Error("a page that is no map was shown")
	}
}

func TestRefresh(t *testing.T) {
	c, came := fake(t, step{200, finished}, step{200, `{"same":true}`})
	if out, progress, err := call(c, "--refresh", "ann"); err != nil || !strings.Contains(progress, "No new merged work") || !strings.Contains(out, "Ann") || (*came)[1] != `POST /api/renew {"u":"ann"}` {
		t.Error(out, progress, err, *came)
	}
	c, came = fake(t, step{200, finished}, step{202, `{}`}, step{200, finished})
	if _, _, err := call(c, "ann", "--refresh"); err != nil || (*came)[2] != "GET /api/map?after=1798279200000&u=ann" {
		t.Error(err, *came)
	}
}

func TestCardAndFlags(t *testing.T) {
	c, _ := fake(t, step{200, finished})
	if out, _, err := call(c, "ann", "--card"); err != nil || out != "[![Where my code went]("+c.base+"/card/ann.svg)]("+c.base+"/u/ann)\n" {
		t.Error(out, err)
	}
	c, _ = fake(t) // none of these may ask the site
	for _, args := range [][]string{{"a", "b"}, {"a", "--nothing"}, {"a", "--json", "--card"}, {"a", "--web", "--json"}, {"not a name"}} {
		if _, _, err := call(c, args...); err == nil {
			t.Error(args)
		}
	}
	if out, _, err := call(c, "--help"); err != nil || !strings.Contains(out, "Usage") {
		t.Error(out, err)
	}
}
