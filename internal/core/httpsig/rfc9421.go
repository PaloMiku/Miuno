/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package httpsig

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The headers and algorithm names of RFC 9421.
const (
	// HeaderSignatureInput holds the signature parameters of RFC 9421.
	HeaderSignatureInput = "Signature-Input"

	// HeaderContentDigest holds the digest of the body of RFC 9530.
	HeaderContentDigest = "Content-Digest"

	// AlgorithmRSAV15SHA256 is the RSA PKCS#1 v1.5 over SHA-256 algorithm
	// of RFC 9421.
	AlgorithmRSAV15SHA256 = "rsa-v1_5-sha256"
)

// The errors of the digest of RFC 9530.
var (
	// ErrContentDigestMalformed reports that the content digest cannot be read.
	ErrContentDigestMalformed = errors.New("httpsig: the content digest is malformed")

	// ErrContentDigestUnsupported reports that the content digest names no
	// supported hash.
	ErrContentDigestUnsupported = errors.New("httpsig: the content digest names no supported hash")

	// ErrContentDigestMismatch reports that the content digest does not match
	// the body.
	ErrContentDigestMismatch = errors.New("httpsig: the content digest does not match the body")
)

// ContentDigest returns the Content-Digest header value of a body.
func ContentDigest(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// VerifyContentDigest checks a Content-Digest header value against a body.
func VerifyContentDigest(header string, body []byte) error {
	if strings.TrimSpace(header) == "" {
		return ErrContentDigestMalformed
	}

	sum := sha256.Sum256(body)
	for _, part := range splitSFList(header) {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			return ErrContentDigestMalformed
		}
		name = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if !strings.EqualFold(name, "sha-256") {
			continue
		}

		if !strings.HasPrefix(value, ":") {
			return ErrContentDigestMalformed
		}
		end := strings.IndexByte(value[1:], ':')
		if end < 0 {
			return ErrContentDigestMalformed
		}
		raw := value[1 : 1+end]
		rest := strings.TrimSpace(value[1+end+1:])
		if rest != "" && !strings.HasPrefix(rest, ";") {
			return ErrContentDigestMalformed
		}

		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return ErrContentDigestMalformed
		}
		if len(decoded) != len(sum) {
			return ErrContentDigestMismatch
		}
		if subtle.ConstantTimeCompare(decoded, sum[:]) != 1 {
			return ErrContentDigestMismatch
		}
		return nil
	}

	return ErrContentDigestUnsupported
}

