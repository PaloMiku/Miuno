/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package captcha

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

// Defaults of the built-in Cap-compatible challenge service.
//
// They match the defaults of the reference server of Cap: fifty challenges,
// thirty two bytes of salt per challenge, difficulty four, a challenge that
// lives ten minutes, and a token that lives twenty minutes.
const (
	defaultChallengeCount = 50
	defaultChallengeSize  = 32
	// DefaultChallengeDifficulty is the default difficulty of the built-in Cap
	// proof of work when neither the instance nor the configuration names one.
	DefaultChallengeDifficulty = 4
	// MinChallengeDifficulty and MaxChallengeDifficulty bound the difficulty of
	// the built-in Cap proof of work.
	MinChallengeDifficulty = 1
	MaxChallengeDifficulty = 16
	defaultChallengeTTL    = 10 * time.Minute
	defaultTokenTTL        = 20 * time.Minute
	cleanupInterval        = 5 * time.Minute
	defaultMaxPending      = 10000
)

// Errors returned for invalid settings of the built-in challenge service.
var (
	errInvalidChallengeCount      = errors.New("captcha: challenge count must be between 1 and 10000")
	errInvalidChallengeSize       = errors.New("captcha: challenge size must be between 1 and 256")
	errInvalidChallengeDifficulty = errors.New("captcha: challenge difficulty must be between 1 and 16")
	errInvalidChallengeTTL        = errors.New("captcha: challenge TTL must be positive")
	errInvalidTokenTTL            = errors.New("captcha: token TTL must be positive")
	errInvalidMaxPending          = errors.New("captcha: max pending must be between 1 and 1000000")
	// ErrTooManyChallenges reports a challenge request that the built-in
	// service refused because it already holds its full capacity of challenges.
	ErrTooManyChallenges = errors.New("captcha: too many pending challenges")
	// ErrTooManyTokens reports a redeem request that the built-in service
	// refused because it already holds its full capacity of verified tokens.
	ErrTooManyTokens = errors.New("captcha: too many pending tokens")
)

// BuiltinOptions configures the built-in Cap-compatible challenge service.
type BuiltinOptions struct {
	// ChallengeCount is the number of challenges of one challenge token.
	ChallengeCount int
	// ChallengeSize is the size in bytes of each salt.
	ChallengeSize int
	// ChallengeDifficulty is the number of hex digits a solution must match.
	ChallengeDifficulty int
	// ChallengeTTL is the lifetime of a challenge token.
	ChallengeTTL time.Duration
	// TokenTTL is the lifetime of a verified token.
	TokenTTL time.Duration
	// MaxPending bounds the number of pending challenges and pending tokens
	// that the service holds in memory.
	MaxPending int
	// Now returns the current time; nil uses time.Now.
	Now func() time.Time
}

// BuiltinChallenge describes the proof of work a client must do.
type BuiltinChallenge struct {
	C int `json:"c"`
	S int `json:"s"`
	D int `json:"d"`
}

// BuiltinChallengeResponse is the answer of the challenge endpoint.
type BuiltinChallengeResponse struct {
	Challenge BuiltinChallenge `json:"challenge"`
	Token     string           `json:"token"`
	Expires   int64            `json:"expires"`
}

// BuiltinRedeemRequest is the request of the redeem endpoint.
type BuiltinRedeemRequest struct {
	Token     string  `json:"token"`
	Solutions []int64 `json:"solutions"`
}

