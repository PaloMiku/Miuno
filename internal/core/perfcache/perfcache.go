/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

// Package perfcache keeps bounded, rebuildable read data out of the path of
// the database.
//
// The process holds a bounded L1 and may hold an optional Redis L2. A cache
// key always carries the deployment prefix, the namespace, a namespace
// version and the digest of the query. A missing version or a failed version
// read sends the caller to the database instead of reusing old values. The
// TTL of an entry carries a small jitter so that entries loaded together do
// not expire together, and concurrent misses of one key are coalesced with a
// single flight.
package perfcache

import (
	"container/list"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	// DefaultMaxEntries bounds the number of entries of the L1.
	DefaultMaxEntries = 4096
	// DefaultMaxBytes bounds the bytes of the L1.
	DefaultMaxBytes = 8 << 20
	// DefaultTTL is the lifetime of an entry that has no lifetime of its own.
	DefaultTTL = 30 * time.Second
	// DefaultJitter is the fraction of the TTL added or removed at random.
	DefaultJitter = 0.15
	// DefaultTimeout bounds one cache operation against Redis.
	DefaultTimeout = 100 * time.Millisecond
	// DefaultBreakerThreshold is the number of consecutive Redis failures that
	// open the circuit.
	DefaultBreakerThreshold = 3
	// DefaultBreakerCooldown is how long an open circuit waits before probing
	// the Redis again.
	DefaultBreakerCooldown = 5 * time.Second
)

// ErrCircuitOpen reports that the Redis cache is bypassed until a probe.
var ErrCircuitOpen = errors.New("perfcache: the Redis circuit is open")

// Options configures a Manager.
type Options struct {
	// Prefix is the deployment prefix of the keys.
	Prefix string
	// RedisPrefix is the prefix of the configured Redis role.
	RedisPrefix string
	// Redis is the optional L2 client. A nil client keeps the cache in the
	// process only.
	Redis redis.UniversalClient
	// MaxEntries bounds the L1 entries. Zero asks for DefaultMaxEntries.
	MaxEntries int
	// MaxBytes bounds the L1 bytes. Zero asks for DefaultMaxBytes.
	MaxBytes int64
	// TTL is the lifetime of an entry. Zero asks for DefaultTTL.
	TTL time.Duration
	// Jitter is the random fraction of the TTL. A negative value asks for
	// DefaultJitter; zero keeps the TTL exact.
	Jitter float64
	// Timeout bounds one Redis operation. Zero asks for DefaultTimeout.
	Timeout time.Duration
	// BreakerThreshold opens the circuit after that many consecutive Redis
	// failures. Zero asks for DefaultBreakerThreshold.
	BreakerThreshold int
	// BreakerCooldown is how long an open circuit waits before probing.
	// Zero asks for DefaultBreakerCooldown.
	BreakerCooldown time.Duration
	// Logger records the notices of the cache.
	Logger *slog.Logger
}

// Stats is a snapshot of the work of a Manager.
type Stats struct {
	HitsL1       uint64 `json:"hitsL1"`
	HitsL2       uint64 `json:"hitsL2"`
	Misses       uint64 `json:"misses"`
	Loads        uint64 `json:"loads"`
	Errors       uint64 `json:"errors"`
	RedisErrors  uint64 `json:"redisErrors"`
	Bypassed     uint64 `json:"bypassed"`
	Merged       uint64 `json:"merged"`
	Entries      int    `json:"entries"`
	Bytes        int64  `json:"bytes"`
	RedisOpen    bool   `json:"redisOpen"`
	RedisEnabled bool   `json:"redisEnabled"`
}

// Manager owns the L1 and the optional L2 of the cache.
type Manager struct {
	prefix      string
	redisPrefix string
	redis       redis.UniversalClient
	maxEntries  int
	maxBytes    int64
	ttl         time.Duration
	jitter      float64
	timeout     time.Duration
	breakerMax  int
	breakerCool time.Duration
	logger      *slog.Logger
	group       singleflight.Group

	mu      sync.Mutex
	entries map[string]*l1Entry
	order   *list.List
	bytes   int64

	nsMu    sync.Mutex
	nsState map[string]*namespaceState

	breakerMu       sync.Mutex
	breakerFailures int
	breakerOpenTill time.Time

	hitsL1      atomic.Uint64
	hitsL2      atomic.Uint64
	misses      atomic.Uint64
	loads       atomic.Uint64
	errors      atomic.Uint64
	redisErrors atomic.Uint64
	bypassed    atomic.Uint64
	merged      atomic.Uint64
}

