/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package emailcheck asks the services of the mail whether an address of mail
// may be used.
//
// The upstream backend asks the service of verifymail.io or the service of
// trueMail about the address of an account, and it looks the mail exchanger of
// the domain of the address up when it names no service at all. The port asks
// them in the same way.
//
// The addresses of the services are named by the administration of the instance,
// the way the address of the server of the mail is, and the port asks them
// without the guard of the addresses of the private networks.
package emailcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// The reasons why an address of mail may not be used.
//
// The rules are the ones of the formatReason of the EmailService of the
// upstream backend.
const (
	// ReasonFormat is the reason of an address that is not shaped like one.
	ReasonFormat = "format"
	// ReasonDisposable is the reason of an address of a service that throws
	// the mails of it away.
	ReasonDisposable = "disposable"
	// ReasonMX is the reason of an address whose domain holds no mail
	// exchanger.
	ReasonMX = "mx"
	// ReasonSMTP is the reason of an address that receives no mail.
	ReasonSMTP = "smtp"
	// ReasonNetwork is the reason of an address that could not be asked
	// about.
	ReasonNetwork = "network"
	// ReasonBlacklist is the reason of an address that the service of it
	// refuses.
	ReasonBlacklist = "blacklist"
)

// The limits of the questions of the services.
const (
	// DefaultTimeout is the time a service of the mail may take to answer.
	DefaultTimeout = 10 * time.Second
	// maximumAnswerSize is the number of the bytes the answer of a service
	// may hold.
	maximumAnswerSize = 1024 * 1024
)

// Result is the answer of a check of an address of mail.
type Result struct {
	// Valid tells whether the address may be used.
	Valid bool
	// Reason tells why the address may not be used, and it holds nothing when
	// the address may be used.
	Reason string
}

// Options are the settings of the checks.
type Options struct {
	// UserAgent is the agent the checks send to the services of the mail.
	UserAgent string
	// Timeout is the time a service of the mail may take to answer.
	Timeout time.Duration
	// Transport is the way the checks send their requests.
	//
	// The checks use the transport of the caller when it is set, and the tests
	// of the port set it.
	Transport http.RoundTripper
}

// Settings are the settings of the instance that the checks read.
type Settings struct {
	// EnableVerifymailAPI tells the instance to ask the service of
	// verifymail.io about the addresses of mail.
	EnableVerifymailAPI bool
	// VerifymailAuthKey is the key of the instance at the service of
	// verifymail.io.
	VerifymailAuthKey *string
	// EnableTruemailAPI tells the instance to ask the service of trueMail
	// about the addresses of mail.
	EnableTruemailAPI bool
	// TruemailInstance is the address of the service of trueMail.
	TruemailInstance *string
	// TruemailAuthKey is the key of the instance at the service of trueMail.
	TruemailAuthKey *string
}

// Check asks the services of the mail about an address of mail.
//
// The rules are the ones of the validateEmailForAccount of the EmailService of
// the upstream backend: the instance asks the service of verifymail.io when it
// names one, and it asks the service of trueMail when it names that one, and
// it looks the mail exchanger of the domain of the address up when it names no
// service at all.
//
// The failure of the service of verifymail.io is a failure of the instance,
// and the failure of the service of trueMail makes the address unusable.
func Check(ctx context.Context, address string, settings Settings, opts Options) (Result, error) {
	switch {
	case settings.EnableVerifymailAPI && settings.VerifymailAuthKey != nil:
		return Verifymail(ctx, address, *settings.VerifymailAuthKey, opts)
	case settings.EnableTruemailAPI && settings.TruemailInstance != nil && settings.TruemailAuthKey != nil:
		return TrueMail(ctx, *settings.TruemailInstance, address, *settings.TruemailAuthKey, opts), nil
	default:
		return MX(ctx, address), nil
	}
}

