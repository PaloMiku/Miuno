/*
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api_test

import (
	"testing"

	"github.com/PaloMiku/miuno/internal/server/api"
)

// The upstream writes a parameter that has several shapes of itself as the
// branches of a `oneOf`, and the port holds one type per parameter.
//
// The birthday of an account is a day or a range of days, and both are objects:
// the port holds it as an object and accepts either shape.
//
// The account of a relation is one name or a list of them, and the two shapes are
// not of one kind: the port holds it as a value of any shape, and the handler of
// the endpoint reads the shape itself.
func TestUnionParameterHeldAsSharedShape(t *testing.T) {
	day := api.Params{
		"birthday": map[string]any{"month": float64(11), "day": float64(14)},
	}
	if err := api.ValidateParams("users/get-following-users-by-birthday", day); err != nil {
		t.Fatalf("a request that carries a day as an object is refused: %v", err)
	}

	range_ := api.Params{
		"birthday": map[string]any{
			"begin": map[string]any{"month": float64(11), "day": float64(1)},
			"end":   map[string]any{"month": float64(11), "day": float64(30)},
		},
	}
	if err := api.ValidateParams("users/get-following-users-by-birthday", range_); err != nil {
		t.Fatalf("a request that carries a range of days as an object is refused: %v", err)
	}

	// A text is neither of the two shapes, and the upstream backend refuses
	// it as well.
	text := api.Params{"birthday": "11-14"}
	if err := api.ValidateParams("users/get-following-users-by-birthday", text); err == nil {
		t.Fatal("a request that carries the birthday as a text is accepted")
	}
}

// The account of a relation is one name or a list of them, and the port accepts
// both of them.
func TestUnionParameterAcceptsEveryShape(t *testing.T) {
	one := api.Params{"userId": "uaa183721f670a63383232a4c20f241"}
	if err := api.ValidateParams("users/relation", one); err != nil {
		t.Fatalf("a request that carries one account as a text is refused: %v", err)
	}

	many := api.Params{"userId": []any{"uaa183721f670a63383232a4c20f241"}}
	if err := api.ValidateParams("users/relation", many); err != nil {
		t.Fatalf("a request that carries a list of accounts is refused: %v", err)
	}
}
