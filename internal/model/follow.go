package model

import (
	"errors"
	"regexp"
	"strings"
)

type FollowRule func(string) bool

func (s Settings) Mode() string {
	if s.FollowMode != "" {
		return s.FollowMode
	}
	if strings.TrimSpace(s.Follow) != "" {
		return "list"
	}
	return "all"
}
func (s Settings) FollowRule() (FollowRule, error) {
	mode := s.Mode()
	if mode == "off" {
		return nil, nil
	}
	if mode != "list" && mode != "all" {
		return nil, errors.New("无效的跟随范围")
	}
	names := map[string]bool{}
	for _, name := range strings.Split(s.Follow, ",") {
		names[strings.ToLower(strings.TrimSpace(name))] = true
	}
	var exclude *regexp.Regexp
	if pattern := strings.TrimSpace(s.FollowExclude); pattern != "" {
		var err error
		exclude, err = regexp.Compile("(?i)" + pattern)
		if err != nil {
			return nil, errors.New("排除正则无效，请检查括号、转义和语法")
		}
	}
	return func(name string) bool {
		return name != "" && (mode == "all" || names[strings.ToLower(name)]) && (exclude == nil || !exclude.MatchString(name))
	}, nil
}
