/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package storage

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	publicstorage "github.com/PaloMiku/miuno/pkg/storage"
)

type SFTPConfig struct {
	Address    string `json:"address"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"privateKey"`
	HostKey    string `json:"hostKey"`
	Root       string `json:"root"`
	Prefix     string `json:"prefix"`
}

type SFTP struct {
	config SFTPConfig
	addr   string
	key    ssh.PublicKey
	url    string
}

func NewSFTP(cfg SFTPConfig, publicBaseURL string) (*SFTP, error) {
	if strings.TrimSpace(cfg.Address) == "" || cfg.Port < 1 || cfg.Port > 65535 || strings.TrimSpace(cfg.Username) == "" {
		return nil, ErrConfig
	}
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(strings.TrimSpace(cfg.HostKey)))
	if err != nil || key == nil || len(options) != 0 || len(strings.TrimSpace(string(rest))) != 0 {
		return nil, ErrConfig
	}
	if cfg.Password == "" && cfg.PrivateKey == "" {
		return nil, ErrConfig
	}
	if cfg.Root == "" {
		cfg.Root = "."
	}
	if strings.HasPrefix(cfg.Root, "-") || strings.Contains(cfg.Root, "\\") {
		return nil, ErrConfig
	}
	return &SFTP{
		config: cfg, addr: net.JoinHostPort(cfg.Address, strconv.Itoa(cfg.Port)), key: key,
		url: strings.TrimRight(publicBaseURL, "/") + "/files/",
	}, nil
}

func (s *SFTP) Kind() string { return "sftp" }
func (s *SFTP) ID() string {
	return backendID(s.Kind(), s.addr+"\x00"+s.config.Username+"\x00"+string(s.key.Marshal())+"\x00"+path.Clean(s.config.Root)+"\x00"+strings.Trim(s.config.Prefix, "/"))
}
func (s *SFTP) Key(name string) string {
	prefix := strings.Trim(s.config.Prefix, "/")
	if prefix == "" {
		return name
	}
	return prefix + "/" + name
}
func (s *SFTP) URL(key string) string { return s.url + key }
func (*SFTP) Capabilities() publicstorage.Capabilities {
	return publicstorage.Capabilities{RangeRead: publicstorage.CapabilitySupported}
}

func (s *SFTP) Put(ctx context.Context, key string, src io.ReadSeeker, _ Options) (result error) {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err := closeSFTPConnection(stop, client); err != nil {
			result = errors.Join(result, mapSFTPError(ctx, err))
		}
	}()
	remote := s.remotePath(key)
	parent := path.Dir(remote)
	if err := client.MkdirAll(parent); err != nil {
		return mapSFTPError(ctx, err)
	}
	suffix, err := randomSuffix()
	if err != nil {
		return err
	}
	temp := path.Join(parent, ".miuno-"+suffix+".upload")
	file, err := client.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return mapSFTPError(ctx, err)
	}
	_, copyErr := io.Copy(file, contextReader{ctx: ctx, src: src})
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil {
		_ = client.Remove(temp)
		return mapSFTPError(ctx, errors.Join(copyErr, closeErr))
	}
	if err := client.Rename(temp, remote); err != nil {
		_ = client.Remove(temp)
		return mapSFTPError(ctx, err)
	}
	return nil
}

func (s *SFTP) Open(ctx context.Context, key string) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return nil, Info{}, err
	}
	file, err := client.Open(s.remotePath(key))
	if err != nil {
		return nil, Info{}, mapSFTPError(ctx, errors.Join(err, closeSFTPConnection(stop, client)))
	}
	stat, err := file.Stat()
	if err != nil {
		return nil, Info{}, mapSFTPError(ctx, errors.Join(err, file.Close(), closeSFTPConnection(stop, client)))
	}
	reader := &sftpReadCloser{File: file, client: client, stop: stop}
	return &mappedReadCloser{ReadCloser: reader, mapError: func(err error) error { return mapSFTPError(ctx, err) }}, Info{Size: stat.Size()}, nil
}

func (s *SFTP) OpenRange(ctx context.Context, key string, start, length int64) (io.ReadCloser, Info, error) {
	if err := validateKey(key); err != nil {
		return nil, Info{}, err
	}
	if !validRangeRequest(start, length) {
		return nil, Info{}, ErrRangeNotSatisfiable
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return nil, Info{}, err
	}
	file, err := client.Open(s.remotePath(key))
	if err != nil {
		return nil, Info{}, mapSFTPError(ctx, errors.Join(err, closeSFTPConnection(stop, client)))
	}
	stat, err := file.Stat()
	if err != nil {
		return nil, Info{}, mapSFTPError(ctx, errors.Join(err, file.Close(), closeSFTPConnection(stop, client)))
	}
	size := stat.Size()
	if start >= size || length > size-start {
		return nil, Info{}, errors.Join(ErrRangeNotSatisfiable, file.Close(), closeSFTPConnection(stop, client))
	}
	var head [512]byte
	n, readErr := file.ReadAt(head[:], 0)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		return nil, Info{}, mapSFTPError(ctx, errors.Join(readErr, file.Close(), closeSFTPConnection(stop, client)))
	}
	closer := &sftpReadCloser{File: file, client: client, stop: stop}
	return &mappedReadCloser{ReadCloser: readCloser{Reader: io.NewSectionReader(file, start, length), Closer: closer},
			mapError: func(err error) error { return mapSFTPError(ctx, err) }},
		Info{Size: size, ContentType: http.DetectContentType(head[:n])}, nil
}

