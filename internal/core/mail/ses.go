/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// sesService is the name of the service in the signature of AWS.
const sesService = "ses"

// sesOutboundPath is the path of the outbound mail API of the second version
// of Amazon SES.
const sesOutboundPath = "/v2/email/outbound-emails"

// SESSender sends the mails of the instance through the API of Amazon SES.
type SESSender struct {
	client *http.Client
	now    func() time.Time
}

// sesAddress returns the API address of Amazon SES in a region.
func sesAddress(region string) string {
	return "https://email." + region + ".amazonaws.com" + sesOutboundPath
}

// Send sends the message through the API of Amazon SES.
func (s *SESSender) Send(ctx context.Context, msg Message, settings Settings) error {
	if strings.TrimSpace(settings.SESAccessKeyID) == "" || settings.SESSecretAccessKey == "" {
		return fmt.Errorf("mail: the instance has no Amazon SES key")
	}
	if settings.From == "" {
		return fmt.Errorf("mail: the instance has no address to send from")
	}
	region := strings.TrimSpace(settings.SESRegion)
	if region == "" {
		region = "us-east-1"
	}
	if !ValidSESRegion(region) {
		return fmt.Errorf("mail: the Amazon SES region %q is not valid", region)
	}

	document := map[string]any{
		"FromEmailAddress": formattedFrom(settings),
		"Destination": map[string]any{
			"ToAddresses": []string{msg.To},
		},
		"Content": map[string]any{
			"Simple": map[string]any{
				"Subject": map[string]any{"Data": msg.Subject, "Charset": "UTF-8"},
				"Body": map[string]any{
					"Text": map[string]any{"Data": msg.Text, "Charset": "UTF-8"},
					"Html": map[string]any{"Data": msg.HTML, "Charset": "UTF-8"},
				},
			},
		},
	}

	payload, err := json.Marshal(document)
	if err != nil {
		return fmt.Errorf("mail: build the Amazon SES body: %w", err)
	}

	headers := signSESRequest(region, settings.SESAccessKeyID, settings.SESSecretAccessKey, payload, s.nowTime())

	if _, err := doRequest(ctx, s.client, http.MethodPost, sesAddress(region), headers, payload); err != nil {
		return fmt.Errorf("mail: send through Amazon SES: %w", err)
	}
	return nil
}

// nowTime returns the time of the signature.
func (s *SESSender) nowTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// signSESRequest returns the headers that sign a request to Amazon SES.
//
// The signature follows the fourth version of the signature of the Amazon
// Web Services, which signs the method, the path, the headers and the hash of
// the body with the key of the account.
func signSESRequest(region, accessKey, secretKey string, payload []byte, now time.Time) map[string]string {
	host := "email." + region + ".amazonaws.com"
	const path = sesOutboundPath

	utc := now.UTC()
	amzDate := utc.Format("20060102T150405Z")
	date := utc.Format("20060102")
	payloadHash := hashOf(payload)

	canonicalHeaders := "content-type:application/json\n" +
		"host:" + host + "\n" +
		"x-amz-content-sha256:" + payloadHash + "\n" +
		"x-amz-date:" + amzDate + "\n"
	signedHeaders := "content-type;host;x-amz-content-sha256;x-amz-date"

	canonicalRequest := strings.Join([]string{
		http.MethodPost,
		path,
		"",
		canonicalHeaders,
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := strings.Join([]string{date, region, sesService, "aws4_request"}, "/")
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		hashOf([]byte(canonicalRequest)),
	}, "\n")

	signingKey := hmacSHA256([]byte("AWS4"+secretKey), date)
	signingKey = hmacSHA256(signingKey, region)
	signingKey = hmacSHA256(signingKey, sesService)
	signingKey = hmacSHA256(signingKey, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(signingKey, stringToSign))

	return map[string]string{
		"Content-Type":         "application/json",
		"Accept":               "application/json",
		"X-Amz-Date":           amzDate,
		"X-Amz-Content-Sha256": payloadHash,
		"Authorization": fmt.Sprintf(
			"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
			accessKey, scope, signedHeaders, signature,
		),
	}
}

// hashOf returns the SHA-256 of the bytes as hexadecimal text.
func hashOf(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

// hmacSHA256 returns the HMAC-SHA256 of the message with the key.
func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