// SignRFC9421 signs a request with RFC 9421 and rsa-v1_5-sha256.
//
// The components are the component identifiers of the signature input, in
// the order of the signature input.
func SignRFC9421(method, rawURL string, headers http.Header, key *rsa.PrivateKey, keyID string, components []string) (*SignedRequest, error) {
	if key == nil {
		return nil, errors.New("httpsig: the key of the signature is missing")
	}
	if keyID == "" {
		return nil, errors.New("httpsig: the identifier of the key is missing")
	}
	if len(components) == 0 {
		return nil, errors.New("httpsig: the signature covers no component")
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("httpsig: read the address of the request: %w", err)
	}

	normalized := make([]string, len(components))
	quoted := make([]string, len(components))
	for i, component := range components {
		component = strings.ToLower(strings.TrimSpace(component))
		if component == "" {
			return nil, errors.New("httpsig: the signature names an empty component")
		}
		normalized[i] = component
		quoted[i] = quoteSFString(component)
	}

	inner := "(" + strings.Join(quoted, " ") + ")" +
		";created=" + strconv.FormatInt(time.Now().Unix(), 10) +
		";keyid=" + quoteSFString(keyID) +
		";alg=" + quoteSFString(AlgorithmRSAV15SHA256)

	request := &http.Request{
		Method: method,
		URL:    parsed,
		Host:   parsed.Host,
		Header: headers,
	}
	base, err := buildRFC9421Base(request, normalized, inner)
	if err != nil {
		return nil, err
	}

	sum := sha256.Sum256([]byte(base))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		return nil, fmt.Errorf("httpsig: sign the request: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(signature)

	out := &http.Header{}
	for name, values := range headers {
		for _, value := range values {
			out.Add(name, value)
		}
	}
	out.Set(HeaderSignatureInput, "sig1="+inner)
	signatureHeader := "sig1=:" + encoded + ":"
	out.Set(HeaderSignature, signatureHeader)

	return &SignedRequest{
		Method:        method,
		URL:           rawURL,
		Headers:       *out,
		SigningString: base,
		Signature:     signatureHeader,
	}, nil
}

// parseRFC9421 reads the signature of a request in the form of RFC 9421.
func parseRFC9421(r *http.Request, opts Options) (*Signature, error) {
	inputValues := headerValuesCI(r.Header, HeaderSignatureInput)
	if len(inputValues) == 0 {
		return nil, ErrNoSignature
	}
	signatureValues := headerValuesCI(r.Header, HeaderSignature)
	if len(signatureValues) == 0 {
		return nil, errors.New("httpsig: the request names no signature")
	}

	inputs, err := parseSFDictionary(strings.Join(inputValues, ", "))
	if err != nil {
		return nil, err
	}
	signatures, err := parseSFDictionary(strings.Join(signatureValues, ", "))
	if err != nil {
		return nil, err
	}

	signatureByLabel := make(map[string]string, len(signatures))
	for _, member := range signatures {
		signatureByLabel[member.label] = member.value
	}

	var lastErr error
	for _, member := range inputs {
		raw, ok := signatureByLabel[member.label]
		if !ok {
			continue
		}
		signature, err := parseRFC9421Signature(member.value, raw, r, opts)
		if err != nil {
			lastErr = err
			continue
		}
		return signature, nil
	}

	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errors.New("httpsig: the signature-input names no signature")
}

// sfParam is one parameter of a structured field.
type sfParam struct {
	value string
}

// parseRFC9421Signature reads one signature of RFC 9421.
func parseRFC9421Signature(inputValue, signatureValue string, r *http.Request, opts Options) (*Signature, error) {
	signatureValue = strings.TrimSpace(signatureValue)
	if !strings.HasPrefix(signatureValue, ":") || !strings.HasSuffix(signatureValue, ":") || len(signatureValue) < 2 {
		return nil, errors.New("httpsig: the signature is not a byte sequence")
	}
	encoded := signatureValue[1 : len(signatureValue)-1]
	if _, err := base64.StdEncoding.DecodeString(encoded); err != nil {
		return nil, fmt.Errorf("httpsig: read the signature: %w", err)
	}

	inputValue = strings.TrimSpace(inputValue)
	if !strings.HasPrefix(inputValue, "(") {
		return nil, errors.New("httpsig: the signature input is not an inner list")
	}
	closeIndex := closingParen(inputValue)
	if closeIndex < 0 {
		return nil, errors.New("httpsig: the signature input is not an inner list")
	}

	components, err := parseInnerComponents(inputValue[1:closeIndex])
	if err != nil {
		return nil, err
	}
	params, err := parseSFParams(inputValue[closeIndex+1:])
	if err != nil {
		return nil, err
	}

	keyParam, ok := params["keyid"]
	if !ok || keyParam.value == "" {
		return nil, errors.New("httpsig: the signature names no key")
	}

	algorithm := AlgorithmRSAV15SHA256
	if param, ok := params["alg"]; ok {
		if !strings.EqualFold(param.value, AlgorithmRSAV15SHA256) {
			return nil, fmt.Errorf("httpsig: the algorithm %q is not supported", param.value)
		}
	}

	if err := checkRFC9421Window(params, opts.ClockSkew); err != nil {
		return nil, err
	}

	hasMethod := false
	hasTarget := false
	for _, component := range components {
		if component == "@method" {
			hasMethod = true
		}
		if component == "@target-uri" {
			hasTarget = true
		}
	}
	if !hasMethod || !hasTarget {
		return nil, fmt.Errorf("%w: @method @target-uri", ErrMissingHeader)
	}

	base, err := buildRFC9421Base(r, components, inputValue)
	if err != nil {
		return nil, err
	}

	return &Signature{
		Format:        FormatRFC9421,
		KeyID:         keyParam.value,
		Algorithm:     algorithm,
		Headers:       components,
		Signature:     encoded,
		SigningString: base,
	}, nil
}

// checkRFC9421Window checks the created and expires parameters of RFC 9421.
func checkRFC9421Window(params map[string]sfParam, skew time.Duration) error {
	now := time.Now().Unix()
	window := int64(skew / time.Second)

	createdParam, hasCreated := params["created"]
	var created int64
	if hasCreated {
		n, err := strconv.ParseInt(createdParam.value, 10, 64)
		if err != nil {
			return errors.New("httpsig: the parameter created is not a number")
		}
		created = n
	} else if skew > 0 {
		return errors.New("httpsig: the signature names no created time")
	}

	if skew > 0 && hasCreated {
		if created-now > window || now-created > window {
			return ErrExpired
		}
	}

	if expiresParam, ok := params["expires"]; ok {
		expires, err := strconv.ParseInt(expiresParam.value, 10, 64)
		if err != nil {
			return errors.New("httpsig: the parameter expires is not a number")
		}
		if skew > 0 && hasCreated && expires < created {
			return errors.New("httpsig: the parameter expires is before created")
		}
		if skew > 0 && now-expires > window {
			return ErrExpired
		}
	}

	return nil
}

// parseSFDictionary reads the members of a structured field dictionary.
func parseSFDictionary(raw string) ([]sfMember, error) {
	parts := splitSFList(raw)
	members := make([]sfMember, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		label, value, ok := strings.Cut(part, "=")
		if !ok {
			return nil, errors.New("httpsig: the structured field is malformed")
		}
		label = strings.TrimSpace(label)
		if label == "" {
			return nil, errors.New("httpsig: the structured field has an empty label")
		}
		members = append(members, sfMember{label: label, value: strings.TrimSpace(value)})
	}
	return members, nil
}

type sfMember struct {
	label string
	value string
}

// splitSFList splits a structured field list at the commas outside of
// strings and byte sequences.
func splitSFList(raw string) []string {
	var parts []string
	var current strings.Builder
	inQuote := false
	inBytes := false
	escaped := false

	for _, c := range raw {
		if inQuote {
			current.WriteRune(c)
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		if inBytes {
			current.WriteRune(c)
			if c == ':' {
				inBytes = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
			current.WriteRune(c)
		case ':':
			inBytes = true
			current.WriteRune(c)
		case ',':
			part := strings.TrimSpace(current.String())
			if part != "" {
				parts = append(parts, part)
			}
			current.Reset()
		default:
			current.WriteRune(c)
		}
	}
	if part := strings.TrimSpace(current.String()); part != "" {
		parts = append(parts, part)
	}
	return parts
}

// closingParen returns the index of the closing parenthesis of an inner
// list, or -1 when it is missing.
func closingParen(raw string) int {
	inQuote := false
	escaped := false
	for i, c := range raw {
		if inQuote {
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inQuote = false
			}
			continue
		}
		switch c {
		case '"':
			inQuote = true
		case ')':
			return i
		}
	}
	return -1
}

// parseInnerComponents reads the component identifiers of an inner list.
func parseInnerComponents(raw string) ([]string, error) {
	var components []string
	i := 0
	for i < len(raw) {
		for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		if i >= len(raw) {
			break
		}
		if raw[i] != '"' {
			return nil, errors.New("httpsig: the component identifier is not a string")
		}
		component, next, err := parseSFQuoted(raw, i)
		if err != nil {
			return nil, err
		}
		i = next
		if i < len(raw) && raw[i] == ';' {
			return nil, errors.New("httpsig: the component parameters are not supported")
		}
		if i < len(raw) && raw[i] != ' ' && raw[i] != '\t' {
			return nil, errors.New("httpsig: the component identifier is malformed")
		}
		components = append(components, strings.ToLower(component))
	}
	if len(components) == 0 {
		return nil, errors.New("httpsig: the signature covers no component")
	}
	return components, nil
}

// parseSFParams reads the parameters after an inner list.
func parseSFParams(raw string) (map[string]sfParam, error) {
	params := map[string]sfParam{}
	i := 0
	for {
		for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		if i >= len(raw) {
			break
		}
		if raw[i] != ';' {
			return nil, errors.New("httpsig: the signature parameters are malformed")
		}
		i++
		for i < len(raw) && (raw[i] == ' ' || raw[i] == '\t') {
			i++
		}
		start := i
		for i < len(raw) && isSFKeyChar(raw[i]) {
			i++
		}
		if start == i {
			return nil, errors.New("httpsig: the signature parameters are malformed")
		}
		name := strings.ToLower(raw[start:i])
		param := sfParam{}
		if i < len(raw) && raw[i] == '=' {
			i++
			if i >= len(raw) {
				return nil, errors.New("httpsig: the signature parameter has no value")
			}
			if raw[i] == '"' {
				value, next, err := parseSFQuoted(raw, i)
				if err != nil {
					return nil, err
				}
				param.value = value
				i = next
			} else {
				start = i
				for i < len(raw) && raw[i] != ';' && raw[i] != ' ' && raw[i] != '\t' {
					i++
				}
				if start == i {
					return nil, errors.New("httpsig: the signature parameter has no value")
				}
				param.value = raw[start:i]
			}
		}
		params[name] = param
	}
	return params, nil
}

func isSFKeyChar(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') || c == '_' || c == '-' || c == '.' || c == '*'
}

// parseSFQuoted reads a quoted string of a structured field.
func parseSFQuoted(raw string, start int) (string, int, error) {
	if start >= len(raw) || raw[start] != '"' {
		return "", start, errors.New("httpsig: the quoted string is missing")
	}
	var out strings.Builder
	escaped := false
	for i := start + 1; i < len(raw); i++ {
		c := raw[i]
		if escaped {
			out.WriteByte(c)
			escaped = false
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case '"':
			return out.String(), i + 1, nil
		default:
			out.WriteByte(c)
		}
	}
	return "", start, errors.New("httpsig: the quoted string is not closed")
}

// quoteSFString writes a string of a structured field with its quotes.
func quoteSFString(value string) string {
	var out strings.Builder
	out.WriteByte('"')
	for i := 0; i < len(value); i++ {
		if value[i] == '"' || value[i] == '\\' {
			out.WriteByte('\\')
		}
		out.WriteByte(value[i])
	}
	out.WriteByte('"')
	return out.String()
}

// buildRFC9421Base builds the signature base of RFC 9421.
func buildRFC9421Base(r *http.Request, components []string, inner string) (string, error) {
	lines := make([]string, 0, len(components)+1)
	for _, component := range components {
		value, err := rfc9421ComponentValue(r, component)
		if err != nil {
			return "", err
		}
		lines = append(lines, quoteSFString(component)+": "+value)
	}
	lines = append(lines, `"@signature-params": `+strings.TrimSpace(inner))
	return strings.Join(lines, "\n"), nil
}

// rfc9421ComponentValue returns the value of one component of RFC 9421.
func rfc9421ComponentValue(r *http.Request, component string) (string, error) {
	switch component {
	case "@method":
		return r.Method, nil
	case "@target-uri":
		return rfcTargetURI(r)
	case "@authority":
		host := rfcHost(r)
		if host == "" {
			return "", fmt.Errorf("%w: @authority", ErrMissingHeader)
		}
		return strings.ToLower(host), nil
	case "@scheme":
		return rfcScheme(r), nil
	case "@request-target":
		if r.URL == nil {
			return "", errors.New("httpsig: the request has no address")
		}
		target := r.URL.RequestURI()
		if target == "" {
			target = "/"
		}
		return target, nil
	case "@path":
		if r.URL == nil {
			return "", errors.New("httpsig: the request has no address")
		}
		path := r.URL.EscapedPath()
		if path == "" {
			path = "/"
		}
		return path, nil
	case "@query":
		if r.URL == nil {
			return "", errors.New("httpsig: the request has no address")
		}
		if r.URL.RawQuery == "" {
			return "?", nil
		}
		return "?" + r.URL.RawQuery, nil
	}

	if strings.HasPrefix(component, "@") {
		return "", fmt.Errorf("httpsig: the derived component %q is not supported", component)
	}

	if strings.EqualFold(component, "host") {
		host := rfcHost(r)
		if host == "" {
			return "", fmt.Errorf("%w: host", ErrMissingHeader)
		}
		return host, nil
	}

	values := headerValuesCI(r.Header, component)
	if len(values) == 0 {
		return "", fmt.Errorf("%w: %s", ErrMissingHeader, component)
	}
	trimmed := make([]string, len(values))
	for i, value := range values {
		trimmed[i] = strings.TrimSpace(strings.ReplaceAll(value, "\r\n", " "))
	}
	return strings.Join(trimmed, ", "), nil
}

// rfcHost returns the authority of the request.
func rfcHost(r *http.Request) string {
	if r.Host != "" {
		return r.Host
	}
	values := headerValuesCI(r.Header, "host")
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

// rfcScheme returns the scheme of the request.
func rfcScheme(r *http.Request) string {
	if r.URL != nil && r.URL.Scheme != "" {
		return strings.ToLower(r.URL.Scheme)
	}
	if r.TLS != nil {
		return "https"
	}
	if values := headerValuesCI(r.Header, "X-Forwarded-Proto"); len(values) > 0 {
		proto := strings.TrimSpace(strings.Split(values[0], ",")[0])
		if proto != "" {
			return strings.ToLower(proto)
		}
	}
	return "http"
}

// rfcTargetURI returns the target URI of the request.
func rfcTargetURI(r *http.Request) (string, error) {
	if r.URL == nil {
		return "", errors.New("httpsig: the request has no address")
	}
	if r.URL.Scheme != "" && r.URL.Host != "" {
		value := *r.URL
		value.Fragment = ""
		return value.String(), nil
	}

	host := rfcHost(r)
	if host == "" {
		return "", fmt.Errorf("%w: host", ErrMissingHeader)
	}
	target := r.URL.EscapedPath()
	if target == "" {
		target = "/"
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	} else if r.URL.ForceQuery {
		target += "?"
	}
	return rfcScheme(r) + "://" + host + target, nil
}

// headerValuesCI returns the values of a header without regard to its case.
func headerValuesCI(header http.Header, name string) []string {
	if values, ok := header[http.CanonicalHeaderKey(name)]; ok {
		return values
	}
	var values []string
	for key, item := range header {
		if strings.EqualFold(key, name) {
			values = append(values, item...)
		}
	}
	return values
}
