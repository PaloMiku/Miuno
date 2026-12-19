/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package sensitivedetect asks the service of the instance whether the
// pictures of the drive are sensitive.
//
// The upstream backend sends the pictures of the drive to a service of its own,
// which guesses whether they hold something sensitive, and it reads the answer
// of that service. The port sends them the same way, with the same shape of the
// request and with the same shape of the answer.
package sensitivedetect

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// The path of the endpoint of the service that tells.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// asks the service at this path.
const detectImagesPath = "v1/detect-images"

// maxAnswerBytes bounds the answer of the service that is read into memory.
const maxAnswerBytes = 1 << 20

// The threshold of the pictures that hold something porn.
//
// The rules are the ones of the upstream FileInfoService, which holds this
// threshold of its own.
const pornThreshold = 0.75

// The names of the classes that the service guesses.
//
// The rules are the ones of the upstream FileInfoService, which judges a
// picture sensitive when the service is sure of one of these classes.
const (
	classSexy   = "Sexy"
	classHentai = "Hentai"
	classPorn   = "Porn"
)

// Prediction is the guess of the service about a picture.
type Prediction struct {
	// ClassName is the name of the class of the guess.
	ClassName string
	// Probability is how sure the service is of the guess.
	Probability float64
}

// Settings holds the settings of the detection.
//
// The rules are the ones of the upstream settings of the instance.
type Settings struct {
	// Mode tells which accounts the instance asks about.
	//
	// It is `none` when the instance asks about none, `all` when it asks about
	// every account, `local` when it asks about the accounts of the instance
	// and `remote` when it asks about the accounts of the other instances.
	Mode string
	// Sensitivity tells how eager the instance is to mark a picture sensitive.
	//
	// It is `medium`, `low`, `high`, `veryLow` or `veryHigh`.
	Sensitivity string
	// APIURL is the address of the service that tells.
	APIURL string
	// APIKey is the key the instance shows to the service.
	APIKey string
	// Timeout is the time the instance waits for the service.
	Timeout time.Duration
	// MaxImagesPerRequest is the number of the pictures the instance sends to
	// the service at once.
	MaxImagesPerRequest int
}

// Threshold returns the threshold of the pictures that are sensitive.
//
// The rules are the ones of the upstream DriveService, which asks for the
// pictures of the drive with a threshold that lies lower the more eager the
// instance is.
func (s Settings) Threshold() float64 {
	switch s.Sensitivity {
	case "veryHigh":
		return 0.1
	case "high":
		return 0.3
	case "low":
		return 0.7
	case "veryLow":
		return 0.9
	}

	return 0.5
}

// Enabled reports whether the instance asks the service at all.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// asks nothing when the instance names no service.
func (s Settings) Enabled() bool {
	return strings.TrimSpace(s.APIURL) != ""
}

// Client asks the service of the instance about the pictures.
type Client struct {
	settings Settings
	client   *http.Client
}

// NewClient returns a client that asks the service of the given settings.
func NewClient(settings Settings) *Client {
	timeout := settings.Timeout
	if timeout <= 0 {
		timeout = time.Minute
	}

	return &Client{
		settings: settings,
		client:   &http.Client{Timeout: timeout},
	}
}

// Detect asks the service about the pictures.
//
// It returns the guesses of the service about every picture, in the order of
// the pictures. A picture the service knows nothing about has no guesses.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// sends the pictures in pieces of the size the instance asks for, and which
// holds a picture the service could not tell nothing about.
func (c *Client) Detect(ctx context.Context, pictures [][]byte) [][]Prediction {
	if len(pictures) == 0 {
		return nil
	}

	if !c.settings.Enabled() {
		return emptyPredictions(len(pictures))
	}

	url, ok := c.url()
	if !ok {
		return emptyPredictions(len(pictures))
	}

	size := c.settings.MaxImagesPerRequest
	if size < 1 {
		size = 1
	}

	found := make([][]Prediction, 0, len(pictures))
	for start := 0; start < len(pictures); start += size {
		end := start + size
		if end > len(pictures) {
			end = len(pictures)
		}

		found = append(found, c.detectChunk(ctx, url, pictures[start:end])...)
	}

	return found
}

// url returns the address of the endpoint of the service.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// asks the service at the path of the endpoint below the address of the
// instance, and which lets the address hold a path of its own.
func (c *Client) url() (string, bool) {
	base := strings.TrimSpace(c.settings.APIURL)
	if base == "" {
		return "", false
	}

	if !strings.HasSuffix(base, "/") {
		base += "/"
	}

	return base + detectImagesPath, true
}

