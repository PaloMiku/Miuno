/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package objectstorage keeps the files of the drive outside of the instance.
//
// The upstream backend keeps them in an object storage that speaks the
// protocol of the Amazon Web Services, and it signs its requests with the
// signature of the fourth version of the Amazon Web Services. The port writes
// the signature itself, for it needs no library of its own.
package objectstorage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/semaphore"
)

// The limits of the requests of the object storage.
const (
	// requestTimeout is the time a request may take.
	requestTimeout = 10 * time.Minute
)

// Config describes the object storage of the instance.
//
// The fields are the ones of the upstream meta table, and they hold the same
// things.
type Config struct {
	// UseSSL tells whether the connection to the object storage is encrypted.
	UseSSL bool
	// Endpoint is the address of the object storage.
	//
	// An empty text means the object storage of the Amazon Web Services.
	//
	// The rules are the ones of the upstream S3Service.getS3Client, which
	// names no port in the address of the object storage. The port of the
	// settings is the port of the address the files are served at.
	Endpoint string
	// Region is the region the bucket lives in.
	Region string
	// AccessKey is the name of the account of the object storage.
	AccessKey string
	// SecretKey is the key of the account of the object storage.
	SecretKey string
	// Port is the port of the object storage.
	//
	// The rules are the ones of the upstream DriveService.save, which names
	// the port in the address the files are served at.
	Port int
	// Bucket is the name of the bucket the files live in.
	Bucket string
	// Prefix is the folder of the bucket the files live in.
	Prefix string
	// BaseURL is the address the files are served at.
	BaseURL string
	// SetPublicRead tells the object storage to let everybody read the files.
	SetPublicRead bool
	// ForcePathStyle tells the object storage to name the bucket in the path
	// of the address and not in the name of it.
	ForcePathStyle bool
}

// Client writes the files of the drive into the object storage.
//
// The rules are the ones of the upstream S3Service.
type Client struct {
	// cfg holds the settings of the object storage.
	cfg Config
	// region is the region the bucket lives in.
	region string
	// http is the client that carries the requests.
	http *http.Client
	// now tells the time of the requests.
	now func() time.Time
}

// New returns a Client that works on the object storage of the given
// settings.
//
// The region of the bucket is needed to sign the requests, and the
// administration may leave it empty. The rules are then the ones of the
// library of the Amazon Web Services, which takes the region of the
// environment of the instance.
func New(cfg Config) (*Client, error) {
	region := cfg.Region
	if region == "" {
		region = os.Getenv("AWS_REGION")
	}
	if region == "" {
		region = os.Getenv("AWS_DEFAULT_REGION")
	}
	if region == "" {
		return nil, fmt.Errorf("objectstorage: the region of the object storage is not set")
	}

	return &Client{
		cfg:    cfg,
		region: region,
		http:   &http.Client{Transport: sharedTransport, Timeout: requestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		now:    time.Now,
	}, nil
}

// sharedTransport carries every request of every client.
//
// The clients of the Drive are built per operation, and the transport of the
// standard library keeps two idle connections per host. Under concurrency the
// rest of the connections are closed after every request, so a client of its
// own would not help; one transport with a pool sized for the queue keeps the
// connections of a busy instance open.
var sharedTransport = func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 256
	transport.MaxIdleConnsPerHost = 64
	transport.IdleConnTimeout = 90 * time.Second
	return transport
}()

// BaseURL returns the address the files of the drive are served at.
//
// The rules are the ones of the upstream DriveService.save: the
// administration may name the address itself, and the address of the object
// storage and the name of the bucket are the address of the files otherwise.
func (c *Client) BaseURL() string {
	if c.cfg.BaseURL != "" {
		return strings.TrimSuffix(c.cfg.BaseURL, "/")
	}

	scheme := "http"
	if c.cfg.UseSSL {
		scheme = "https"
	}

	host := c.cfg.Endpoint
	if c.cfg.Port != 0 {
		host += ":" + strconv.Itoa(c.cfg.Port)
	}
	if host == "" {
		// The object storage of the Amazon Web Services, whose address is
		// always encrypted.
		scheme = "https"
		host = "s3." + c.region + ".amazonaws.com"
	}

	return scheme + "://" + host + "/" + c.bucket()
}

