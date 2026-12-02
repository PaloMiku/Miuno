/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

type WebDAVConfig struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	Root     string `json:"root"`
	Prefix   string `json:"prefix"`
}

type WebDAV struct {
	client *http.Client
	base   *url.URL
	root   string
	prefix string
	user   string
	pass   string
	url    string
}

func NewWebDAV(cfg WebDAVConfig, publicBaseURL string) (*WebDAV, error) {
	base, err := url.Parse(strings.TrimSpace(cfg.URL))
	if err != nil || base.Scheme != "https" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, ErrConfig
	}
	root := cleanRemoteRoot(cfg.Root)
	if root == "" {
		return nil, ErrConfig
	}
	if root == "/" {
		root = ""
	}
	return &WebDAV{
		client: &http.Client{
			Transport: &http.Transport{TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second},
			CheckRedirect: func(request *http.Request, via []*http.Request) error {
				if request.URL.Scheme != "https" || !strings.EqualFold(request.URL.Host, base.Host) || len(via) >= 10 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		}, base: base, root: root,
		prefix: strings.Trim(cfg.Prefix, "/"), user: cfg.Username, pass: cfg.Password,
		url: strings.TrimRight(publicBaseURL, "/") + "/files/",
	}, nil
}

func (s *WebDAV) Kind() string { return "webdav" }
func (s *WebDAV) ID() string {
	return backendID(s.Kind(), s.base.String()+"\x00"+s.root+"\x00"+s.user+"\x00"+s.prefix)
}
func (s *WebDAV) Key(name string) string {
	if s.prefix == "" {
		return name
	}
	return s.prefix + "/" + name
}
func (s *WebDAV) URL(key string) string { return s.url + key }

func (s *WebDAV) Put(ctx context.Context, key string, src io.ReadSeeker, opts Options) error {
	if err := validateKey(key); err != nil {
		return err
	}
	target, err := s.objectURL(key)
	if err != nil {
		return err
	}
	if err := s.makeCollections(ctx, path.Dir(target.Path)); err != nil {
		return err
	}
	suffix, err := randomSuffix()
	if err != nil {
		return err
	}
	temp := *target
	temp.Path = path.Join(path.Dir(target.Path), ".miuno-"+suffix+".upload")
	temp.RawPath = ""
	if err := s.requestBody(ctx, "PUT", &temp, src, opts); err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, "MOVE", temp.String(), nil)
	if err != nil {
		_ = s.remove(ctx, &temp)
		return ErrConfig
	}
	request.Header.Set("Destination", target.String())
	request.Header.Set("Overwrite", "T")
	response, err := s.do(request)
	if err != nil {
		_ = s.remove(ctx, &temp)
		return err
	}
	response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		_ = s.remove(ctx, &temp)
		return webdavStatus(response.StatusCode)
	}
	return nil
}

func (s *WebDAV) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	target, err := s.objectURL(key)
	if err != nil {
		return nil, Info{}, err
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	response, err := s.do(request)
	if err != nil {
		return nil, Info{}, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		return nil, Info{}, webdavStatus(response.StatusCode)
	}
	return response.Body, Info{Size: response.ContentLength, ContentType: response.Header.Get("Content-Type")}, nil
}

func (s *WebDAV) Head(ctx context.Context, key string) (Info, error) {
	if err := validateKey(key); err != nil {
		return Info{}, err
	}
	target, err := s.objectURL(key)
	if err != nil {
		return Info{}, err
	}
	request, _ := http.NewRequestWithContext(ctx, http.MethodHead, target.String(), nil)
	response, err := s.do(request)
	if err != nil {
		return Info{}, err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Info{}, webdavStatus(response.StatusCode)
	}
	return Info{Size: response.ContentLength, ContentType: response.Header.Get("Content-Type")}, nil
}

func (s *WebDAV) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	target, err := s.objectURL(key)
	if err != nil {
		return err
	}
	return s.remove(ctx, target)
}

func (s *WebDAV) Health(ctx context.Context) error {
	target := *s.base
	target.Path = path.Join(s.base.Path, "/", s.root)
	request, _ := http.NewRequestWithContext(ctx, "PROPFIND", target.String(), nil)
	request.Header.Set("Depth", "0")
	response, err := s.do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return webdavStatus(response.StatusCode)
	}
	return nil
}

func (s *WebDAV) requestBody(ctx context.Context, method string, target *url.URL, body io.Reader, opts Options) error {
	request, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return ErrConfig
	}
	if seeker, ok := body.(io.Seeker); ok {
		position, err := seeker.Seek(0, io.SeekCurrent)
		if err != nil {
			return ErrOperation
		}
		end, err := seeker.Seek(0, io.SeekEnd)
		_, restoreErr := seeker.Seek(position, io.SeekStart)
		if err != nil || restoreErr != nil || end < position {
			return ErrOperation
		}
		request.ContentLength = end - position
	}
	if opts.ContentType != "" {
		request.Header.Set("Content-Type", opts.ContentType)
	}
	if opts.ContentDisposition != "" {
		request.Header.Set("Content-Disposition", opts.ContentDisposition)
	}
	if opts.CacheControl != "" {
		request.Header.Set("Cache-Control", opts.CacheControl)
	}
	response, err := s.do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return webdavStatus(response.StatusCode)
	}
	return nil
}

func (s *WebDAV) makeCollections(ctx context.Context, target string) error {
	if target == "." || target == "/" || target == "" {
		return nil
	}
	current := "/"
	for _, part := range strings.Split(strings.Trim(target, "/"), "/") {
		current = path.Join(current, part)
		u := *s.base
		u.Path = current
		request, _ := http.NewRequestWithContext(ctx, "MKCOL", u.String(), nil)
		response, err := s.do(request)
		if err != nil {
			return err
		}
		response.Body.Close()
		if response.StatusCode >= 200 && response.StatusCode < 300 || response.StatusCode == http.StatusMethodNotAllowed {
			continue
		}
		return webdavStatus(response.StatusCode)
	}
	return nil
}

func (s *WebDAV) remove(ctx context.Context, target *url.URL) error {
	request, _ := http.NewRequestWithContext(ctx, http.MethodDelete, target.String(), nil)
	response, err := s.do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return webdavStatus(response.StatusCode)
	}
	return nil
}

func (s *WebDAV) objectURL(key string) (*url.URL, error) {
	target := *s.base
	target.Path = path.Join("/", s.base.Path, s.root, key)
	target.RawPath = ""
	return &target, nil
}

func (s *WebDAV) do(request *http.Request) (*http.Response, error) {
	if s.user != "" {
		request.SetBasicAuth(s.user, s.pass)
	}
	response, err := s.client.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return nil, err
		}
		var network net.Error
		if errors.As(err, &network) {
			return nil, ErrConnection
		}
		return nil, ErrOperation
	}
	return response, nil
}

func webdavStatus(status int) error {
	switch status {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrAuth
	default:
		return fmt.Errorf("%w: WebDAV returned HTTP %d", ErrOperation, status)
	}
}

func cleanRemoteRoot(value string) string {
	cleaned := path.Clean("/" + strings.TrimSpace(value))
	if cleaned == "/.." || strings.HasPrefix(cleaned, "/../") {
		return ""
	}
	return cleaned
}

var _ Store = (*WebDAV)(nil)
