/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import "strconv"

// Param is one parameter of an endpoint.
//
// The fields are the ones the upstream backend answers with, which is what
// the console of the API of the frontend shows. The fields after the type
// are the rules the upstream schema holds for the parameter, and the
// dispatcher uses them before the handler of the endpoint runs.
type Param struct {
	// Name is the name of the parameter.
	Name string
	// Type is the type of the parameter, as the upstream backend names it.
	//
	// The upstream backend writes the type with a capital letter, and falls
	// back to a text when the parameter names no type.
	Type string
	// Required says that the request has to carry the parameter.
	//
	// The upstream schema writes it as the list of the names of the
	// parameters that a request has to carry, and the port keeps the same
	// rule for one parameter.
	Required bool
	// Nullable says that the parameter may hold nothing.
	Nullable bool
	// Enum holds the values the parameter may take, when the schema names
	// them. An empty list means that the schema names no values, which is
	// not the same as a schema that allows any value.
	Enum []string
	// MinLength and MaxLength hold the limits of the length of a text, when
	// the schema names them. A limit of zero means that the schema names
	// none.
	MinLength int
	MaxLength int
	// Minimum and Maximum hold the limits of a number, when the schema
	// names them. The second value tells whether a limit was named, so
	// that a limit of zero is a limit and not the absence of one.
	Minimum    float64
	Maximum    float64
	HasMinimum bool
	HasMaximum bool
	// Default is the value the schema names for the parameter, when it
	// names one. The second value tells whether a value was named, so that
	// an empty text is a value and not the absence of one.
	Default    string
	HasDefault bool
	// Alternatives holds the names of the parameters that are the
	// alternatives of this one.
	//
	// The upstream backend writes the endpoints that accept one of several
	// shapes of the request as the branches of an `anyOf`, and a request that
	// holds one of the branches is a request the endpoint accepts: the
	// parameter of another branch is not missing.
	//
	// The list is empty for a parameter that is not an alternative of
	// another one.
	Alternatives []string
	// Properties describes the known fields of an object parameter.
	Properties []Param
}

// ParamsOf returns the parameters of the endpoint with the given name.
//
// The second value tells whether the instance has an endpoint with that name
// at all. An endpoint that takes no parameters has an empty list, which is not
// the same as an endpoint that does not exist.
//
// The table is one table: the parameters of the endpoints of the upstream
// backend and the parameters of the endpoints that the port owns are written
// into the same file, so that a caller does not have to know which of them
// knows the endpoint, and so that an endpoint that is described twice cannot
// exist.
func ParamsOf(name string) ([]Param, bool) {
	params, ok := EndpointParams[name]
	return params, ok
}

// CoerceParams turns the parameters that arrived as text into the types that
// the endpoint declares.
//
// The upstream backend reads a request of the query string and of a form
// with a validator that turns the text into the type that the schema
// declares (the `coerceTypes` of the ajv of the upstream), so
// `?limit=20&blocked=false` reaches an endpoint as the number and the
// boolean of them. The query string of a request and the form of it carry
// text and nothing else, so the port converts here rather than in each
// endpoint, which would leave 412 endpoints to remember the rule separately.
//
// A text that does not convert is left as it is. The endpoint then refuses it
// the way it refuses any other value that it does not know, and the envelope of
// the refusal is the one of the upstream backend.
//
// Source: packages/backend/src/server/api/endpoint-base.ts (the `ajv`
// instance of the upstream).
func CoerceParams(name string, params Params) {
	declared, ok := ParamsOf(name)
	if !ok {
		return
	}

	for _, param := range declared {
		raw, present := params[param.Name]
		if !present {
			continue
		}
		text, ok := raw.(string)
		if !ok {
			continue
		}

		switch param.Type {
		case "Integer", "Number":
			// The upstream backend reads every number of a JSON body as a
			// float64, and the endpoints of the port read them the same way.
			if number, err := strconv.ParseFloat(text, 64); err == nil {
				params[param.Name] = number
			}
		case "Boolean":
			switch text {
			case "true", "1":
				params[param.Name] = true
			case "false", "0":
				params[param.Name] = false
			}
		}
	}
}
