/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var bangumiHosts = map[string]bool{
	"bgm.tv":         true,
	"www.bgm.tv":     true,
	"bangumi.tv":     true,
	"www.bangumi.tv": true,
	"chii.in":        true,
	"www.chii.in":    true,
}

var bangumiSubjectPath = regexp.MustCompile(`^/subject/(\d+)(?:/.*)?$`)

func testBangumi(target *url.URL) bool {
	if target.Scheme != "https" && target.Scheme != "http" {
		return false
	}
	if !bangumiHosts[strings.ToLower(target.Hostname())] {
		return false
	}
	return bangumiSubjectPath.MatchString(target.Path)
}

// summarizeBangumi reads the subject of Bangumi and answers the card of it.
//
// The page of a subject holds the tags of the standard of the web, but the
// API of the site answers the name, the picture and the rating of the subject,
// so the card names the Chinese title when the site has one and the score.
func summarizeBangumi(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	id := bangumiSubjectPath.FindStringSubmatch(target.Path)[1]
	res, err := f.do(ctx, request{
		method:                http.MethodGet,
		url:                   "https://api.bgm.tv/v0/subjects/" + id,
		accept:                "application/json",
		browser:               true,
		lang:                  opts.Lang,
		limit:                 f.limit,
		contentLengthRequired: opts.ContentLengthRequired,
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return general(ctx, f, target, opts)
	}

	var subject struct {
		Type     int    `json:"type"`
		Name     string `json:"name"`
		NameCN   string `json:"name_cn"`
		Summary  string `json:"summary"`
		Date     string `json:"date"`
		Platform string `json:"platform"`
		NSFW     bool   `json:"nsfw"`
		Images   struct {
			Large  string `json:"large"`
			Common string `json:"common"`
			Medium string `json:"medium"`
		} `json:"images"`
		Rating struct {
			Score float64 `json:"score"`
			Rank  int     `json:"rank"`
		} `json:"rating"`
	}
	if json.Unmarshal(res.Body, &subject) != nil {
		return general(ctx, f, target, opts)
	}

	title := trim(subject.NameCN)
	if title == "" {
		title = trim(subject.Name)
	}
	if title == "" {
		return general(ctx, f, target, opts)
	}

	result := &Result{
		Title:     pointer(clip(title, 100)),
		Icon:      pointer("https://bgm.tv/img/favicon.ico"),
		Sitename:  pointer("Bangumi 番组计划"),
		Player:    Player{Allow: []string{}},
		Sensitive: subject.NSFW,
	}

	thumbnail := subject.Images.Large
	if trim(thumbnail) == "" {
		thumbnail = subject.Images.Common
	}
	if trim(thumbnail) == "" {
		thumbnail = subject.Images.Medium
	}
	if strings.HasPrefix(thumbnail, "https://") || strings.HasPrefix(thumbnail, "http://") {
		result.Thumbnail = pointer(thumbnail)
	}

	var facts []string
	if subject.Rating.Score > 0 {
		facts = append(facts, fmt.Sprintf("评分 %.1f", subject.Rating.Score))
	}
	if subject.Rating.Rank > 0 {
		facts = append(facts, fmt.Sprintf("排名 #%d", subject.Rating.Rank))
	}
	platform := trim(subject.Platform)
	if platform == "" {
		platform = bangumiTypeName(subject.Type)
	}
	if platform != "" {
		facts = append(facts, platform)
	}
	if date := trim(subject.Date); date != "" {
		facts = append(facts, date)
	}

	description := strings.Join(facts, " · ")
	if summary := strings.Join(strings.Fields(subject.Summary), " "); summary != "" {
		if description != "" {
			description += "：" + summary
		} else {
			description = summary
		}
	}
	if description != "" {
		result.Description = pointer(clip(description, 300))
	}

	return result, nil
}

// bangumiTypeName names the kind of a subject when the API names no platform.
func bangumiTypeName(kind int) string {
	switch kind {
	case 1:
		return "书籍"
	case 2:
		return "动画"
	case 3:
		return "音乐"
	case 4:
		return "游戏"
	case 5:
		return "三次元"
	default:
		return ""
	}
}
