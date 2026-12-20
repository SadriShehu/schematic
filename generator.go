// Package schematic generates JSON Schemas from Go structs.
//
// A generated schema describes what encoding/json writes for the struct, so an
// event that a service marshals is always valid against its own schema.
package schematic

import (
	"encoding"
	"encoding/json"
	"fmt"
	"path"
	"reflect"
	"strconv"
	"strings"
	"time"
)

const (
	typeArray   = "array"
	typeBoolean = "boolean"
	typeInteger = "integer"
	typeNumber  = "number"
	typeObject  = "object"
	typeString  = "string"
)

// Schema represents a JSON Schema definition
type Schema struct {
	Schema      string                        `json:"$schema"`
	Title       string                        `json:"title"`
	Type        string                        `json:"type"`
	Required    []string                      `json:"required,omitempty"`
	Properties  map[string]PropertyDefinition `json:"properties"`
	Definitions map[string]PropertyDefinition `json:"$defs,omitempty"`
}

// PropertyDefinition represents a property within a JSON Schema.
// The zero value has no constraints and accepts any JSON value.
type PropertyDefinition struct {
	Type                 string                        `json:"type,omitempty"`
	Description          string                        `json:"description,omitempty"`
	Format               string                        `json:"format,omitempty"`
	Required             []string                      `json:"required,omitempty"`
	Items                *PropertyDefinition           `json:"items,omitempty"`
	Properties           map[string]PropertyDefinition `json:"properties,omitempty"`
	AdditionalProperties *PropertyDefinition           `json:"additionalProperties,omitempty"`
	AnyOf                []PropertyDefinition          `json:"anyOf,omitempty"`
	Ref                  string                        `json:"$ref,omitempty"`

	// Nullable also allows null. It is written as "type": [Type, "null"].
	Nullable bool `json:"-"`
}

// MarshalJSON writes the type of a nullable property as [Type, "null"]
func (p PropertyDefinition) MarshalJSON() ([]byte, error) {
	type plain PropertyDefinition

	if !p.Nullable || p.Type == "" {
		return json.Marshal(plain(p))
	}

	return json.Marshal(struct {
		Type []string `json:"type"`
		plain
	}{[]string{p.Type, "null"}, plain(p)})
}

// GenerateSchema creates a complete JSON Schema with definitions from a Go struct.
//
// It panics if object is not a struct or a pointer to a struct, or if it has a
// field that encoding/json cannot encode, such as a channel or a function.
func GenerateSchema[T any](object T, title, schemaURL string) Schema {
	g, root := newGenerator(object)

	schema := Schema{
		Schema:     schemaURL,
		Title:      title,
		Type:       typeObject,
		Required:   root.Required,
		Properties: root.Properties,
	}

	if len(g.definitions) > 0 {
		schema.Definitions = g.definitions
	}

	return schema
}

// GenerateProperties creates only the JSON Schema properties of a Go struct.
// Nested named structs are references to definitions, which only GenerateSchema
// returns. It panics in the same cases as GenerateSchema.
func GenerateProperties[T any](object T) map[string]PropertyDefinition {
	_, root := newGenerator(object)
	return root.Properties
}

// GenerateRequired returns the names of the required fields of a struct.
// It uses nestedObject instead of object when nestedObject is not nil.
//
// A field is required unless it is a pointer, a slice, or has the omitempty or
// omitzero option. A pointer field named tags is also required, unless it has
// one of these options. The fields of an embedded pointer are never required.
func GenerateRequired(object interface{}, nestedObject reflect.Type) []string {
	t := reflect.TypeOf(object)
	if nestedObject != nil {
		t = nestedObject
	}

	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}

	return requiredNames(jsonFields(t))
}

func requiredNames(fields []jsonField) []string {
	var required []string
	for _, f := range fields {
		if f.required() {
			required = append(required, f.name)
		}
	}
	return required
}

// generator tracks state during the generation of one schema
type generator struct {
	refs        map[reflect.Type]string // types that already have a $ref
	definitions map[string]PropertyDefinition
	field       string // the Go field in progress, for error messages
}

func newGenerator(object any) (*generator, PropertyDefinition) {
	t := reflect.TypeOf(object)
	if t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		panic(fmt.Sprintf("schematic: want a struct or a pointer to a struct, got %T", object))
	}

	g := &generator{
		refs:        map[reflect.Type]string{t: "#"},
		definitions: map[string]PropertyDefinition{},
	}

	return g, g.structSchema(t)
}

func (g *generator) structSchema(t reflect.Type) PropertyDefinition {
	fields := jsonFields(t)
	properties := make(map[string]PropertyDefinition, len(fields))

	for _, f := range fields {
		g.field = t.String() + "." + f.goName
		property := g.fieldSchema(f)
		property.Description = f.goName
		properties[f.name] = property
	}

	return PropertyDefinition{
		Type:       typeObject,
		Properties: properties,
		Required:   requiredNames(fields),
	}
}

func (g *generator) fieldSchema(f jsonField) PropertyDefinition {
	var property PropertyDefinition

	switch kind := f.typ.Kind(); {
	case f.omittable && kind == reflect.Pointer:
		// A nil pointer is left out, so only the element can be null.
		property = g.typeSchema(f.typ.Elem(), true)
	case f.omittable && (kind == reflect.Slice || kind == reflect.Map):
		property = g.typeSchema(f.typ, false)
		property.Nullable = false
	default:
		property = g.typeSchema(f.typ, false)
	}

	if f.quoted {
		switch property.Type {
		case typeBoolean, typeInteger, typeNumber:
			property.Type = typeString
		}
	}

	return property
}