type l1Entry struct {
	key     string
	value   []byte
	expires time.Time
	elem    *list.Element
}

type namespaceState struct {
	localVersion atomic.Uint64
	dirty        atomic.Bool
	mu           sync.Mutex
}

// New builds a Manager.
func New(opts Options) *Manager {
	prefix := cleanPrefix(opts.Prefix)
	if prefix == "" {
		prefix = "miuno"
	}
	redisPrefix := cleanPrefix(opts.RedisPrefix)
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	jitter := opts.Jitter
	if jitter < 0 {
		jitter = DefaultJitter
	}
	if jitter > 0.5 {
		jitter = 0.5
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	threshold := opts.BreakerThreshold
	if threshold <= 0 {
		threshold = DefaultBreakerThreshold
	}
	cooldown := opts.BreakerCooldown
	if cooldown <= 0 {
		cooldown = DefaultBreakerCooldown
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		prefix:      prefix,
		redisPrefix: redisPrefix,
		redis:       opts.Redis,
		maxEntries:  maxEntries,
		maxBytes:    maxBytes,
		ttl:         ttl,
		jitter:      jitter,
		timeout:     timeout,
		breakerMax:  threshold,
		breakerCool: cooldown,
		logger:      logger,
		entries:     map[string]*l1Entry{},
		order:       list.New(),
		nsState:     map[string]*namespaceState{},
	}
}

func cleanPrefix(prefix string) string {
	return strings.Trim(strings.TrimSpace(prefix), ":")
}

func (m *Manager) keyPrefix(namespace, version string) string {
	parts := []string{m.prefix}
	if m.redisPrefix != "" {
		parts = append(parts, m.redisPrefix)
	}
	parts = append(parts, "cache", cleanNamespace(namespace), version)
	return strings.Join(parts, ":")
}

func (m *Manager) versionKey(namespace string) string {
	parts := []string{m.prefix}
	if m.redisPrefix != "" {
		parts = append(parts, m.redisPrefix)
	}
	parts = append(parts, "cache-version", cleanNamespace(namespace))
	return strings.Join(parts, ":")
}

func (m *Manager) namespaceState(namespace string) *namespaceState {
	m.nsMu.Lock()
	defer m.nsMu.Unlock()
	state := m.nsState[namespace]
	if state == nil {
		state = &namespaceState{}
		m.nsState[namespace] = state
	}
	return state
}

// Version answers the version of a namespace.
//
// A local cache starts at version zero. A shared cache asks the Redis for its
// version and creates a random generation when the key is missing, so that
// keys left in the Redis before the version key disappeared are not reused.
func (m *Manager) Version(ctx context.Context, namespace string) (string, error) {
	state := m.namespaceState(namespace)
	if m.redis == nil {
		return strconv.FormatUint(state.localVersion.Load(), 10), nil
	}

	if !m.allowRedis() {
		return "", ErrCircuitOpen
	}

	if state.dirty.Load() {
		state.mu.Lock()
		if state.dirty.Load() {
			if err := m.bumpRedis(ctx, namespace); err != nil {
				state.mu.Unlock()
				return "", err
			}
			state.dirty.Store(false)
		}
		state.mu.Unlock()
	}

	version, err := m.readVersion(ctx, namespace)
	if err != nil {
		return "", err
	}
	return version, nil
}

func (m *Manager) readVersion(parent context.Context, namespace string) (string, error) {
	ctx, cancel := m.redisContext(parent)
	defer cancel()

	key := m.versionKey(namespace)
	version, err := m.redis.Get(ctx, key).Result()
	if errors.Is(err, redis.Nil) {
		seed := newGenerationSeed()
		script := `local value = redis.call('GET', KEYS[1])
if not value then
  redis.call('SET', KEYS[1], ARGV[1])
  return ARGV[1]
end
return value`
		version, err = m.redis.Eval(ctx, script, []string{key}, seed).Text()
		if err != nil {
			m.recordRedisError(err)
			return "", err
		}
		m.recordRedisSuccess()
		return version, nil
	}
	if err != nil {
		m.recordRedisError(err)
		return "", err
	}
	m.recordRedisSuccess()
	return version, nil
}

func (m *Manager) bumpRedis(parent context.Context, namespace string) error {
	ctx, cancel := m.redisContext(parent)
	defer cancel()

	key := m.versionKey(namespace)
	seed := newGenerationSeed()
	script := `local value = redis.call('GET', KEYS[1])
if not value then
  local next = tonumber(ARGV[1])
  redis.call('SET', KEYS[1], next + 1)
  return next + 1
end
return redis.call('INCR', KEYS[1])`
	if err := m.redis.Eval(ctx, script, []string{key}, seed).Err(); err != nil {
		m.recordRedisError(err)
		return err
	}
	m.recordRedisSuccess()
	return nil
}

func newGenerationSeed() string {
	// Redis Lua numbers are doubles; a 32-bit seed stays exact and starts
	// far above the small numbers of an earlier generation.
	limit := big.NewInt(2_000_000_000)
	value, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return strconv.FormatInt(time.Now().UnixNano()%1_000_000_000+1_000_000_000, 10)
	}
	return value.Add(value, big.NewInt(1_000_000_000)).String()
}

