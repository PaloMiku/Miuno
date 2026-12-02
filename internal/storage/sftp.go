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
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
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

func (s *SFTP) Put(ctx context.Context, key string, src io.ReadSeeker, _ Options) error {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer client.Close()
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
		if copyErr != nil {
			return mapSFTPError(ctx, copyErr)
		}
		return mapSFTPError(ctx, closeErr)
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
		stop()
		client.Close()
		return nil, Info{}, mapSFTPError(ctx, err)
	}
	stat, err := file.Stat()
	if err != nil {
		file.Close()
		stop()
		client.Close()
		return nil, Info{}, mapSFTPError(ctx, err)
	}
	return &sftpReadCloser{File: file, client: client, stop: stop}, Info{Size: stat.Size()}, nil
}

func (s *SFTP) Head(ctx context.Context, key string) (Info, error) {
	if err := validateKey(key); err != nil {
		return Info{}, err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return Info{}, err
	}
	defer stop()
	defer client.Close()
	stat, err := client.Stat(s.remotePath(key))
	if err != nil {
		return Info{}, mapSFTPError(ctx, err)
	}
	return Info{Size: stat.Size()}, nil
}

func (s *SFTP) Delete(ctx context.Context, key string) error {
	if err := validateKey(key); err != nil {
		return err
	}
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer client.Close()
	if err := client.Remove(s.remotePath(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return mapSFTPError(ctx, err)
	}
	return nil
}

func (s *SFTP) Health(ctx context.Context) error {
	client, stop, err := s.connect(ctx)
	if err != nil {
		return err
	}
	defer stop()
	defer client.Close()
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
		return nil, func() bool { return false }, mapNetworkError(ctx, err)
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
		conn.Close()
		return nil, func() bool { return false }, mapNetworkError(ctx, err)
	}
	_ = conn.SetDeadline(time.Time{})
	client := ssh.NewClient(sshConn, chans, reqs)
	sftpClient, err := sftp.NewClient(client)
	if err != nil {
		stop()
		client.Close()
		return nil, func() bool { return false }, mapNetworkError(ctx, err)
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
	if fileErr != nil {
		return fileErr
	}
	return clientErr
}

func mapSFTPError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	return mapNetworkError(ctx, err)
}

func mapNetworkError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var network net.Error
	if errors.As(err, &network) {
		return ErrConnection
	}
	return ErrOperation
}

var _ Store = (*SFTP)(nil)
