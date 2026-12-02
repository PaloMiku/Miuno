/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package metrics

import (
	"math"
	"slices"
	"sync"
	"sync/atomic"
)

// Counter is a measure that only grows.
//
// The value is kept as the bits of a float in an atomic word, so that a
// counter is added to without a lock on the path of a request. Prometheus
// spells the value of a counter as a float, so the counter is a float all the
// way down rather than an integer that is turned into one at the end.
type Counter struct {
	bits atomic.Uint64
	// read asks another object for the value, and it answers with NaN when
	// the object has no value to give. The counter of the collections of the
	// garbage is the one that is asked rather than added to.
	read     func() float64
	readable bool
}

// Add adds to the counter.
//
// A delta that is negative or NaN is ignored: a counter that goes down makes
// the rate between two scrapes meaningless, and the reader of the document
// would rather lose the sample of a caller that cannot count than the series.
func (c *Counter) Add(delta float64) {
	if delta < 0 || math.IsNaN(delta) {
		return
	}
	addFloat(&c.bits, delta)
}

// Inc adds one to the counter.
func (c *Counter) Inc() { c.Add(1) }

// Value returns the value of the counter.
func (c *Counter) Value() float64 {
	if c.readable {
		return c.read()
	}
	return math.Float64frombits(c.bits.Load())
}

// Gauge is a measure that goes up and down.
//
// One of the two sources is set: the value the caller keeps here, or the value
// another object is asked for at every write.
type Gauge struct {
	value atomic.Uint64
	// read asks another object for the value, and it may answer with NaN when
	// the object has no value to give.
	read func() float64
}

// NewGauge returns a gauge that holds its value.
func NewGauge() *Gauge { return &Gauge{} }

// NewGaugeFunc returns a gauge whose value is asked for at every scrape.
//
// The value is not asked for when the gauge is written, and that is the
// point: the pool of the database and the queues hold what they hold at the
// moment of the scrape, and a copy taken between two scrapes is a fact about
// the past that the reader cannot tell from a fact about the present.
func NewGaugeFunc(read func() float64) *Gauge { return &Gauge{read: read} }

// Set sets the value of the gauge.
//
// A gauge that is asked for its value ignores the value it is handed.
func (g *Gauge) Set(value float64) {
	if g.read != nil {
		return
	}
	g.value.Store(math.Float64bits(value))
}

// Add adds to the value of the gauge.
func (g *Gauge) Add(delta float64) {
	if g.read != nil {
		return
	}
	addFloat(&g.value, delta)
}

// Inc adds one to the gauge.
func (g *Gauge) Inc() { g.Add(1) }

// Dec takes one away from the gauge.
func (g *Gauge) Dec() { g.Add(-1) }

// Value returns the value of the gauge.
func (g *Gauge) Value() float64 {
	if g.read != nil {
		return g.read()
	}
	return math.Float64frombits(g.value.Load())
}

// addFloat adds to a float that is kept as the bits of it.
//
// The loop is the compare and swap of the atomic word, which turns a lock out
// of the way of the writer of a measure.
func addFloat(acc *atomic.Uint64, delta float64) {
	for {
		old := acc.Load()
		next := math.Float64bits(math.Float64frombits(old) + delta)
		if acc.CompareAndSwap(old, next) {
			return
		}
	}
}

// Histogram is the distribution of a measure over the buckets it declares.
//
// A sample above the last bound is held in no bucket, and it is still counted
// and still added to the sum, because the count of a histogram is the number
// of the samples rather than the number of the buckets that took them.
type Histogram struct {
	count atomic.Uint64
	sum   atomic.Uint64

	bounds  []float64
	buckets []atomic.Uint64
}

// NewHistogram returns a histogram of the given buckets.
//
// The bounds are the upper limits of the buckets, they are copied and sorted,
// and the bucket that holds the samples above the last bound is not among
// them: the exposition format writes it under the bound `+Inf`, and it always
// holds the count of the samples.
func NewHistogram(bounds []float64) *Histogram {
	sorted := slices.Clone(bounds)
	slices.Sort(sorted)
	return &Histogram{
		bounds:  sorted,
		buckets: make([]atomic.Uint64, len(sorted)),
	}
}

// Observe records one sample.
func (h *Histogram) Observe(value float64) {
	h.count.Add(1)
	addFloat(&h.sum, value)

	// The first bound the sample does not pass is the bucket of the sample. A
	// sample of NaN passes no comparison and falls in no bucket, the way the
	// client library of Prometheus counts it.
	for i, bound := range h.bounds {
		if value <= bound {
			h.buckets[i].Add(1)
			return
		}
	}
}

// snapshot returns the number of the samples, the sum of them and the count
// of every bucket, in the order of the bounds.
func (h *Histogram) snapshot() (uint64, float64, []uint64) {
	buckets := make([]uint64, len(h.buckets))
	for i := range h.buckets {
		buckets[i] = h.buckets[i].Load()
	}
	return h.count.Load(), math.Float64frombits(h.sum.Load()), buckets
}

// Label is one label of a series.
type Label struct {
	Name  string
	Value string
}

// L returns a label of a series.
func L(name, value string) Label { return Label{Name: name, Value: value} }

// The types of the exposition format that the package writes.
//
// The format names more of them, and a reader that finds one of the names
// below expects the shape it names and no other.
const (
	typeCounter   = "counter"
	typeGauge     = "gauge"
	typeHistogram = "histogram"
)

// series is one declaration of the registry: a name, the values of its labels,
// and the measure those values point at.
type series interface {
	// name is the name of the series, which is the name of the entry of the
	// registry it is written under.
	name() string
	writeTo(buf *buffer)
}