// Verifymail asks the service of verifymail.io about an address of mail.
//
// The rules are the ones of the verifyMail of the EmailService of the upstream
// backend: the service is asked with a request of the method GET, and the
// answer tells whether the address receives mail, whether it is of a service
// that throws the mails away and whether the domain of it holds a mail
// exchanger.
func Verifymail(ctx context.Context, address, key string, opts Options) (Result, error) {
	endpoint := "https://verifymail.io/api/" + address + "?key=" + key

	body, err := send(ctx, opts, http.MethodGet, endpoint, map[string]string{
		"Content-Type": "application/x-www-form-urlencoded",
		"Accept":       "application/json, */*",
	})
	if err != nil {
		return Result{}, err
	}

	answer := map[string]any{}
	if err := json.Unmarshal(body, &answer); err != nil {
		return Result{}, fmt.Errorf("emailcheck: read the answer of the service: %w", err)
	}

	// The service answers with the message of the failure of it when it holds
	// no other thing.
	if len(answer) == 1 {
		if _, ok := answer["message"]; ok {
			return Result{}, nil
		}
	}

	if _, ok := answer["email_address"]; !ok {
		return Result{Reason: ReasonFormat}, nil
	}
	if value, ok := answer["deliverable_email"]; ok && !truthy(value) {
		return Result{Reason: ReasonSMTP}, nil
	}
	if value, ok := answer["disposable"]; ok && truthy(value) {
		return Result{Reason: ReasonDisposable}, nil
	}
	if value, ok := answer["mx"]; ok && !truthy(value) {
		return Result{Reason: ReasonMX}, nil
	}

	return Result{Valid: true}, nil
}

// TrueMail asks the service of trueMail about an address of mail.
//
// The rules are the ones of the trueMail of the EmailService of the upstream
// backend: the service is asked with a request of the method POST, the answer
// tells whether the address is of a shape that the service accepts, whether it
// receives mail and whether the domain of it holds a mail exchanger, and the
// failure of the service makes the address unusable.
func TrueMail(ctx context.Context, instance, address, key string, opts Options) Result {
	endpoint := instance + "?email=" + address

	body, err := send(ctx, opts, http.MethodPost, endpoint, map[string]string{
		"Content-Type":  "application/json",
		"Accept":        "application/json",
		"Authorization": key,
	})
	if err != nil {
		return Result{Reason: ReasonNetwork}
	}

	answer := map[string]any{}
	if err := json.Unmarshal(body, &answer); err != nil {
		return Result{Reason: ReasonNetwork}
	}

	failures, _ := answer["errors"].(map[string]any)

	if _, ok := answer["email"]; !ok {
		return Result{Reason: ReasonFormat}
	}
	if value, ok := failures["regex"]; ok && truthy(value) {
		return Result{Reason: ReasonFormat}
	}
	if value, ok := failures["smtp"]; ok && truthy(value) {
		return Result{Reason: ReasonSMTP}
	}
	if value, ok := failures["mx"]; ok && truthy(value) {
		return Result{Reason: ReasonMX}
	}
	if !truthy(answer["success"]) {
		if value, ok := failures["list_match"].(string); ok && value != "" {
			return Result{Reason: value}
		}
		return Result{Reason: ReasonBlacklist}
	}

	return Result{Valid: true}
}

// MX looks the mail exchanger of the domain of an address of mail up.
//
// The rules are the ones of the validateMx of the library of the validation of
// the addresses of mail of the upstream backend: the domain of the address
// holds a mail exchanger, or the address may not be used.
//
// The list of the addresses of the services that throw the mails away is not
// read, for it holds tens of thousands of domains.
func MX(ctx context.Context, address string) Result {
	domain := address
	if index := strings.LastIndex(address, "@"); index >= 0 {
		domain = address[index+1:]
	}

	if domain == "" {
		return Result{Reason: ReasonFormat}
	}

	exchangers, err := net.DefaultResolver.LookupMX(ctx, domain)
	if err != nil || len(exchangers) == 0 {
		return Result{Reason: ReasonMX}
	}

	return Result{Valid: true}
}

// send asks a service of the mail about an address and reads its answer.
func send(ctx context.Context, opts Options, method, endpoint string, headers map[string]string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, method, endpoint, nil)
	if err != nil {
		return nil, err
	}

	for name, value := range headers {
		request.Header.Set(name, value)
	}
	if opts.UserAgent != "" {
		request.Header.Set("User-Agent", opts.UserAgent)
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	client := &http.Client{Timeout: timeout}
	if opts.Transport != nil {
		client.Transport = opts.Transport
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("emailcheck: the service answered with the status %d", response.StatusCode)
	}

	return io.ReadAll(io.LimitReader(response.Body, maximumAnswerSize))
}

// truthy tells whether the value of the answer of a service is true.
//
// The rules are the ones of the truth of the language of the scripts of the
// upstream backend.
func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case float64:
		return v != 0
	case []any:
		return len(v) > 0
	case map[string]any:
		return len(v) > 0
	}
	return true
}