// detectChunk asks the service about the pictures.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// sends the pictures as a form and which holds a picture the service could not
// tell nothing about.
func (c *Client) detectChunk(ctx context.Context, url string, pictures [][]byte) [][]Prediction {
	body, err := formOf(pictures)
	if err != nil {
		return emptyPredictions(len(pictures))
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body.contents))
	if err != nil {
		return emptyPredictions(len(pictures))
	}

	request.Header.Set("Content-Type", body.contentType)
	if key := c.settings.APIKey; key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}

	response, err := c.client.Do(request)
	if err != nil {
		return emptyPredictions(len(pictures))
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return emptyPredictions(len(pictures))
	}

	contents, err := io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes+1))
	if err != nil || len(contents) > maxAnswerBytes {
		return emptyPredictions(len(pictures))
	}

	found, ok := decodeAnswer(contents, len(pictures))
	if !ok {
		return emptyPredictions(len(pictures))
	}

	return found
}

// formOf builds the form that carries the pictures.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// names the parts of the form after the place of the picture in it, and which
// tells the service that every picture is a picture of the PNG.
func formOf(pictures [][]byte) (*form, error) {
	var buffer bytes.Buffer

	writer := multipart.NewWriter(&buffer)
	for index, picture := range pictures {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Disposition",
			`form-data; name="image`+strconv.Itoa(index)+`"; filename="`+strconv.Itoa(index)+`.png"`)
		header.Set("Content-Type", "image/png")

		part, err := writer.CreatePart(header)
		if err != nil {
			return nil, fmt.Errorf("sensitivedetect: build the form: %w", err)
		}

		if _, err := part.Write(picture); err != nil {
			return nil, fmt.Errorf("sensitivedetect: build the form: %w", err)
		}
	}

	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("sensitivedetect: build the form: %w", err)
	}

	return &form{contents: buffer.Bytes(), contentType: writer.FormDataContentType()}, nil
}

// form is the form that carries the pictures.
type form struct {
	// contents holds the bytes of the form.
	contents []byte
	// contentType is the kind of the form.
	contentType string
}

// emptyPredictions returns the guesses of the pictures that the service could
// not tell anything about.
func emptyPredictions(count int) [][]Prediction {
	out := make([][]Prediction, count)
	return out
}

// The answer of the service.
type answer struct {
	Success *bool   `json:"success"`
	Result  *result `json:"result"`
	Error   *fault  `json:"error"`
}

// The guesses of the service about the pictures of the form.
type result struct {
	Results *[]item `json:"results"`
}

// The guess of the service about one picture.
type item struct {
	Success     *bool         `json:"success"`
	Predictions *[]prediction `json:"predictions"`
	Error       *fault        `json:"error"`
}

// The guess of the service about one picture.
type prediction struct {
	ClassName   *string  `json:"className"`
	Probability *float64 `json:"probability"`
}

// The failure of the service.
type fault struct {
	Code    *string `json:"code"`
	Message *string `json:"message"`
}

// decodeAnswer reads the answer of the service.
//
// The rules are the ones of the upstream SensitiveMediaDetectionService, which
// reads an answer of an unknown shape as the answer of nothing, and which
// holds a picture the service could not tell nothing about.
//
// The count is the number of the pictures that were sent, and the service must
// answer about every one of them.
func decodeAnswer(contents []byte, count int) ([][]Prediction, bool) {
	var body answer
	if err := json.Unmarshal(contents, &body); err != nil {
		return nil, false
	}

	if body.Success == nil {
		return nil, false
	}

	if !*body.Success {
		// The service told that it could not tell.
		if body.Error == nil || body.Error.Code == nil {
			return nil, false
		}
		return emptyPredictions(count), true
	}

	if body.Result == nil || body.Result.Results == nil {
		return nil, false
	}

	items := *body.Result.Results
	if len(items) < count {
		return nil, false
	}

	out := make([][]Prediction, 0, count)

	for _, entry := range items[:count] {
		if entry.Success == nil {
			return nil, false
		}

		if !*entry.Success {
			if entry.Error == nil || entry.Error.Code == nil {
				return nil, false
			}
			out = append(out, nil)
			continue
		}

		if entry.Predictions == nil {
			return nil, false
		}

		guesses := make([]Prediction, 0, len(*entry.Predictions))
		for _, guess := range *entry.Predictions {
			if guess.ClassName == nil || guess.Probability == nil {
				return nil, false
			}
			guesses = append(guesses, Prediction{
				ClassName:   *guess.ClassName,
				Probability: *guess.Probability,
			})
		}

		out = append(out, guesses)
	}

	return out, true
}

// Judge tells whether the guesses of the service hold a picture that is
// sensitive and whether they hold a picture that is porn.
//
// The rules are the ones of the upstream FileInfoService, which holds a
// picture sensitive when the service is sure enough of one of the classes of
// it, and which holds a picture porn when the service is sure enough of the
// class of the porn.
func Judge(guesses []Prediction, sensitiveThreshold float64) (sensitive bool, porn bool) {
	for _, guess := range guesses {
		switch guess.ClassName {
		case classSexy:
			if guess.Probability > sensitiveThreshold {
				sensitive = true
			}
		case classHentai:
			if guess.Probability > sensitiveThreshold {
				sensitive = true
			}
		case classPorn:
			if guess.Probability > sensitiveThreshold {
				sensitive = true
			}
			if guess.Probability > pornThreshold {
				porn = true
			}
		}
	}

	return sensitive, porn
}