var (
	timeType          = reflect.TypeOf(time.Time{})
	numberType        = reflect.TypeOf(json.Number(""))
	jsonMarshalerType = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	textMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
)

// typeSchema returns the schema of the JSON that encoding/json writes for t.
// addressable tells that encoding/json can always call the pointer methods of t.
func (g *generator) typeSchema(t reflect.Type, addressable bool) PropertyDefinition {
	switch t {
	case timeType:
		return PropertyDefinition{Type: typeString, Format: "date-time"}
	case numberType:
		return PropertyDefinition{Type: typeNumber}
	}

	kind := t.Kind()
	if kind == reflect.Interface {
		return PropertyDefinition{}
	}

	if kind != reflect.Pointer {
		pointer := reflect.PointerTo(t)
		switch {
		case pointer.Implements(jsonMarshalerType):
			// A custom MarshalJSON can write anything.
			return PropertyDefinition{}
		case t.Implements(textMarshalerType), addressable && pointer.Implements(textMarshalerType):
			return PropertyDefinition{Type: typeString, Format: textFormat(t)}
		case pointer.Implements(textMarshalerType):
			// encoding/json calls MarshalText only if the value is addressable,
			// and that depends on the caller.
			return PropertyDefinition{}
		}
	}

	if t.Name() != "" && (kind == reflect.Struct || containsItself(t)) {
		return g.reference(t)
	}

	return g.kindSchema(t)
}

// kindSchema returns the schema of t from its kind alone
func (g *generator) kindSchema(t reflect.Type) PropertyDefinition {
	switch t.Kind() {
	case reflect.Bool:
		return PropertyDefinition{Type: typeBoolean}
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return PropertyDefinition{Type: typeInteger}
	case reflect.Float32, reflect.Float64:
		return PropertyDefinition{Type: typeNumber}
	case reflect.String:
		return PropertyDefinition{Type: typeString}
	case reflect.Struct:
		return g.structSchema(t)
	case reflect.Pointer:
		return nullable(g.typeSchema(t.Elem(), true))
	case reflect.Slice:
		if isBytes(t) {
			return PropertyDefinition{Type: typeString, Format: "byte", Nullable: true}
		}
		items := g.typeSchema(t.Elem(), true)
		return PropertyDefinition{Type: typeArray, Items: &items, Nullable: true}
	case reflect.Array:
		items := g.typeSchema(t.Elem(), false)
		return PropertyDefinition{Type: typeArray, Items: &items}
	case reflect.Map:
		if !isMapKey(t.Key()) {
			break
		}
		values := g.typeSchema(t.Elem(), false)
		return PropertyDefinition{Type: typeObject, AdditionalProperties: &values, Nullable: true}
	}

	panic(fmt.Sprintf("schematic: %s: encoding/json cannot encode %s", g.field, t))
}

// reference returns a $ref to the definition of t, which it adds on first use.
// References also end the recursion for types that contain themselves.
func (g *generator) reference(t reflect.Type) PropertyDefinition {
	ref, ok := g.refs[t]
	if !ok {
		name := g.definitionName(t)
		ref = "#/$defs/" + name
		g.refs[t] = ref
		g.definitions[name] = PropertyDefinition{} // reserve the name
		g.definitions[name] = g.kindSchema(t)
	}

	return PropertyDefinition{Ref: ref}
}

// definitionName returns the type name, and adds the package name or a number
// if another type already has that name
func (g *generator) definitionName(t reflect.Type) string {
	name := refSafe(t.Name())
	if _, taken := g.definitions[name]; !taken {
		return name
	}

	qualified := refSafe(path.Base(t.PkgPath())) + "." + name
	name = qualified
	for i := 2; ; i++ {
		if _, taken := g.definitions[name]; !taken {
			return name
		}
		name = qualified + strconv.Itoa(i)
	}
}

// refSafe replaces the characters that need an escape in a $ref, such as the
// brackets and slashes in the name of a generic type
func refSafe(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '_', r == '-', r == '.':
			return r
		}
		return '_'
	}, name)
}

func nullable(p PropertyDefinition) PropertyDefinition {
	if p.Ref != "" {
		return PropertyDefinition{AnyOf: []PropertyDefinition{p, {Type: "null"}}}
	}
	p.Nullable = p.Type != ""
	return p
}

// containsItself reports whether t is recursive without a struct in between,
// like type Tree map[string]Tree
func containsItself(t reflect.Type) bool {
	seen := map[reflect.Type]bool{}

	for e := t; !seen[e]; {
		seen[e] = true
		switch e.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
			e = e.Elem()
		default:
			return false
		}
		if e == t {
			return true
		}
	}

	return false
}

// textFormat returns the format of the known types that implement MarshalText
func textFormat(t reflect.Type) string {
	if t.Name() == "UUID" && t.Kind() == reflect.Array && t.Len() == 16 {
		return "uuid"
	}
	return ""
}

// isBytes reports whether encoding/json writes the slice t as a base64 string
func isBytes(t reflect.Type) bool {
	pointer := reflect.PointerTo(t.Elem())
	return t.Elem().Kind() == reflect.Uint8 &&
		!pointer.Implements(jsonMarshalerType) &&
		!pointer.Implements(textMarshalerType)
}

func isMapKey(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.String,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return true
	}
	return t.Implements(textMarshalerType)
}