// Bump takes the namespace to a new generation.
//
// The process-wide L1 is cleared before the call returns. A shared cache
// increments the version in the Redis; when that write fails, the namespace
// stays dirty and every later read retries the increment before it is
// allowed to use the cache again.
func (m *Manager) Bump(ctx context.Context, namespace string) error {
	m.dropNamespace(namespace)

	state := m.namespaceState(namespace)
	state.localVersion.Add(1)
	if m.redis == nil {
		return nil
	}

	state.mu.Lock()
	defer state.mu.Unlock()
	if err := m.bumpRedis(ctx, namespace); err != nil {
		state.dirty.Store(true)
		return err
	}
	state.dirty.Store(false)
	return nil
}

func (m *Manager) redisContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, m.timeout)
}

func (m *Manager) allowRedis() bool {
	m.breakerMu.Lock()
	defer m.breakerMu.Unlock()
	if m.breakerOpenTill.IsZero() {
		return true
	}
	if time.Now().Before(m.breakerOpenTill) {
		return false
	}
	// The cooldown ended. One caller probes the Redis; the breaker strokes
	// stay counted until the probe answers.
	return true
}

func (m *Manager) redisOpen() bool {
	m.breakerMu.Lock()
	defer m.breakerMu.Unlock()
	return !m.breakerOpenTill.IsZero() && time.Now().Before(m.breakerOpenTill)
}

func (m *Manager) recordRedisSuccess() {
	m.breakerMu.Lock()
	m.breakerFailures = 0
	m.breakerOpenTill = time.Time{}
	m.breakerMu.Unlock()
}

func (m *Manager) recordRedisError(err error) {
	m.redisErrors.Add(1)
	m.breakerMu.Lock()
	m.breakerFailures++
	if m.breakerFailures >= m.breakerMax {
		wasOpen := !m.breakerOpenTill.IsZero() && time.Now().Before(m.breakerOpenTill)
		m.breakerOpenTill = time.Now().Add(m.breakerCool)
		if !wasOpen {
			m.logger.Warn("the performance cache circuit opened", "error", err)
		}
	}
	m.breakerMu.Unlock()
}

// Get answers with a cached value and whether it was found.
//
// A value that fails validation is removed and treated as a miss.
func (m *Manager) Get(ctx context.Context, namespace, key string, validate func([]byte) bool) ([]byte, bool, error) {
	if m.redis != nil && m.redisOpen() {
		m.bypassed.Add(1)
		return nil, false, nil
	}
	version, err := m.Version(ctx, namespace)
	if err != nil {
		m.bypassed.Add(1)
		return nil, false, err
	}
	cacheKey := m.keyPrefix(namespace, version) + ":" + key
	if value, ok := m.l1Get(cacheKey); ok {
		if validate == nil || validate(value) {
			m.hitsL1.Add(1)
			return value, true, nil
		}
		m.l1Delete(cacheKey)
	}

	if m.redis != nil && m.allowRedis() {
		redisKey := m.redisKey(cacheKey)
		value, err := m.redisGet(ctx, redisKey)
		switch {
		case err == nil:
			if validate == nil || validate(value) {
				m.hitsL2.Add(1)
				m.l1Set(cacheKey, value)
				return value, true, nil
			}
			m.redisDelete(ctx, redisKey)
			m.misses.Add(1)
			return nil, false, nil
		case errors.Is(err, redis.Nil):
			// A miss.
		default:
			m.bypassed.Add(1)
		}
	}
	m.misses.Add(1)
	return nil, false, nil
}

