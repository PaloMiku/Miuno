/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package urlpreview

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

var bilibiliVideoPath = regexp.MustCompile(`^/video/(BV[0-9A-Za-z]{10}|av[0-9]+)/?$`)

func testBilibili(target *url.URL) bool {
	if target.Scheme != "https" && target.Scheme != "http" {
		return false
	}
	switch strings.ToLower(target.Hostname()) {
	case "www.bilibili.com", "m.bilibili.com", "bilibili.com":
		return bilibiliVideoPath.MatchString(target.Path)
	}
	return false
}

// Video pages can serve a verification challenge with a successful HTTP status.
// Use the video metadata and keep the ID as a usable title if it is unavailable.
func summarizeBilibili(ctx context.Context, f *fetcher, target *url.URL, opts Options) (*Result, error) {
	id := bilibiliVideoPath.FindStringSubmatch(target.Path)[1]
	result := &Result{
		Title:    pointer(id),
		Sitename: pointer("哔哩哔哩"),
		Player:   Player{Allow: []string{}},
	}
	query := "bvid=" + id
	if aid, ok := strings.CutPrefix(id, "av"); ok {
		query = "aid=" + aid
	}
	res, err := f.do(ctx, request{
		method:                http.MethodGet,
		url:                   "https://api.bilibili.com/x/web-interface/view?" + query,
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
		return result, nil
	}
	var video struct {
		Code int `json:"code"`
		Data struct {
			Title       string `json:"title"`
			Description string `json:"desc"`
			Picture     string `json:"pic"`
		} `json:"data"`
	}
	if json.Unmarshal(res.Body, &video) != nil || video.Code != 0 || trim(video.Data.Title) == "" {
		return result, nil
	}
	result.Title = pointer(clip(video.Data.Title, 100))
	if trim(video.Data.Description) != "" {
		result.Description = pointer(clip(video.Data.Description, 300))
	}
	if strings.HasPrefix(video.Data.Picture, "https://") || strings.HasPrefix(video.Data.Picture, "http://") {
		result.Thumbnail = pointer(video.Data.Picture)
	}
	return result, nil
}
