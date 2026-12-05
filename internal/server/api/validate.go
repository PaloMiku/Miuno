/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ValidateParams holds the parameters of a request to the rules that the
// schema of the endpoint declares, and answers the first rule that the
// request breaks.
//
// The upstream backend validates a request against the JSON schema of the
// endpoint before the endpoint runs (the `ajv` instance of the
// endpoint-base), and a request that breaks a rule never reaches the
// endpoint. The port does the same here, so that the rule of a parameter
// lives in one place: the schema of the upstream backend, read by the
// generator of the parameters.
//
// The order of the checks is the order of the upstream schema: the defaults
// are applied first, so that a parameter that the schema gives a value to
// passes its own rules with that value, and the list of the parameters that a
// request has to carry is held to before the rules of the parameters
// themselves, the way the `ajv` of the upstream holds the keyword of the list
// before the keyword of the properties. A request that leaves out a parameter
// that the schema requires and that gives another parameter a wrong value is
// refused for the parameter that it leaves out.
//
// The order of the parameters is the order of the `required` list of the
// schema for the parameters that the list names: the upstream schema writes
// the properties of an endpoint and the list of the ones that a request has
// to carry in the same order, and the upstream backend answers with the first
// of them that a request leaves out.
//
// The parameter that the schema requires is not held back anymore: it was
// held back on 2026-10-31 and it is applied since 2026-11-01. The upstream
// backend refuses a request that leaves it out with the invalid parameter
// error, and so does the port now, and the answer of the endpoint that used
// to refuse the same request in its own words is the answer of the dispatcher
// instead.
//
// One rule is held back, and this is the decision of the port (2026-10-31)
// rather than a stage of the work: the limits of a number. They are read out
// of the schema and kept in the description of the parameter (see
// `Param.HasMinimum` and `Param.HasMaximum`), and the tests of this package
// hold the decision, so that turning the rule on is a change a reader sees
// and a test fails on, not a line that moves by itself.
//
// The reason is the answer of an endpoint and not the rule of it. A limit of
// a number is a rule the port has never applied at all, so it changes the
// answers of endpoints that were never asked to change.
//
// What would justify the change is a request of a real client that the
// upstream refuses and the port accepts, because that is a gap between the
// two. One request was refused when the rule was tried, and it is not such a
// gap:
//
//   - `admin/update-meta` with `sensitiveMediaDetectionTimeout: 0`. The
//     schema of the upstream says `minimum: 1`, so the upstream refuses it
//     too, and the client of the upstream never sends it (`:min="1"` on the
//     input of `pages/admin/security.vue`).
//
// The net that would prove the change safe is the one the port already has:
// the calls of every endpoint of the registry through the dispatcher, with an
// account and anonymously, and the census of the client. Both need a
// PostgreSQL, so the change belongs on a machine that holds one, and not in
// the gate.
//
// Source: packages/backend/src/server/api/endpoint-base.ts (the `ajv`
// instance with `useDefaults: true`).
func ValidateParams(name string, params Params) error {
	declared, ok := ParamsOf(name)
	if !ok {
		return nil
	}

	applyDefaults(declared, params)

	// The list of the parameters that a request has to carry is held to
	// before the rules of the parameters themselves, the way the `ajv` of
	// the upstream holds the keyword of the list before the keyword of the
	// properties.
	for _, param := range declared {
		if _, present := params[param.Name]; present {
			continue
		}
		// A parameter that the schema requires has to be in the request.
		//
		// The upstream backend writes the endpoints that accept one of
		// several shapes of the request as the branches of an `anyOf`,
		// and a request that holds one of the branches is a request the
		// endpoint accepts: the parameter of another branch is not
		// missing.
		if param.Required && !hasAlternative(params, param) {
			return fmt.Errorf("%s is required", param.Name)
		}
	}

	for _, param := range declared {
		raw, present := params[param.Name]
		if !present {
			continue
		}
		if raw == nil {
			// A parameter that carries nothing is allowed only when the
			// schema says that it may.
			if !param.Nullable {
				return fmt.Errorf("%s must not be null", param.Name)
			}
			continue
		}
		if err := checkParam(param, raw); err != nil {
			return err
		}
	}

	return nil
}