// Put stores a value in the L1 and, when available, in the Redis L2.
func (m *Manager) Put(ctx context.Context, namespace, key string, value []byte) error {
	version, err := m.Version(ctx, namespace)
	if err != nil {
		m.bypassed.Add(1)
		return err
	}
	cacheKey := m.keyPrefix(namespace, version) + ":" + key
	if !m.l1Set(cacheKey, value) {
		return nil
	}
	if m.redis != nil && m.allowRedis() {
		if err := m.redisSet(ctx, m.redisKey(cacheKey), value); err != nil {
			m.recordRedisError(err)
			return nil
		}
		m.recordRedisSuccess()
	}
	return nil
}

// Invalidate takes a key out of the cache.
func (m *Manager) Invalidate(ctx context.Context, namespace, key string) {
	m.dropKey(namespace, key)
	if m.redis == nil || !m.allowRedis() {
		return
	}
	version, err := m.Version(ctx, namespace)
	if err != nil {
		return
	}
	m.redisDelete(ctx, m.redisKey(m.keyPrefix(namespace, version)+":"+key))
}

// GetOrLoad returns a cached value or loads it once for concurrent callers.
//
// The loader writes the value only under the version it read before the
// load began. If the version cannot be read, the loader is called directly
// and nothing is cached.
func (m *Manager) GetOrLoad(ctx context.Context, namespace, key string, validate func([]byte) bool, loader func(context.Context) ([]byte, error)) ([]byte, error) {
	namespace = cleanNamespace(namespace)
	flightKey := namespace + "\x00" + key
	value, err, shared := m.group.Do(flightKey, func() (any, error) {
		version, versionErr := m.Version(ctx, namespace)
		if versionErr != nil {
			m.bypassed.Add(1)
			return m.callLoader(ctx, loader)
		}
		return m.loadAtVersion(ctx, namespace, version, key, validate, loader)
	})
	if shared {
		m.merged.Add(1)
	}
	if err != nil {
		return nil, err
	}
	raw, ok := value.([]byte)
	if !ok {
		m.errors.Add(1)
		return nil, errors.New("perfcache: the loader answered an unexpected value")
	}
	return raw, nil
}

// GetOrLoadVersion returns a cached value under a version the caller read
// from its source of truth.
//
// The version is part of the cache key. A caller that cannot read the version
// calls its loader directly instead of calling this method. The namespace
// version in the Redis is not used, which lets an object whose durable
// version lives in PostgreSQL invalidate every node at once.
func (m *Manager) GetOrLoadVersion(ctx context.Context, namespace, version, key string, validate func([]byte) bool, loader func(context.Context) ([]byte, error)) ([]byte, error) {
	namespace = cleanNamespace(namespace)
	if version == "" {
		return m.callLoader(ctx, loader)
	}
	flightKey := namespace + "\x00" + version + "\x00" + key
	value, err, shared := m.group.Do(flightKey, func() (any, error) {
		return m.loadAtVersion(ctx, namespace, version, key, validate, loader)
	})
	if shared {
		m.merged.Add(1)
	}
	if err != nil {
		return nil, err
	}
	raw, ok := value.([]byte)
	if !ok {
		m.errors.Add(1)
		return nil, errors.New("perfcache: the loader answered an unexpected value")
	}
	return raw, nil
}

func (m *Manager) callLoader(ctx context.Context, loader func(context.Context) ([]byte, error)) ([]byte, error) {
	result, err := loader(ctx)
	if err != nil {
		m.errors.Add(1)
		return nil, err
	}
	m.loads.Add(1)
	return result, nil
}