func (s *SFTP) Head(ctx context.Context, key string) (info Info, result error) {
	if err := validateKey(key); err != nil {
		return Info{}, err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return Info{}, err
	}
	defer func() {
		if err := closeSFTPConnection(stop, client); err != nil {
			result = errors.Join(result, mapSFTPError(ctx, err))
		}
	}()
	stat, err := client.Stat(s.remotePath(key))
	if err != nil {
		return Info{}, mapSFTPError(ctx, err)
	}
	return Info{Size: stat.Size()}, nil
}

func (s *SFTP) Delete(ctx context.Context, key string) (result error) {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err := closeSFTPConnection(stop, client); err != nil {
			result = errors.Join(result, mapSFTPError(ctx, err))
		}
	}()
	if err := client.Remove(s.remotePath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return mapSFTPError(ctx, err)
	}
	return nil
}

func (s *SFTP) Health(ctx context.Context) (result error) {
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if err := closeSFTPConnection(stop, client); err != nil {
			result = errors.Join(result, mapSFTPError(ctx, err))
		}
	}()
	if _, err := client.Stat(path.Clean(s.config.Root)); err != nil {
		return mapSFTPError(ctx, err)
	}
	return nil
}

func (s *SFTP) connect(ctx context.Context) (*sftp.Client, func() bool, error) {
	auth := make([]ssh.AuthMethod, 0, 2)
	if s.config.Password != "" {
		auth = append(auth, ssh.Password(s.config.Password))
	}
	if s.config.PrivateKey != "" {
		signer, err := ssh.ParsePrivateKey([]byte(s.config.PrivateKey))
		if err != nil {
			return nil, func() bool { return false }, ErrConfig
		}
		auth = append(auth, ssh.PublicKeys(signer))
	}
	conn, err := (&net.Dialer{Timeout: 30 * time.Second}).DialContext(ctx, "tcp", s.addr)
	if err != nil {
		return nil, func() bool { return false }, mapNetworkError(ctx, "sftp", "connect", err)
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}
	sshConn, chans, reqs, err := ssh.NewClientConn(conn, s.addr, &ssh.ClientConfig{
		User: s.config.Username, Auth: auth, HostKeyCallback: ssh.FixedHostKey(s.key), Timeout: 30 * time.Second,
	})
	if err != nil {
		stop()
		return nil, func() bool { return false }, mapNetworkError(ctx, "sftp", "authenticate", errors.Join(err, conn.Close()))
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(sshConn, chans, reqs)
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		stop()
		return nil, func() bool { return false }, mapNetworkError(ctx, "sftp", "open session", errors.Join(err, client.Close()))
	}
	return sftpClient, stop, nil
}

func (s *SFTP) remotePath(key string) string {
	joined := path.Join(s.config.Root, strings.Trim(s.config.Prefix, "/"), key)
	if strings.HasPrefix(s.config.Root, "/") {
		return "/" + strings.TrimPrefix(joined, "/")
	}
	return joined
}

type sftpReadCloser struct {
	*sftp.File
	client *sftp.Client
	stop   func() bool
}

func (r *sftpReadCloser) Close() error {
	fileErr := r.File.Close()
	r.stop()
	clientErr := r.client.Close()
	return errors.Join(fileErr, clientErr)
}

func closeSFTPConnection(stop func() bool, client *sftp.Client) error {
	stop()
	return client.Close()
}

func mapSFTPError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var status *sftp.StatusError
	if errors.As(err, &status) {
		switch status.FxCode() {
		case sftp.ErrSSHFxNoSuchFile:
			return operationError("sftp", "storage operation", ErrNotFound, err)
		case sftp.ErrSSHFxPermissionDenied:
			return operationError("sftp", "storage operation", ErrAuth, err)
		case sftp.ErrSSHFxNoConnection, sftp.ErrSSHFxConnectionLost:
			return operationError("sftp", "storage operation", ErrConnection, err)
		case sftp.ErrSSHFxOpUnsupported:
			return operationError("sftp", "storage operation", ErrUnsupported, err)
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return operationError("sftp", "storage operation", ErrNotFound, err)
	}
	if errors.Is(err, os.ErrPermission) {
		return operationError("sftp", "storage operation", ErrAuth, err)
	}
	return mapNetworkError(ctx, "sftp", "storage operation", err)
}

func mapNetworkError(ctx context.Context, provider, operation string, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var network net.Error
	if errors.As(err, &network) {
		return operationError(provider, operation, ErrConnection, err)
	}
	return operationError(provider, operation, nil, err)
}

var _ Store = (*SFTP)(nil)
var _ publicstorage.RangeStore = (*SFTP)(nil)
var _ publicstorage.CapabilityReporter = (*SFTP)(nil)
