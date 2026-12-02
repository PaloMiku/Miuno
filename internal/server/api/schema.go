/*
 * SPDX-FileCopyrightText: misskey-go contributors
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package api

// Schema describes the shape of a value of the API in the terms of the JSON
// Schema that the description of the API is written in.
//
// The description of the API is the property of the endpoints that the client
// of the instance is generated from, and the shape of the answer of an
// endpoint is part of it. The port has no types that say the shape of an
// answer, because the handlers answer with maps, so the shape is written down
// beside the endpoint that answers it.
//
// The fields are the subset of the JSON Schema of the OpenAPI 3.1 that the
// endpoints of the upstream backend use. A shape that the subset cannot say
// is written as Any, which is the shape that accepts anything.
type Schema struct {
	// Ref names a component of the description (components.schemas) instead
	// of writing the shape here. A shape that names a component is the
	// shape of the component, so the same entity is written once.
	Ref string
	// Type is the JSON type of the value: "object", "array", "string",
	// "number", "integer", "boolean" or "null". An empty value says
	// nothing about the type, which is the shape that accepts anything.
	Type string
	// Format names the format of a string or a number, for example
	// "date-time" or "id".
	Format string
	// Description explains the value to a reader of the description.
	Description string
	// Properties holds the fields of an object.
	Properties map[string]Schema
	// Required names the properties that every value of the object carries.
	Required []string
	// Items is the shape of an element of an array.
	Items *Schema
	// AdditionalProperties is the shape of the values of an object whose
	// property names are not known. A nil value describes an object without
	// such values, and an empty shape describes an object that holds values
	// of any shape.
	AdditionalProperties *Schema
	// Enum lists the values that the value may take.
	Enum []any
	// Default is the value that the value has when it is left out.
	Default any
	// HasDefault tells whether Default is a value and not the absence of
	// one, so that an empty text or a zero is a default.
	HasDefault bool
	// Nullable says that the value may be null.
	Nullable bool
	// OneOf, AnyOf and AllOf hold the alternatives of the shape.
	OneOf []Schema
	AnyOf []Schema
	AllOf []Schema
	// MinLength and MaxLength hold the limits of the length of a string.
	// A zero value names no limit.
	MinLength int
	MaxLength int
	// Minimum and Maximum hold the limits of a number. A nil value names
	// no limit.
	Minimum *float64
	Maximum *float64
}

// Any answers with the shape that accepts any value.
func Any() Schema {
	return Schema{}
}

// Null answers with the shape of the value null.
func Null() Schema {
	return Schema{Type: "null"}
}

// String answers with the shape of a text.
func String() Schema {
	return Schema{Type: "string"}
}

// Number answers with the shape of a number.
func Number() Schema {
	return Schema{Type: "number"}
}

// Integer answers with the shape of an integer.
func Integer() Schema {
	return Schema{Type: "integer"}
}

// Boolean answers with the shape of a boolean.
func Boolean() Schema {
	return Schema{Type: "boolean"}
}

// Ref answers with the shape of the named component.
func Ref(name string) Schema {
	return Schema{Ref: name}
}

// ArrayOf answers with the shape of an array of the given shape.
func ArrayOf(items Schema) Schema {
	return Schema{Type: "array", Items: &items}
}

// Object answers with the shape of an object of the given properties.
//
// The names of Required are the properties that every value of the object
// carries.
func Object(properties map[string]Schema, required ...string) Schema {
	return Schema{Type: "object", Properties: properties, Required: required}
}

// ObjectMap answers with the shape of an object whose values have the given
// shape and whose names are not known.
func ObjectMap(values Schema) Schema {
	return Schema{Type: "object", AdditionalProperties: &values}
}

// EnumOf answers with the shape of a value of the given values.
//
// The type of the value is the type of the first value that is not null, and
// a list that holds null makes the value nullable.
func EnumOf(values ...any) Schema {
	out := Schema{Enum: values}
	for _, value := range values {
		switch value.(type) {
		case nil:
			out.Nullable = true
		case string:
			if out.Type == "" {
				out.Type = "string"
			}
		case float64, int, int64:
			if out.Type == "" {
				out.Type = "number"
			}
		case bool:
			if out.Type == "" {
				out.Type = "boolean"
			}
		}
	}
	if out.Type == "" {
		out.Type = "string"
	}
	return out
}

// WithFormat returns the shape with the given format.
func (s Schema) WithFormat(format string) Schema {
	s.Format = format
	return s
}

// WithDescription returns the shape with the given description.
func (s Schema) WithDescription(description string) Schema {
	s.Description = description
	return s
}

// WithDefault returns the shape with the given default value.
func (s Schema) WithDefault(value any) Schema {
	s.Default = value
	s.HasDefault = true
	return s
}

// WithNullable returns the shape that also accepts null.
func (s Schema) WithNullable() Schema {
	s.Nullable = true
	return s
}

// WithLength returns the shape with the limits of the length of a string.
func (s Schema) WithLength(minLength, maxLength int) Schema {
	s.MinLength = minLength
	s.MaxLength = maxLength
	return s
}

// WithBounds returns the shape with the limits of a number.
func (s Schema) WithBounds(minimum, maximum float64) Schema {
	s.Minimum = &minimum
	s.Maximum = &maximum
	return s
}

// WithEnum returns the shape of a value of the given values.
func (s Schema) WithEnum(values ...any) Schema {
	s.Enum = values
	return s
}

// WithOneOf returns the shape of one of the given shapes.
func (s Schema) WithOneOf(schemas ...Schema) Schema {
	s.OneOf = schemas
	return s
}

// WithAnyOf returns the shape of any of the given shapes.
func (s Schema) WithAnyOf(schemas ...Schema) Schema {
	s.AnyOf = schemas
	return s
}

// WithAllOf returns the shape of all of the given shapes.
func (s Schema) WithAllOf(schemas ...Schema) Schema {
	s.AllOf = schemas
	return s
}

// Response describes the answer of an endpoint.
type Response struct {
	// Schema is the shape of the body of the answer.
	Schema Schema
	// NoContent says that the endpoint answers without a body.
	NoContent bool
	// Optional says that the endpoint may answer without a body as well.
	Optional bool
}

// JSON answers with a response whose body has the given shape.
func JSON(schema Schema) *Response {
	return &Response{Schema: schema}
}

// OptionalJSON answers with a response whose body has the given shape, and
// which may carry no body at all.
func OptionalJSON(schema Schema) *Response {
	return &Response{Schema: schema, Optional: true}
}

// NoBody answers with a response that carries no body.
func NoBody() *Response {
	return &Response{NoContent: true}
}