// Key returns the key of a file in the bucket.
//
// The rules are the ones of the upstream DriveService.save, which puts the
// files of the drive in a folder of the bucket when the administration names
// one.
func (c *Client) Key(name string) string {
	if c.cfg.Prefix == "" {
		return name
	}
	return c.cfg.Prefix + "/" + name
}

// ObjectOptions describes an object of the bucket.
type ObjectOptions struct {
	// ContentType is the kind of the contents of the object.
	ContentType string
	// ContentDisposition names the object.
	ContentDisposition string
	// CacheControl tells the browser how long it may keep the object.
	CacheControl string
	// PublicRead tells the object storage to let everybody read the object.
	PublicRead bool
}

// PutObject writes an object into the bucket.
//
// The rules are the ones of the upstream S3Service.upload and the upstream
// DriveService.upload: the object holds the kind of its contents, the name of
// the file, and a cache that lives as long as the object.
//
// The contents are read twice, for the signature of the request needs the hash
// of them and the request needs the contents themselves.
func (c *Client) PutObject(ctx context.Context, key string, contents io.ReadSeeker, opts ObjectOptions) error {
	size, err := contents.Seek(0, io.SeekEnd)
	if err != nil {
		return fmt.Errorf("objectstorage: look up the size of the object %s: %w", key, err)
	}
	if _, err := contents.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("objectstorage: rewind the contents of the object %s: %w", key, err)
	}

	// The upstream backend puts the object with the library of the Amazon
	// Web Services, which cuts an object that is bigger than a part into
	// parts and writes them one at a time. A part of the library is eight
	// megabytes, and the port names the same size.
	if size > multipartPartSize {
		return c.putMultipart(ctx, key, contents, size, opts)
	}

	hash := sha256.New()
	if _, err := io.Copy(hash, contextReader{ctx, contents}); err != nil {
		return fmt.Errorf("objectstorage: hash the contents of the object %s: %w", key, err)
	}
	if _, err := contents.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("objectstorage: rewind the contents of the object %s: %w", key, err)
	}

	var body io.Reader = contents
	if size == 0 {
		body = http.NoBody
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, c.objectURL(key).String(), body)
	if err != nil {
		return fmt.Errorf("objectstorage: build the request of the object %s: %w", key, err)
	}
	req.ContentLength = size

	objectHeaders(req, opts)
	req.Header.Set("If-None-Match", "*")

	signed := []string{"If-None-Match", "Content-Type", "Content-Disposition", "Cache-Control", "X-Amz-Acl"}
	if err := c.signer().sign(req, hex.EncodeToString(hash.Sum(nil)), signed); err != nil {
		return fmt.Errorf("objectstorage: sign the request of the object %s: %w", key, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("objectstorage: write the object %s: %w", key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return StatusError(resp.StatusCode)
	}
	return nil
}

// multipartPartSize is the size of a part of an object of the object storage.
//
// The value is the one the upstream backend gives to the upload of the library
// of the Amazon Web Services, which is eight megabytes.
const multipartPartSize = 8 * 1024 * 1024

// multipartConcurrency is the number of parts a multipart upload keeps in
// flight.
//
// The library of the Amazon Web Services uploads five parts at once. Each part
// holds its own buffer, so the memory of an upload is bounded by this number
// times the part size instead of by the size of the object.
const multipartConcurrency = 4

// multipartBudgetBytes is the number of the bytes all multipart uploads of the
// instance may hold in memory at once.
//
// A part is buffered whole before it is sent. Per-upload concurrency alone
// bounds one upload, not the instance: sixteen uploads of a part apiece hold
// half a gigabyte when every one of them is allowed four parts. The budget is
// shared by every client, because a client is built per operation, and an
// upload that cannot take its room waits for another to finish or for its
// request to be canceled.
const multipartBudgetBytes = 256 * 1024 * 1024

// multipartBudget is the room of the part buffers of the whole instance.
var multipartBudget = semaphore.NewWeighted(multipartBudgetBytes)

// multipartWait reports how many parts waited for the budget, how long they
// waited and how many parts took the budget.
var multipartWait struct {
	parts   atomic.Int64
	waited  atomic.Int64
	blocked atomic.Int64
}

// UploadBudgetStats reports the use of the memory budget of the multipart
// uploads: how many part buffers the uploads took, how long they waited for
// one and how many waits were not immediate.
func UploadBudgetStats() (parts int64, waited time.Duration, blocked int64) {
	return multipartWait.parts.Load(), time.Duration(multipartWait.waited.Load()), multipartWait.blocked.Load()
}

// multipartPart is one part of a multipart upload.
type multipartPart struct {
	number int
	etag   string
}

// putMultipart writes an object that is bigger than a part into the object
// storage.
//
// The rules are the ones of the multipart upload of the protocol of the Amazon
// Web Services: the upload is started, the parts are written, and the upload
// is completed with the list of the parts. An upload that fails is given up,
// so that the parts do not stay in the bucket.
//
// The parts are read one at a time from the contents and written by a bounded
// set of workers. A round trip to the provider then overlaps the next part
// instead of following it, and the memory stays bounded by the number of
// workers times the part size.
func (c *Client) putMultipart(ctx context.Context, key string, contents io.ReadSeeker, size int64, opts ObjectOptions) (err error) {
	uploadID, err := c.startMultipart(ctx, key, opts)
	if err != nil {
		return err
	}

	done := false
	defer func() {
		if !done {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = c.abortMultipart(cleanup, key, uploadID)
		}
	}()

	type partResult struct {
		number int
		etag   string
		err    error
	}
	count := (size + multipartPartSize - 1) / multipartPartSize
	slots := make(chan struct{}, multipartConcurrency)
	results := make(chan partResult, count)
	var workers sync.WaitGroup
	// The workers finish before the upload is given up, so no part is written
	// after the abort.
	defer workers.Wait()

	remaining := size
	for number := 1; remaining > 0; number++ {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}

		length := int64(multipartPartSize)
		if remaining < length {
			length = remaining
		}
		// The budget is taken before the buffer is allocated, so the parts
		// that wait hold no memory.
		if err := acquirePart(ctx, length); err != nil {
			<-slots
			return err
		}
		part := make([]byte, length)
		if _, err := io.ReadFull(contextReader{ctx, contents}, part); err != nil {
			multipartBudget.Release(length)
			<-slots
			return fmt.Errorf("objectstorage: read the part %d of the object %s: %w", number, key, err)
		}
		remaining -= length

		workers.Add(1)
		go func(number int, part []byte) {
			defer workers.Done()
			defer multipartBudget.Release(int64(len(part)))
			etag, err := c.writePart(ctx, key, uploadID, number, part)
			<-slots
			results <- partResult{number: number, etag: etag, err: err}
		}(number, part)
	}
	workers.Wait()
	close(results)

	parts := make([]multipartPart, 0, count)
	var firstErr error
	for result := range results {
		if result.err != nil {
			if firstErr == nil {
				firstErr = result.err
			}
			continue
		}
		parts = append(parts, multipartPart{number: result.number, etag: result.etag})
	}
	if firstErr != nil {
		return firstErr
	}

	sort.Slice(parts, func(i, j int) bool { return parts[i].number < parts[j].number })
	if err := c.completeMultipart(ctx, key, uploadID, parts); err != nil {
		return err
	}
	done = true
	return nil
}

