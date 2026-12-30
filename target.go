package main

import (
	"errors"
	"regexp"
	"strings"
)

// target is "username" or "owner/project".
type target string

func (t target) project() bool { return strings.Contains(string(t), "/") }

var (
	front    = regexp.MustCompile(`(?i)^(git@github\.com:|(https?://)?(www\.)?github\.com/|(https?://)?machcone\.taiwancapex\.com/([ur]/)?)`)
	login    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	repoName = regexp.MustCompile(`^[\w.-]{1,100}$`)
)

// parseTarget reads a name, @name, owner/project, or an address on GitHub or Machcone.
func parseTarget(text string) (target, error) {
	bad := errors.New("that is not a GitHub username, an owner/project or an address on github.com")
	t := strings.TrimPrefix(front.ReplaceAllString(strings.TrimSpace(text), ""), "@")
	t, _, _ = strings.Cut(t, "?")
	t, _, _ = strings.Cut(t, "#")
	parts := strings.Split(strings.TrimRight(t, "/"), "/")
	if !login.MatchString(parts[0]) {
		return "", bad
	}
	if len(parts) == 1 {
		return target(parts[0]), nil
	}
	name := strings.TrimSuffix(parts[1], ".git")
	if !repoName.MatchString(name) || name == "." || name == ".." {
		return "", bad
	}
	return target(parts[0] + "/" + name), nil
}
