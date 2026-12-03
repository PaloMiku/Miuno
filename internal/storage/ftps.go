/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/textproto"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jlaffaye/ftp"

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

type FTPSConfig struct {
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Root     string `json:"root"`
	Prefix   string `json:"prefix"`
}

type FTPS struct {
	config FTPSConfig
	addr   string
	url    string
}

func NewFTPS(cfg FTPSConfig, publicBaseURL string) (*FTPS, error) {
	if strings.TrimSpace(cfg.Address) == "" || cfg.Port < 1 || cfg.Port > 65535 || strings.TrimSpace(cfg.Username) == "" {
		return nil, ErrConfig
	}
	if cfg.Root == "" {
		cfg.Root = "."
	}
	if strings.Contains(cfg.Root, "\\") || strings.HasPrefix(cfg.Root, "-") {
		return nil, ErrConfig
	}
	return &FTPS{
		config: cfg, addr: net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port)),
		url: strings.TrimRight(publicBaseURL, "/") + "/files/",
	}, nil
}

func (s *FTPS) Kind() string { return "ftps" }
func (s *FTPS) ID() string {
	return backendID(s.Kind(), s.addr+"\x00"+s.config.Username+"\x00"+path.Clean(s.config.Root)+"\x00"+strings.Trim(s.config.Prefix, "/"))
}
func (s *FTPS) Key(name string) string {
	prefix := strings.Trim(s.config.Prefix, "/")
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}
func (s *FTPS) URL(key string) string                  { return s.url + key }
func (*FTPS) Capabilities() publicstorage.Capabilities { return publicstorage.Capabilities{} }

func (s *FTPS) Put(ctx context.Context, key string, src io.ReadSeeker, _ Options) (result error) {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer func() { result = errors.Join(result, closeFTP(ctx, client)) }()
	remote := s.remotePath(key)
	if err := s.makeDirs(client, path.Dir(remote)); err != nil {
		return mapFTPError(ctx, err)
	}
	suffix, err := randomSuffix()
	if err != nil {
		return err
	}
	temp := path.Join(path.Dir(remote), ".miuno-"+suffix+".upload")
	if err := client.Stor(temp, contextReader{ctx: ctx, src: src}); err != nil {
		_ = client.Delete(temp)
		return mapFTPError(ctx, err)
	}
	if err := client.Rename(temp, remote); err != nil {
		_ = client.Delete(temp)
		return mapFTPError(ctx, err)
	}
	return nil
}

func (s *FTPS) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return nil, Info{}, err
	}
	entry, err := client.GetEntry(s.remotePath(key))
	if err != nil {
		stop()
		return nil, Info{}, errors.Join(mapFTPError(ctx, err), closeFTP(ctx, client))
	}
	response, err := client.Retr(s.remotePath(key))
	if err != nil {
		stop()
		return nil, Info{}, errors.Join(mapFTPError(ctx, err), closeFTP(ctx, client))
	}
	reader := &ftpsReadCloser{Response: response, client: client, stop: stop}
	return &mappedReadCloser{ReadCloser: reader, mapError: func(err error) error { return mapFTPError(ctx, err) }}, Info{Size: int64(entry.Size)}, nil
}

func (s *FTPS) Head(ctx context.Context, key string) (info Info, result error) {
	if err := validateKey(key); err != nil {
		return Info{}, err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return Info{}, err
	}
	defer stop()
	defer func() { result = errors.Join(result, closeFTP(ctx, client)) }()
	entry, err := client.GetEntry(s.remotePath(key))
	if err != nil {
		return Info{}, mapFTPError(ctx, err)
	}
	return Info{Size: int64(entry.Size)}, nil
}

func (s *FTPS) Delete(ctx context.Context, key string) (result error) {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer func() { result = errors.Join(result, closeFTP(ctx, client)) }()
	if err := client.Delete(s.remotePath(key)); err != nil {
		mapped := mapFTPError(ctx, err)
		if errors.Is(mapped, ErrNotFound) {
			return nil
		}
		return mapped
	}
	return nil
}

func (s *FTPS) Health(ctx context.Context) (result error) {
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer func() { result = errors.Join(result, closeFTP(ctx, client)) }()
	if err := client.ChangeDir(s.config.Root); err != nil {
		return mapFTPError(ctx, err)
	}
	return nil
}

