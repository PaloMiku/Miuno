/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package app

import (
	"reflect"
	"testing"

	"github.com/PaloMiku/miuno/internal/config"
	"github.com/PaloMiku/miuno/internal/core/fanout"
	"github.com/PaloMiku/miuno/internal/db"
)

// TestTheDependenciesOfTheEndpointsAreAllBuilt checks that the composition root
// answers every service the endpoints read.
//
// A field of the dependencies that the composition root does not build is a
// handler that builds the service itself, which is the rule the plan of the
// architecture removes: a service built by a handler is a second object, and
// the state it keeps is the state of that call. The two fields the start up
// fills and the registry the server fills are the only ones left out, and the
// check names them rather than taking the count of the fields on trust.
func TestTheDependenciesOfTheEndpointsAreAllBuilt(t *testing.T) {
	application := Build(&config.Config{}, &db.Pool{}, nil, fanout.NewStore(), nil, nil)
	deps := application.Deps(nil, nil)
	if deps == nil {
		t.Fatal("the composition root answered no dependencies")
	}

	value := reflect.ValueOf(*deps)
	typ := value.Type()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		switch field.Name {
		case "Queue", "Limiter":
			// The start up chooses them after the services are built.
			continue
		case "Registry":
			// The server fills it when the endpoints are registered.
			continue
		}
		if field.Type.Kind() != reflect.Pointer {
			continue
		}
		if value.Field(i).IsNil() {
			t.Errorf("the dependency %s is not built by the composition root", field.Name)
		}
	}
}