func (m *Manager) loadAtVersion(ctx context.Context, namespace, version, key string, validate func([]byte) bool, loader func(context.Context) ([]byte, error)) ([]byte, error) {
	if m.redis != nil && m.redisOpen() {
		m.bypassed.Add(1)
		return m.callLoader(ctx, loader)
	}

	cacheKey := m.keyPrefix(namespace, version) + ":" + key
	if value, ok := m.l1Get(cacheKey); ok {
		if validate == nil || validate(value) {
			m.hitsL1.Add(1)
			return value, nil
		}
		m.l1Delete(cacheKey)
	}

	if m.redis != nil && m.allowRedis() {
		redisKey := m.redisKey(cacheKey)
		value, err := m.redisGet(ctx, redisKey)
		switch {
		case err == nil:
			if validate == nil || validate(value) {
				m.hitsL2.Add(1)
				m.l1Set(cacheKey, value)
				return value, nil
			}
			m.redisDelete(ctx, redisKey)
		case errors.Is(err, redis.Nil):
			// A miss.
		default:
			// The cache is degraded. The database load below still serves
			// the request, and the breaker bounds the later attempts.
		}
	}

	m.misses.Add(1)
	value, err := loader(ctx)
	if err != nil {
		m.errors.Add(1)
		return nil, err
	}
	m.loads.Add(1)
	if validate != nil && !validate(value) {
		m.errors.Add(1)
		return nil, errors.New("perfcache: the loader answered an invalid value")
	}

	m.l1Set(cacheKey, value)
	if m.redis != nil && m.allowRedis() {
		if err := m.redisSet(ctx, m.redisKey(cacheKey), value); err == nil {
			m.recordRedisSuccess()
		} else {
			m.recordRedisError(err)
		}
	}
	return value, nil
}

// GetJSON returns a JSON value from the cache or loads it.
func GetJSON[T any](ctx context.Context, manager *Manager, namespace, key string, loader func(context.Context) (T, error)) (T, error) {
	var zero T
	if manager == nil {
		return loader(ctx)
	}
	raw, err := manager.GetOrLoad(ctx, namespace, key,
		func(value []byte) bool {
			var probe T
			return json.Unmarshal(value, &probe) == nil
		},
		func(ctx context.Context) ([]byte, error) {
			value, err := loader(ctx)
			if err != nil {
				return nil, err
			}
			return json.Marshal(value)
		})
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		manager.errors.Add(1)
		return zero, fmt.Errorf("perfcache: decode the cached value: %w", err)
	}
	return out, nil
}

// GetJSONVersion returns a JSON value cached under a version the caller read
// from the source of truth.
func GetJSONVersion[T any](ctx context.Context, manager *Manager, namespace, version, key string, loader func(context.Context) (T, error)) (T, error) {
	var zero T
	if manager == nil {
		return loader(ctx)
	}
	raw, err := manager.GetOrLoadVersion(ctx, namespace, version, key,
		func(value []byte) bool {
			var probe T
			return json.Unmarshal(value, &probe) == nil
		},
		func(ctx context.Context) ([]byte, error) {
			value, err := loader(ctx)
			if err != nil {
				return nil, err
			}
			return json.Marshal(value)
		})
	if err != nil {
		return zero, err
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		manager.errors.Add(1)
		return zero, fmt.Errorf("perfcache: decode the cached value: %w", err)
	}
	return out, nil
}

// PutJSON stores a JSON value.
func PutJSON[T any](ctx context.Context, manager *Manager, namespace, key string, value T) error {
	if manager == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("perfcache: encode the cached value: %w", err)
	}
	return manager.Put(ctx, namespace, key, raw)
}

func (m *Manager) redisKey(cacheKey string) string {
	return cacheKey
}

func (m *Manager) redisGet(parent context.Context, key string) ([]byte, error) {
	ctx, cancel := m.redisContext(parent)
	defer cancel()
	value, err := m.redis.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			m.recordRedisSuccess()
			return nil, redis.Nil
		}
		m.recordRedisError(err)
		return nil, err
	}
	m.recordRedisSuccess()
	return value, nil
}

func (m *Manager) redisSet(parent context.Context, key string, value []byte) error {
	ctx, cancel := m.redisContext(parent)
	defer cancel()
	return m.redis.Set(ctx, key, value, m.lifetime()).Err()
}

func (m *Manager) redisDelete(parent context.Context, key string) {
	ctx, cancel := m.redisContext(parent)
	defer cancel()
	if err := m.redis.Del(ctx, key).Err(); err != nil {
		m.recordRedisError(err)
	}
}