// declare adds a series to the registry and answers with it.
//
// Every series of a name shares the entry of that name, which holds the help
// text and the type that are written once for all of them.
func declare[C any](kind, name, help string, labels []Label, value C, write func(*buffer, []Label, C)) *typed[C] {
	validateName(name)
	validateLabels(labels)
	sorted := sortedLabels(labels)

	mu.Lock()
	defer mu.Unlock()

	entry, ok := metrics[name]
	if !ok {
		entry = &metric{help: help, kind: kind, values: map[string]struct{}{}}
		metrics[name] = entry
		names = append(names, name)
	}
	if entry.kind != kind {
		panic("metrics: " + name + " is declared as a " + entry.kind + " and as a " + kind)
	}
	if entry.help != help {
		panic("metrics: " + name + " is declared with two help texts")
	}

	// Two series of one name with the same values of their labels are one
	// series that holds two values, which no reader of the format may tell
	// apart. The second one never comes into being.
	key := identity(sorted)
	if _, taken := entry.values[key]; taken {
		panic("metrics: " + name + " is declared twice with the labels " + key)
	}
	entry.values[key] = struct{}{}

	series := &typed[C]{metric: name, labels: sorted, value: value, write: write}
	entry.series = append(entry.series, series)
	return series
}

// typed is a series of one kind of the exposition format.
type typed[C any] struct {
	metric string
	labels []Label
	value  C
	write  func(*buffer, []Label, C)
}

func (s *typed[C]) name() string        { return s.metric }
func (s *typed[C]) writeTo(buf *buffer) { s.write(buf, s.labels, s.value) }

// The handle that a declaration answers with is the series itself, and the
// caller of a declaration adds to it without reaching for the measure inside:
// the measure is kept here rather than handed out, because a caller that held it
// could declare one series and write to another.
//
// The four methods below are the ones a caller of a declaration needs for the
// three kinds that the package writes, and each of them is the call of the
// measure it holds.

// Inc adds one to a series of a counter.
//
// It panics on a series that is not a counter, because a caller that adds one to
// a gauge and a histogram is a declaration of the wrong kind.
func (s *typed[C]) Inc() {
	if c, ok := any(s.value).(*Counter); ok {
		c.Inc()
		return
	}
	panic("metrics: " + s.metric + " is not a counter")
}

// Add adds to a series of a counter.
func (s *typed[C]) Add(delta float64) {
	if c, ok := any(s.value).(*Counter); ok {
		c.Add(delta)
		return
	}
	panic("metrics: " + s.metric + " is not a counter")
}

// Set sets the value of a series of a gauge.
//
// A gauge whose value is asked for - `DeclareGaugeFunc` - ignores the value it is
// handed, which is the rule of the measure rather than of this method.
func (s *typed[C]) Set(value float64) {
	if g, ok := any(s.value).(*Gauge); ok {
		g.Set(value)
		return
	}
	panic("metrics: " + s.metric + " is not a gauge")
}

// Observe adds one sample to a series of a histogram.
func (s *typed[C]) Observe(value float64) {
	if h, ok := any(s.value).(*Histogram); ok {
		h.Observe(value)
		return
	}
	panic("metrics: " + s.metric + " is not a histogram")
}

// Value answers with the value of a series of a counter or of a gauge.
//
// It is the reader of a measure that a test asks, and the instance reads its
// measures through the document rather than through this method.
func (s *typed[C]) Value() float64 {
	switch v := any(s.value).(type) {
	case *Counter:
		return v.Value()
	case *Gauge:
		return v.Value()
	default:
		panic("metrics: " + s.metric + " has no single value")
	}
}

// metric is the entry of one name of the registry.
type metric struct {
	help   string
	kind   string
	series []series
	values map[string]struct{}
}

var (
	mu      sync.Mutex
	metrics = map[string]*metric{}
	// names keeps the order of the declaration, so that two instances that
	// run the same code answer with the same document.
	names []string
)

// Add declares a counter series.
//
// The name of the declaration carries the prefix `Add` rather than `New`
// because it is what its callers do with the series it answers with: a counter
// that was declared is a counter that the instance adds to.
func Add(name, help string, labels ...Label) *typed[*Counter] {
	c := &Counter{}
	return declare(typeCounter, name, help, labels, c, func(buf *buffer, labels []Label, c *Counter) {
		buf.sample(name, labels, c.Value())
	})
}

// DeclareGauge declares a gauge series that holds its value.
//
// The declaration is named apart from the type Gauge, because Go holds one name
// in one package: the type is the measure and the function is the declaration of
// a series of it.
func DeclareGauge(name, help string, labels ...Label) *typed[*Gauge] {
	g := NewGauge()
	return declare(typeGauge, name, help, labels, g, func(buf *buffer, labels []Label, g *Gauge) {
		buf.sample(name, labels, g.Value())
	})
}

// DeclareGaugeFunc declares a gauge series whose value is asked for at every
// scrape.
func DeclareGaugeFunc(name, help string, read func() float64, labels ...Label) *typed[*Gauge] {
	g := NewGaugeFunc(read)
	return declare(typeGauge, name, help, labels, g, func(buf *buffer, labels []Label, g *Gauge) {
		buf.sample(name, labels, g.Value())
	})
}

// DeclareHistogram declares a histogram series.
func DeclareHistogram(name, help string, bounds []float64, labels ...Label) *typed[*Histogram] {
	h := NewHistogram(bounds)
	return declare(typeHistogram, name, help, labels, h, func(buf *buffer, labels []Label, h *Histogram) {
		buf.histogram(name, labels, h)
	})
}