func (s *FTPS) connect(ctx context.Context) (*ftp.ServerConn, func() bool, error) {
	connections := &ftpConnections{open: make(map[net.Conn]struct{})}
	dialer := &net.Dialer{Timeout: 30 * time.Second}
	stop := context.AfterFunc(ctx, connections.closeAll)
	dial := func(network, address string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		tracked := connections.track(conn)
		if err := ctx.Err(); err != nil {
			_ = tracked.Close()
			return nil, err
		}
		return tracked, nil
	}
	client, err := ftp.Dial(s.addr,
		ftp.DialWithContext(ctx),
		ftp.DialWithTimeout(30*time.Second),
		ftp.DialWithExplicitTLS(&tls.Config{ServerName: s.config.Address, MinVersion: tls.VersionTLS12}),
		ftp.DialWithTrustPasvIP(false),
		ftp.DialWithDialFunc(dial),
	)
	if err != nil {
		stop()
		connections.closeAll()
		return nil, func() bool { return false }, mapNetworkError(ctx, "ftps", "connect", err)
	}
	if err := client.Login(s.config.Username, s.config.Password); err != nil {
		stop()
		return nil, func() bool { return false }, errors.Join(mapFTPError(ctx, err), closeFTP(ctx, client))
	}
	return client, stop, nil
}

func (s *FTPS) remotePath(key string) string {
	return path.Join(s.config.Root, strings.Trim(s.config.Prefix, "/"), key)
}

func (s *FTPS) makeDirs(client *ftp.ServerConn, target string) (result error) {
	target = path.Clean(target)
	if target == "." || target == "/" || target == "" {
		return nil
	}
	working, err := client.CurrentDir()
	if err != nil {
		return err
	}
	defer func() {
		result = errors.Join(result, client.ChangeDir(working))
	}()
	if !path.IsAbs(target) {
		target = path.Join(working, target)
	}
	current := "/"
	for _, part := range strings.Split(strings.Trim(target, "/"), "/") {
		current = path.Join(current, part)
		if err := client.ChangeDir(current); err != nil {
			if err := client.MakeDir(current); err != nil {
				return err
			}
			if err := client.ChangeDir(current); err != nil {
				return err
			}
		}
	}
	return nil
}

type ftpConnections struct {
	mu     sync.Mutex
	open   map[net.Conn]struct{}
	closed bool
}

func (s *ftpConnections) track(conn net.Conn) net.Conn {
	tracked := &trackedFTPConn{Conn: conn, owner: s}
	s.mu.Lock()
	closed := s.closed
	if !closed {
		s.open[tracked] = struct{}{}
	}
	s.mu.Unlock()
	if closed {
		_ = tracked.Close()
	}
	return tracked
}

func (s *ftpConnections) remove(conn net.Conn) {
	s.mu.Lock()
	s.closed = true
	delete(s.open, conn)
	s.mu.Unlock()
}

func (s *ftpConnections) closeAll() {
	s.mu.Lock()
	connections := make([]net.Conn, 0, len(s.open))
	for conn := range s.open {
		connections = append(connections, conn)
	}
	s.mu.Unlock()
	for _, conn := range connections {
		_ = conn.Close()
	}
}

type trackedFTPConn struct {
	net.Conn
	owner *ftpConnections
	once  sync.Once
}

func (c *trackedFTPConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(func() { c.owner.remove(c) })
	return err
}

type ftpsReadCloser struct {
	*ftp.Response
	client *ftp.ServerConn
	stop   func() bool
}

func (r *ftpsReadCloser) Close() error {
	responseErr := r.Response.Close()
	r.stop()
	quitErr := r.client.Quit()
	return errors.Join(responseErr, quitErr)
}

func closeFTP(ctx context.Context, client *ftp.ServerConn) error {
	if err := client.Quit(); err != nil {
		return mapFTPError(ctx, err)
	}
	return nil
}

func mapFTPError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var response *textproto.Error
	if errors.As(err, &response) {
		switch response.Code {
		case 530, 532:
			return operationError("ftps", "storage operation", ErrAuth, err)
		case 552:
			return operationError("ftps", "storage operation", ErrQuotaExceeded, err)
		case 421, 425, 426, 450, 451, 452:
			return operationError("ftps", "storage operation", ErrConnection, err)
		default:
			// FTP 550 is deliberately left unclassified: the protocol uses it
			// for both missing files and access denial.
			return operationError("ftps", "storage operation", nil, err)
		}
	}
	var network net.Error
	if errors.As(err, &network) {
		return operationError("ftps", "storage operation", ErrConnection, err)
	}
	return operationError("ftps", "storage operation", nil, err)
}

var _ Store = (*FTPS)(nil)
var _ publicstorage.CapabilityReporter = (*FTPS)(nil)