// partWaitThreshold is the pause after which a part is counted as blocked.
const partWaitThreshold = time.Millisecond

// acquirePart takes the room of a part buffer from the budget of the instance.
//
// The wait is cancellable: an upload whose request goes away while it waits
// for room leaves without a buffer.
func acquirePart(ctx context.Context, length int64) error {
	start := time.Now()
	err := multipartBudget.Acquire(ctx, length)
	waited := time.Since(start)
	if waited > partWaitThreshold {
		multipartWait.waited.Add(int64(waited))
		multipartWait.blocked.Add(1)
	}
	if err != nil {
		return fmt.Errorf("objectstorage: wait for the memory of a part: %w", err)
	}
	multipartWait.parts.Add(1)
	return nil
}

// startMultipart starts a multipart upload and answers with its identifier.
func (c *Client) startMultipart(ctx context.Context, key string, opts ObjectOptions) (string, error) {
	target := c.objectURL(key)
	query := target.Query()
	query.Set("uploads", "")
	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), nil)
	if err != nil {
		return "", fmt.Errorf("objectstorage: build the start of the upload of %s: %w", key, err)
	}

	objectHeaders(req, opts)

	signed := []string{"Content-Type", "Content-Disposition", "Cache-Control", "X-Amz-Acl"}
	if err := c.signer().sign(req, emptyPayloadHash, signed); err != nil {
		return "", fmt.Errorf("objectstorage: sign the start of the upload of %s: %w", key, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("objectstorage: start the upload of %s: %w", key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", StatusError(resp.StatusCode)
	}

	var result struct {
		UploadID string `xml:"UploadId"`
	}
	if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("objectstorage: read the start of the upload of %s: %w", key, err)
	}
	if result.UploadID == "" {
		return "", fmt.Errorf("objectstorage: the start of the upload of %s named no upload", key)
	}

	return result.UploadID, nil
}