func (m *Manager) lifetime() time.Duration {
	if m.jitter == 0 {
		return m.ttl
	}
	// Jitter comes from the clock's nanoseconds rather than a shared random
	// source: a few bits of variation are all the staggered expiry needs.
	span := int64(float64(m.ttl) * m.jitter * 2)
	if span <= 0 {
		return m.ttl
	}
	offset := time.Now().UnixNano()%span - span/2
	return m.ttl + time.Duration(offset)
}

func (m *Manager) l1Get(key string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[key]
	if !ok {
		return nil, false
	}
	if !entry.expires.IsZero() && !time.Now().Before(entry.expires) {
		m.removeLocked(entry)
		return nil, false
	}
	m.order.MoveToFront(entry.elem)
	out := make([]byte, len(entry.value))
	copy(out, entry.value)
	return out, true
}

func (m *Manager) l1Set(key string, value []byte) bool {
	if int64(len(value)) > m.maxBytes {
		return false
	}
	copyValue := make([]byte, len(value))
	copy(copyValue, value)

	m.mu.Lock()
	defer m.mu.Unlock()
	if existing, ok := m.entries[key]; ok {
		m.bytes -= int64(len(existing.value))
		existing.value = copyValue
		existing.expires = time.Now().Add(m.lifetime())
		m.bytes += int64(len(copyValue))
		m.order.MoveToFront(existing.elem)
		m.evictLocked()
		return true
	}
	entry := &l1Entry{
		key:     key,
		value:   copyValue,
		expires: time.Now().Add(m.lifetime()),
	}
	entry.elem = m.order.PushFront(entry)
	m.entries[key] = entry
	m.bytes += int64(len(copyValue))
	m.evictLocked()
	return true
}

func (m *Manager) l1Delete(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if entry, ok := m.entries[key]; ok {
		m.removeLocked(entry)
	}
}

func (m *Manager) removeLocked(entry *l1Entry) {
	delete(m.entries, entry.key)
	m.order.Remove(entry.elem)
	m.bytes -= int64(len(entry.value))
	if m.bytes < 0 {
		m.bytes = 0
	}
}

func (m *Manager) evictLocked() {
	for len(m.entries) > m.maxEntries || m.bytes > m.maxBytes {
		back := m.order.Back()
		if back == nil {
			return
		}
		entry, ok := back.Value.(*l1Entry)
		if !ok {
			m.order.Remove(back)
			continue
		}
		m.removeLocked(entry)
	}
}

func (m *Manager) dropNamespace(namespace string) {
	needle := ":cache:" + cleanNamespace(namespace) + ":"
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, entry := range m.entries {
		if strings.Contains(key, needle) {
			m.removeLocked(entry)
		}
	}
}

func (m *Manager) dropKey(namespace, key string) {
	needle := ":cache:" + cleanNamespace(namespace) + ":"
	suffix := ":" + key
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, entry := range m.entries {
		if strings.Contains(k, needle) && strings.HasSuffix(k, suffix) {
			m.removeLocked(entry)
		}
	}
}

func cleanNamespace(namespace string) string {
	return strings.TrimSpace(strings.ReplaceAll(namespace, ":", "_"))
}

// BumpNamespace invalidates every entry of a namespace.
func (m *Manager) BumpNamespace(ctx context.Context, namespace string) error {
	return m.Bump(ctx, namespace)
}

// DropNamespace drops the local L1 of a namespace without changing a shared
// version. It is used by an object whose durable version already changed in
// the source of truth and whose cache keys carry that version.
func (m *Manager) DropNamespace(namespace string) {
	m.dropNamespace(namespace)
}

// Stats answers a snapshot of the counters and the current L1 size.
func (m *Manager) Stats() Stats {
	m.mu.Lock()
	entries := len(m.entries)
	bytes := m.bytes
	m.mu.Unlock()
	return Stats{
		HitsL1:       m.hitsL1.Load(),
		HitsL2:       m.hitsL2.Load(),
		Misses:       m.misses.Load(),
		Loads:        m.loads.Load(),
		Errors:       m.errors.Load(),
		RedisErrors:  m.redisErrors.Load(),
		Bypassed:     m.bypassed.Load(),
		Merged:       m.merged.Load(),
		Entries:      entries,
		Bytes:        bytes,
		RedisOpen:    m.redisOpen(),
		RedisEnabled: m.redis != nil,
	}
}

// Close closes the Redis client when the Manager owns one.
func (m *Manager) Close() error {
	if m.redis == nil {
		return nil
	}
	return m.redis.Close()
}