// hasAlternative answers whether the request holds one of the alternatives of
// the parameter.
//
// The upstream backend writes the endpoints that accept one of several shapes
// of the request as the branches of an `anyOf`, and a request that holds one
// of the branches is a request the endpoint accepts: the parameter of another
// branch is not missing.
//
// A parameter that the schema requires and that has no alternative has to be
// in the request, and a parameter that the schema gives a value to is in it
// once the default of it is applied.
func hasAlternative(params Params, param Param) bool {
	for _, name := range param.Alternatives {
		if _, present := params[name]; present {
			return true
		}
	}
	return false
}

// applyDefaults gives the parameters that the request did not carry the
// value that the schema names for them.
//
// The upstream backend validates with the defaults of the schema turned on,
// so a request that leaves out a parameter that has a default reaches the
// endpoint with the value of that default.
func applyDefaults(declared []Param, params Params) {
	for _, param := range declared {
		if !param.HasDefault {
			continue
		}
		if _, present := params[param.Name]; present {
			continue
		}
		params[param.Name] = defaultValueOf(param)
	}
}

// defaultValueOf answers the value of a default, of the type that the
// parameter declares.
//
// The schema of the upstream backend writes the default in the type of the
// parameter, and the generator kept the text of it, so the text is read back
// as the type that the parameter carries.
//
// The default of a list or of a map is the text of a value of JSON, because
// the generator writes it in that form: a default that is read as a text is a
// default that the rule of the type of the parameter refuses.
func defaultValueOf(param Param) any {
	switch param.Type {
	case "Integer", "Number":
		if number, err := strconv.ParseFloat(param.Default, 64); err == nil {
			return number
		}
	case "Boolean":
		switch param.Default {
		case "true":
			return true
		case "false":
			return false
		}
	case "Array", "Object":
		if value, ok := jsonValueOf(param.Default); ok {
			return value
		}
	}
	if param.Default == "null" {
		return nil
	}
	return param.Default
}

// jsonValueOf reads the text of a default as a value of JSON.
//
// The text that is no value of JSON is left to the caller, which reads it as
// the text that it is.
func jsonValueOf(text string) (any, bool) {
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, false
	}
	return value, true
}

// checkParam holds one parameter to the rules that the schema names for it.
//
// The rules that are held back are the ones that the upstream schema holds
// and the port does not apply yet: the limits of a number. They are read
// out of the schema and kept in the description of the parameter, so that
// the day the port applies them the description is already there.
func checkParam(param Param, raw any) error {
	switch param.Type {
	case "Integer", "Number":
		if _, ok := raw.(float64); !ok {
			return fmt.Errorf("%s must be a number", param.Name)
		}
	case "Boolean":
		if _, ok := raw.(bool); !ok {
			return fmt.Errorf("%s must be a boolean", param.Name)
		}
	case "String":
		text, ok := raw.(string)
		if !ok {
			return fmt.Errorf("%s must be a text", param.Name)
		}
		if param.MinLength > 0 && len([]rune(text)) < param.MinLength {
			return fmt.Errorf("%s must be at least %d characters long", param.Name, param.MinLength)
		}
		if param.MaxLength > 0 && len([]rune(text)) > param.MaxLength {
			return fmt.Errorf("%s must be at most %d characters long", param.Name, param.MaxLength)
		}
		if len(param.Enum) > 0 && !holds(param.Enum, text) {
			return fmt.Errorf("%s must be one of %s", param.Name, strings.Join(param.Enum, ", "))
		}
	case "Array":
		if _, ok := raw.([]any); !ok {
			return fmt.Errorf("%s must be an array", param.Name)
		}
	case "Object":
		values, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s must be an object", param.Name)
		}
		for _, property := range param.Properties {
			value, present := values[property.Name]
			if !present {
				if property.Required {
					return fmt.Errorf("%s.%s is required", param.Name, property.Name)
				}
				continue
			}
			if value == nil {
				if !property.Nullable {
					return fmt.Errorf("%s.%s must not be null", param.Name, property.Name)
				}
				continue
			}
			if err := checkParam(property, value); err != nil {
				return fmt.Errorf("%s.%w", param.Name, err)
			}
		}
	case "Any":
		// The empty schema {} of the upstream backend: a value of any
		// shape is one that the schema accepts (i/registry/set holds the
		// one parameter of the registry that does this).
	}

	return nil
}

// holds tells whether the list holds the value.
func holds(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