// BuiltinRedeemResponse is the answer of the redeem endpoint.
type BuiltinRedeemResponse struct {
	Success bool   `json:"success"`
	Token   string `json:"token,omitempty"`
	Expires int64  `json:"expires,omitempty"`
	Error   string `json:"error,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type builtinChallengeData struct {
	challenge BuiltinChallenge
	expires   time.Time
}

// Builtin is a Cap-compatible proof-of-work challenge service that runs
// inside Miuno and stores its pending challenges and tokens in memory.
//
// The wire shapes and the proof of work follow the reference server of Cap, so
// the existing Cap widget can talk to it once the routes are mounted.
type Builtin struct {
	options    BuiltinOptions
	now        func() time.Time
	maxPending int

	mu         sync.Mutex
	challenges map[string]builtinChallengeData
	tokens     map[string]time.Time
	lastClean  time.Time
}

// NewBuiltin returns a challenge service configured by the options.
func NewBuiltin(options BuiltinOptions) (*Builtin, error) {
	if options.ChallengeCount == 0 {
		options.ChallengeCount = defaultChallengeCount
	}
	if options.ChallengeSize == 0 {
		options.ChallengeSize = defaultChallengeSize
	}
	if options.ChallengeDifficulty == 0 {
		options.ChallengeDifficulty = DefaultChallengeDifficulty
	}
	if options.ChallengeTTL == 0 {
		options.ChallengeTTL = defaultChallengeTTL
	}
	if options.TokenTTL == 0 {
		options.TokenTTL = defaultTokenTTL
	}
	if options.MaxPending == 0 {
		options.MaxPending = defaultMaxPending
	}
	if options.ChallengeCount < 1 || options.ChallengeCount > 10000 {
		return nil, errInvalidChallengeCount
	}
	if options.ChallengeSize < 1 || options.ChallengeSize > 256 {
		return nil, errInvalidChallengeSize
	}
	if options.ChallengeDifficulty < MinChallengeDifficulty || options.ChallengeDifficulty > MaxChallengeDifficulty {
		return nil, errInvalidChallengeDifficulty
	}
	if options.ChallengeTTL <= 0 {
		return nil, errInvalidChallengeTTL
	}
	if options.TokenTTL <= 0 {
		return nil, errInvalidTokenTTL
	}
	if options.MaxPending < 1 || options.MaxPending > 1000000 {
		return nil, errInvalidMaxPending
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}

	return &Builtin{
		options:    options,
		now:        now,
		maxPending: options.MaxPending,
		challenges: map[string]builtinChallengeData{},
		tokens:     map[string]time.Time{},
		lastClean:  now(),
	}, nil
}

// CreateChallenge returns a new proof-of-work challenge and the token that
// names it.
//
// A zero difficulty uses the configured default of the service.
func (b *Builtin) CreateChallenge(difficulty int) (BuiltinChallengeResponse, error) {
	if difficulty == 0 {
		difficulty = b.options.ChallengeDifficulty
	}
	if difficulty < MinChallengeDifficulty || difficulty > MaxChallengeDifficulty {
		return BuiltinChallengeResponse{}, errInvalidChallengeDifficulty
	}

	now := b.now()
	b.cleanup(now, false)

	var token string
	cleaned := false
	for {
		raw, err := randomHex(25)
		if err != nil {
			return BuiltinChallengeResponse{}, err
		}
		b.mu.Lock()
		if _, exists := b.challenges[raw]; exists {
			b.mu.Unlock()
			continue
		}
		if len(b.challenges) >= b.maxPending {
			b.mu.Unlock()
			if cleaned {
				return BuiltinChallengeResponse{}, ErrTooManyChallenges
			}
			cleaned = true
			b.cleanup(now, true)
			continue
		}
		token = raw
		b.challenges[token] = builtinChallengeData{
			challenge: BuiltinChallenge{
				C: b.options.ChallengeCount,
				S: b.options.ChallengeSize,
				D: difficulty,
			},
			expires: now.Add(b.options.ChallengeTTL),
		}
		b.mu.Unlock()
		break
	}

	return BuiltinChallengeResponse{
		Challenge: BuiltinChallenge{
			C: b.options.ChallengeCount,
			S: b.options.ChallengeSize,
			D: difficulty,
		},
		Token:   token,
		Expires: now.Add(b.options.ChallengeTTL).UnixMilli(),
	}, nil
}

// RedeemChallenge checks the solutions of a challenge and returns a token
// that the verification of the captcha can consume once.
func (b *Builtin) RedeemChallenge(request BuiltinRedeemRequest) BuiltinRedeemResponse {
	if request.Token == "" || request.Solutions == nil {
		return BuiltinRedeemResponse{Success: false, Error: "Invalid body"}
	}

	now := b.now()
	b.cleanup(now, false)

	b.mu.Lock()
	data, found := b.challenges[request.Token]
	delete(b.challenges, request.Token)
	b.mu.Unlock()

	if !found || now.After(data.expires) {
		return BuiltinRedeemResponse{
			Success: false,
			Error:   "Challenge invalid or expired",
			Reason:  "expired",
		}
	}

	if !validBuiltinSolutions(request.Token, data.challenge, request.Solutions) {
		return BuiltinRedeemResponse{Success: false, Error: "Invalid solution"}
	}

	verificationToken, err := randomHex(15)
	if err != nil {
		return BuiltinRedeemResponse{Success: false, Error: "Internal error"}
	}
	id, err := randomHex(8)
	if err != nil {
		return BuiltinRedeemResponse{Success: false, Error: "Internal error"}
	}

	sum := sha256.Sum256([]byte(verificationToken))
	key := id + ":" + hex.EncodeToString(sum[:])
	expires := now.Add(b.options.TokenTTL)

	if !b.storeToken(key, expires) {
		b.cleanup(now, true)
		if !b.storeToken(key, expires) {
			return BuiltinRedeemResponse{Success: false, Error: "Server is busy"}
		}
	}

	return BuiltinRedeemResponse{
		Success: true,
		Token:   id + ":" + verificationToken,
		Expires: expires.UnixMilli(),
	}
}

// storeToken keeps a verified token when the service has room for it.
func (b *Builtin) storeToken(key string, expires time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.tokens) >= b.maxPending {
		return false
	}
	b.tokens[key] = expires
	return true
}

// ValidateToken reports whether the token is a live verified token and
// consumes it.
func (b *Builtin) ValidateToken(token string) bool {
	parts := strings.Split(token, ":")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false
	}

	now := b.now()
	b.cleanup(now, false)

	sum := sha256.Sum256([]byte(parts[1]))
	key := parts[0] + ":" + hex.EncodeToString(sum[:])

	b.mu.Lock()
	expires, found := b.tokens[key]
	if found && now.Before(expires) {
		delete(b.tokens, key)
		b.mu.Unlock()
		return true
	}
	b.mu.Unlock()
	return false
}

// cleanup removes expired challenges and tokens.
func (b *Builtin) cleanup(now time.Time, force bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !force && now.Sub(b.lastClean) < cleanupInterval {
		return
	}
	for token, data := range b.challenges {
		if !now.Before(data.expires) {
			delete(b.challenges, token)
		}
	}
	for key, expires := range b.tokens {
		if !now.Before(expires) {
			delete(b.tokens, key)
		}
	}
	b.lastClean = now
}

func validBuiltinSolutions(token string, challenge BuiltinChallenge, solutions []int64) bool {
	if challenge.C < 1 || challenge.C > 10000 || len(solutions) < challenge.C {
		return false
	}

	for i := 1; i <= challenge.C; i++ {
		salt := builtinPRNG(token+strconv.Itoa(i), challenge.S)
		target := builtinPRNG(token+strconv.Itoa(i)+"d", challenge.D)
		hash := sha256.Sum256([]byte(salt + strconv.FormatInt(solutions[i-1], 10)))
		if !strings.HasPrefix(hex.EncodeToString(hash[:]), target) {
			return false
		}
	}

	return true
}

// builtinPRNG is the deterministic pseudo random generator of Cap.
//
// It seeds FNV-1a with the UTF-16 code units of the seed and stretches the
// xorshift32 stream into a hex string of the requested length. The server and
// the client must derive the same salt and target from the token.
func builtinPRNG(seed string, length int) string {
	if length <= 0 {
		return ""
	}

	var state uint32 = 2166136261
	for _, unit := range utf16.Encode([]rune(seed)) {
		state ^= uint32(unit)
		state += (state << 1) + (state << 4) + (state << 7) + (state << 8) + (state << 24)
	}

	next := func() uint32 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return state
	}

	var result strings.Builder
	for result.Len() < length {
		fmt.Fprintf(&result, "%08x", next())
	}
	return result.String()[:length]
}

func randomHex(bytesCount int) (string, error) {
	buf := make([]byte, bytesCount)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
