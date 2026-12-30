package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const largest = 16 << 20 // no map is near this

type client struct {
	base string
	http *http.Client
	unit time.Duration // a second, except in tests
}

func newClient(base string) *client {
	return &client{base: base, http: &http.Client{Timeout: 40 * time.Second}, unit: time.Second}
}

// status is everything the site may say while there is no finished map to show.
type status struct {
	Error   string
	Missing bool
	Say     string
	Ahead   int
	Resting bool
	Wait    int
	Same    bool
}

func (t target) key() string {
	if t.project() {
		return "r"
	}
	return "u"
}

func (c *client) page(t target) string { return c.base + "/" + t.key() + "/" + string(t) }

// read gives the map as the site sends it, and has it made first if there is none.
func (c *client) read(ctx context.Context, t target, refresh bool, progress io.Writer) ([]byte, error) {
	if !refresh {
		return c.follow(ctx, t, 0, progress)
	}
	code, body, err := c.look(ctx, t, 0)
	if err != nil {
		return nil, err
	}
	var is struct{ At time.Time }
	if code != http.StatusOK || json.Unmarshal(body, &is) != nil || is.At.IsZero() {
		return c.follow(ctx, t, 0, progress)
	}
	// Maps of accounts can be renewed within a day if there is new merged work, pages of projects only after it.
	if t.project() {
		if time.Since(is.At) < 24*time.Hour {
			fmt.Fprintln(progress, "The site reads a project at most once a day.")
			return body, nil
		}
	} else {
		code, answer, err := c.do(ctx, http.MethodPost, "/api/renew", t)
		if err != nil {
			return nil, err
		}
		s := parse(answer)
		if code == http.StatusOK && s.Same {
			fmt.Fprintln(progress, "No new merged work since the last map.")
			return body, nil
		}
		if code != http.StatusOK && code != http.StatusAccepted {
			return nil, problem(code, s)
		}
	}
	return c.follow(ctx, t, is.At.UnixMilli(), progress)
}

// follow waits in the site's queue the way its page does. With after, only a map newer than that time counts.
func (c *client) follow(ctx context.Context, t target, after int64, progress io.Writer) ([]byte, error) {
	said, asked, lost := "", false, 0
	for {
		code, body, err := c.look(ctx, t, after)
		s := parse(body)
		if err == nil && code == http.StatusNotFound && s.Missing && !asked {
			code, body, err = c.do(ctx, http.MethodPost, "/api/map", t)
			s = parse(body)
			if err == nil {
				if code != http.StatusOK && code != http.StatusAccepted {
					return nil, problem(code, s)
				}
				if asked = true; code == http.StatusOK {
					continue
				}
			}
		}
		wait := 5
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			if lost++; lost > 5 {
				return nil, fmt.Errorf("%s could not be reached: %w", c.base, err)
			}
		case code == http.StatusOK:
			return body, nil
		case code == http.StatusTooManyRequests:
			lost, wait = 0, 15
		case code == http.StatusAccepted:
			lost = 0
			if s.Wait > 0 {
				wait = min(s.Wait, 60)
			}
			if now := s.words(); now != said {
				if said == "" {
					fmt.Fprintln(progress, "There is no map yet, so the site makes one. This takes a few minutes; it goes on if you press Ctrl+C.")
				}
				fmt.Fprintln(progress, "  "+now)
				said = now
			}
		default:
			return nil, problem(code, s)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(wait) * c.unit):
		}
	}
}

func (s status) words() string {
	switch {
	case s.Resting:
		return "GitHub's hourly limit is used up, so this can take up to an hour"
	case s.Ahead > 0:
		return count(s.Ahead, "map") + " ahead of this one"
	case s.Say != "":
		return clean(s.Say)
	}
	return "Working"
}

func (c *client) look(ctx context.Context, t target, after int64) (int, []byte, error) {
	q := url.Values{t.key(): {string(t)}, "after": {strconv.FormatInt(after, 10)}}
	return c.do(ctx, http.MethodGet, "/api/map?"+q.Encode(), "")
}

// do sends one request. The name of the account or project is all it says about the person who asks.
func (c *client) do(ctx context.Context, method, path string, t target) (int, []byte, error) {
	var send io.Reader
	if t != "" {
		b, _ := json.Marshal(map[string]string{t.key(): string(t)})
		send = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, send)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("User-Agent", "gh-machcone/"+strings.TrimPrefix(version, "v"))
	req.Header.Set("Accept", "application/json")
	if send != nil {
		// The site takes these from its own pages only, so that no other web page can ask in a visitor's name.
		req.Header.Set("Origin", c.base)
		req.Header.Set("Content-Type", "application/json")
	}
	r, err := c.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, largest+1))
	if err == nil && len(body) > largest {
		err = errors.New("the answer is too large")
	}
	if err == nil && r.StatusCode == http.StatusOK && !json.Valid(body) {
		err = errors.New("the answer is not JSON")
	}
	return r.StatusCode, body, err
}

func parse(body []byte) (s status) { json.Unmarshal(body, &s); return }

func problem(code int, s status) error {
	if s.Error != "" {
		return errors.New(s.Error)
	}
	return fmt.Errorf("the site answered %d", code)
}