// writePart writes one part of an object and answers with the tag of it.
func (c *Client) writePart(ctx context.Context, key, uploadID string, number int, contents []byte) (string, error) {
	target := c.objectURL(key)
	query := target.Query()
	query.Set("partNumber", strconv.Itoa(number))
	query.Set("uploadId", uploadID)
	target.RawQuery = query.Encode()

	hash := sha256.Sum256(contents)

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, target.String(), bytes.NewReader(contents))
	if err != nil {
		return "", fmt.Errorf("objectstorage: build the part %d of %s: %w", number, key, err)
	}
	req.ContentLength = int64(len(contents))

	if err := c.signer().sign(req, hex.EncodeToString(hash[:]), nil); err != nil {
		return "", fmt.Errorf("objectstorage: sign the part %d of %s: %w", number, key, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("objectstorage: write the part %d of %s: %w", number, key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", StatusError(resp.StatusCode)
	}

	etag := resp.Header.Get("ETag")
	if etag == "" {
		return "", fmt.Errorf("objectstorage: the part %d of %s came back with no tag", number, key)
	}
	return etag, nil
}

// completeMultipart completes a multipart upload with the list of its parts.
func (c *Client) completeMultipart(ctx context.Context, key, uploadID string, parts []multipartPart) error {
	body := struct {
		XMLName xml.Name `xml:"CompleteMultipartUpload"`
		Parts   []struct {
			Number int    `xml:"PartNumber"`
			ETag   string `xml:"ETag"`
		} `xml:"Part"`
	}{}
	for _, part := range parts {
		body.Parts = append(body.Parts, struct {
			Number int    `xml:"PartNumber"`
			ETag   string `xml:"ETag"`
		}{Number: part.number, ETag: part.etag})
	}

	contents, err := xml.Marshal(body)
	if err != nil {
		return fmt.Errorf("objectstorage: write the end of the upload of %s: %w", key, err)
	}

	target := c.objectURL(key)
	query := target.Query()
	query.Set("uploadId", uploadID)
	target.RawQuery = query.Encode()

	hash := sha256.Sum256(contents)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.String(), bytes.NewReader(contents))
	if err != nil {
		return fmt.Errorf("objectstorage: build the end of the upload of %s: %w", key, err)
	}
	req.ContentLength = int64(len(contents))
	req.Header.Set("Content-Type", "application/xml")
	req.Header.Set("If-None-Match", "*")

	if err := c.signer().sign(req, hex.EncodeToString(hash[:]), []string{"Content-Type", "If-None-Match"}); err != nil {
		return fmt.Errorf("objectstorage: sign the end of the upload of %s: %w", key, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("objectstorage: end the upload of %s: %w", key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return StatusError(resp.StatusCode)
	}
	// S3 can send an Error XML document after sending the HTTP 200 header.
	var result struct{ XMLName xml.Name }
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&result); err != nil {
		return fmt.Errorf("objectstorage: read multipart completion: %w", err)
	}
	if result.XMLName.Local != "CompleteMultipartUploadResult" {
		return fmt.Errorf("objectstorage: multipart completion was not confirmed")
	}
	return nil
}

// abortMultipart gives up a multipart upload.
func (c *Client) abortMultipart(ctx context.Context, key, uploadID string) error {
	target := c.objectURL(key)
	query := target.Query()
	query.Set("uploadId", uploadID)
	target.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, target.String(), nil)
	if err != nil {
		return err
	}
	if err := c.signer().sign(req, emptyPayloadHash, nil); err != nil {
		return err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return nil
}

// objectHeaders writes the headers of an object into a request.
func objectHeaders(req *http.Request, opts ObjectOptions) {
	if opts.ContentType != "" {
		req.Header.Set("Content-Type", opts.ContentType)
	}
	if opts.ContentDisposition != "" {
		req.Header.Set("Content-Disposition", opts.ContentDisposition)
	}
	if opts.CacheControl != "" {
		req.Header.Set("Cache-Control", opts.CacheControl)
	}
	if opts.PublicRead {
		req.Header.Set("X-Amz-Acl", "public-read")
	}
}

// DeleteObject throws an object of the bucket away.
//
// The rules are the ones of the upstream S3Service.delete.
func (c *Client) DeleteObject(ctx context.Context, key string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.objectURL(key).String(), nil)
	if err != nil {
		return fmt.Errorf("objectstorage: build the request of the object %s: %w", key, err)
	}

	if err := c.signer().sign(req, emptyPayloadHash, nil); err != nil {
		return fmt.Errorf("objectstorage: sign the request of the object %s: %w", key, err)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("objectstorage: delete the object %s: %w", key, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return StatusError(resp.StatusCode)
	}
	return nil
}

// objectURL returns the address of an object.
//
// The rules are the ones of the upstream S3Service.getS3Client: the object
// storage of the Amazon Web Services names the bucket in the name of the
// address, and the object storage of the administration names the bucket in
// the path of the address when the administration asks for the style of the
// path.
func (c *Client) objectURL(key string) *url.URL {
	scheme := "http"
	if c.cfg.UseSSL {
		scheme = "https"
	}

	host := c.cfg.Endpoint
	path := "/" + c.bucket()

	switch {
	case c.cfg.Endpoint == "":
		// The object storage of the Amazon Web Services, whose address is
		// always encrypted.
		scheme = "https"
		host = "s3." + c.region + ".amazonaws.com"
		if !c.cfg.ForcePathStyle {
			host = c.bucket() + "." + host
			path = ""
		}
	case !c.cfg.ForcePathStyle:
		host = c.bucket() + "." + c.cfg.Endpoint
		path = ""
	}

	if key != "" {
		path += "/" + key
	}
	return &url.URL{
		Scheme: scheme,
		Host:   host,
		Path:   path,
	}
}

// bucket returns the name of the bucket the files live in.
func (c *Client) bucket() string {
	return c.cfg.Bucket
}

// signer returns the signer of the requests of the object storage.
func (c *Client) signer() signer {
	return signer{
		accessKey: c.cfg.AccessKey,
		secretKey: c.cfg.SecretKey,
		region:    c.region,
		now:       c.now,
	}
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}
