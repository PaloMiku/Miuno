/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package portmigrate

import (
	"context"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/PaloMiku/miuno/internal/core/httpsig"
	"github.com/PaloMiku/miuno/internal/netguard"
)

// verifySigning does the part of the deep verification that needs no other
// instance: it takes the very keys the copy carried over, signs a minimal
// Create with them and verifies that signature with the port's own verifier.
//
// The historical migration document asks for a closed loop of "start the
// instance, sign in, read a note, deliver a Create to a known peer and see
// whether the peer accepts it". The last step needs a peer that is reachable
// from the outside and willing to fetch our public key; that is an environment
// this repository cannot provide. This check is the strongest evidence that
// can be produced locally, and it says so rather than claiming the peer has
// accepted anything.
func verifySigning(ctx context.Context, target *pgx.Conn, plan *Plan, opts Options) ([]Check, error) {
	checks := make([]Check, 0, 2)

	table, ok := plan.Table("user_keypair")
	if !ok || !table.Copy {
		return checks, nil
	}

	query := `SELECT "userId", "publicKey", "privateKey" FROM ` +
		quote(plan.TargetSchema) + `.user_keypair ORDER BY "userId"`
	rows, err := target.Query(ctx, query)
	if err != nil {
		return checks, fmt.Errorf("portmigrate: read the keys to sign with: %w", err)
	}
	defer rows.Close()

	total, signed := 0, 0
	var firstError string
	for rows.Next() {
		var userID, publicKey, privateKey string
		if err := rows.Scan(&userID, &publicKey, &privateKey); err != nil {
			return checks, err
		}
		total++
		if err := signAndVerifyOne(userID, publicKey, privateKey); err != nil {
			if firstError == "" {
				firstError = fmt.Sprintf("%s: %v", userID, err)
			}
			continue
		}
		signed++
	}
	if err := rows.Err(); err != nil {
		return checks, err
	}

	checks = append(checks, Check{
		Name: "the carried keys sign a request this instance verifies",
		OK:   total > 0 && signed == total,
		Detail: fmt.Sprintf("%d of %d keys signed and verified%s; this is not a measurement of a remote peer accepting a delivery",
			signed, total, errorSuffix(firstError)),
	})

	if opts.VerifyURL != "" {
		checks = append(checks, verifyInstanceReachable(ctx, opts, opts.VerifyURL))
	}
	return checks, nil
}

func errorSuffix(first string) string {
	if first == "" {
		return ""
	}
	return " (first failure: " + first + ")"
}

func signAndVerifyOne(userID, publicKey, privateKey string) error {
	key, err := parsePrivateKey(privateKey)
	if err != nil {
		return err
	}

	body := []byte(`{"type":"Create"}`)
	address := "https://example.invalid/users/" + userID + "/inbox"
	parsedURL, err := url.Parse(address)
	if err != nil {
		return err
	}

	headers := http.Header{}
	headers.Set("Date", time.Now().UTC().Format(http.TimeFormat))
	headers.Set("Host", parsedURL.Host)
	headers.Set("Digest", httpsig.Digest(body))
	headers.Set("Content-Type", "application/activity+json")

	signed, err := httpsig.Sign("POST", address, headers, key,
		"https://example.invalid/users/"+userID+"#main-key",
		[]string{"(request-target)", "host", "date", "digest"})
	if err != nil {
		return fmt.Errorf("sign: %w", err)
	}

	request := &http.Request{Method: "POST", URL: parsedURL, Header: signed.Headers.Clone()}
	parsed, err := httpsig.Parse(request)
	if err != nil {
		return fmt.Errorf("parse the signature: %w", err)
	}
	if err := httpsig.VerifySigningString(parsed.Algorithm, parsed.Signature, parsed.SigningString, publicKey); err != nil {
		return fmt.Errorf("verify with the carried public key: %w", err)
	}
	return nil
}

func parsePrivateKey(text string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return nil, fmt.Errorf("the private key is not a PEM block")
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("read the private key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("the private key is not a key of RSA")
	}
	return key, nil
}

// verifyInstanceReachable asks a running instance for its metadata. The rest
// of the closed loop (sign in with a carried password, read a note, deliver a
// Create and watch a peer accept it) needs credentials and an external peer,
// and is left to the operator.
//
// The address is read through the guard of the addresses of the private
// networks, the way the running instance reads the addresses it is given: the
// networks the configuration of the instance allows go through the guard, so
// a drill that names an instance of the private network of the operator names
// it with the configuration and not with the command alone.
func verifyInstanceReachable(ctx context.Context, opts Options, base string) Check {
	address := strings.TrimRight(base, "/") + "/api/meta"
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext: netguard.New(opts.AllowedPrivateNetworks).DialContext,
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return Check{Name: "the instance answers /api/meta", OK: false, Detail: err.Error()}
	}
	resp, err := client.Do(req)
	if err != nil {
		return Check{Name: "the instance answers /api/meta", OK: false, Detail: err.Error()}
	}
	defer resp.Body.Close()
	return Check{
		Name:   "the instance answers /api/meta",
		OK:     resp.StatusCode == http.StatusOK,
		Detail: fmt.Sprintf("%s answered %d; signing in, reading a note and a remote peer accepting a delivery are not checked here", address, resp.StatusCode),
	}
}
