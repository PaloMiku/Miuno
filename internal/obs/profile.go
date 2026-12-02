/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package obs

import (
	"errors"
	"expvar"
	"net"
	"net/http"
	"net/http/pprof"
	"runtime"
	"sync"
)

// The paths of the observations of the instance.
//
// They are the paths that the packages of the standard library bind on the
// default router, and the instance keeps them, because the tools that read them
// - `go tool pprof`, `go tool trace`, `curl` - were written against them and know
// no other.
const (
	// pprofPath is the subtree of the profile of the runtime.
	pprofPath = "/debug/pprof/"

	// expvarPath is the path of the variables of the process.
	expvarPath = "/debug/vars"

	// goroutinesVar is the name of the number of the goroutines of the
	// process in the document of the variables.
	//
	// It is the name that the packages of Go use for the same number, so an
	// operator who reads the document of one instance reads the document of
	// another the same way.
	goroutinesVar = "goroutines"
)

// ErrNotLoopback is returned when an observation is asked to listen on an
// address of another machine.
//
// The profile of the instance holds the stack of every goroutine, the command
// line of the process and the heap, so an address that another machine may
// reach is a disclosure of the internals of the instance. A proxy answers a path
// that it does not know by passing it on, and the path of the profile is the
// path that Go binds by default, so the refusal is made here, where the address
// is chosen, rather than asked of the configuration of every operator.
var ErrNotLoopback = errors.New("obs: the address of an observation must be a loopback address")

// portIsZero reports whether the address asks the machine for a port.
//
// An address that the machine chooses a port for is not one address: two
// listeners that both ask for a port get two ports, so the two halves of the
// profile may name it twice and still be told apart. The address is read as a
// host and a port rather than as a string, because `:0` and `127.0.0.1:0` are
// the same request to the machine and not the same text.
func portIsZero(addr string) bool {
	_, port, err := net.SplitHostPort(addr)
	return err == nil && port == "0"
}

// IsLoopback reports whether the address names the loopback interface of the
// machine.
//
// The empty address is not a loopback address. It is the address that switches
// an observation off, and a caller that read it as loopback would serve the
// profile on the address of everything rather than on no address at all.
func IsLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}

	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// publishOnce guards the numbers that this package publishes, because the
// handlers are built once per profile and an instance may serve one profile
// only: a number that is published twice under one name is a program that stops
// in its `init`, and a test that builds a second profile would stop there.
var publishOnce sync.Once

// profileHandler answers with the router of the profile of the runtime.
//
// The paths are the ones that the package `net/http/pprof` registers on
// `http.DefaultServeMux`, written out here so that they are read in one place
// rather than in the source of the standard library:
//
//	/debug/pprof/          the index of the profiles
//	/debug/pprof/cmdline   the command line of the process
//	/debug/pprof/profile   a sample of the CPU
//	/debug/pprof/symbol    the lookup of a symbol of the process
//	/debug/pprof/trace     a trace of the runtime
//	/debug/pprof/<name>    a profile of the runtime by its name
//
// The profile that is asked for by its name is answered by the handler of the
// standard library, which holds the names of the runtime - allocs, block,
// goroutine, heap, mutex, threadcreate - and refuses a name that the runtime
// does not hold. The names are registered one at a time rather than by serving
// the whole subtree with one handler, because the index is registered on the
// subtree, and the router of Go does not let a second pattern answer a path that
// the first one already answers.
//
// Source: net/http/pprof
func profileHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc(pprofPath, pprof.Index)
	mux.HandleFunc(pprofPath+"cmdline", pprof.Cmdline)
	mux.HandleFunc(pprofPath+"profile", pprof.Profile)
	mux.HandleFunc(pprofPath+"symbol", pprof.Symbol)
	mux.HandleFunc(pprofPath+"trace", pprof.Trace)

	for _, name := range []string{
		"allocs",
		"block",
		"goroutine",
		"heap",
		"mutex",
		"threadcreate",
	} {
		mux.Handle(pprofPath+name, pprof.Handler(name))
	}

	return mux
}

// varsHandler answers with the router of the variables of the process.
//
// The path is the one that the package `net/http/expvar` binds on the default
// router, and the handler is the handler of that package, so the document is the
// document of the standard library rather than a copy of it. The document holds
// the variables that the package `expvar` registers in its `init` of every
// program of Go - `cmdline` and `memstats`, which is where the size of the heap
// of the instance is read - and it holds whatever the packages of the instance
// publish.
//
// Source: net/http/expvar, expvar
func varsHandler() http.Handler {
	publish()

	mux := http.NewServeMux()
	mux.Handle(expvarPath, expvar.Handler())
	return mux
}

// publish publishes the numbers of the process that the standard library does
// not publish.
//
// The number of the goroutines is the one number that an operator reads first,
// and the package `expvar` leaves it to the reader of the document, so it is
// published here. It is read at the moment of the request rather than counted,
// because the number of the goroutines of the process is not a counter that the
// instance can keep: a counter that the instance increments would drift from the
// number that the runtime schedules.
func publish() {
	publishOnce.Do(func() {
		expvar.Publish(goroutinesVar, expvar.Func(func() any { return runtime.NumGoroutine() }))
	})
}
