package schematic

import (
	"reflect"
	"slices"
	"strings"
	"unicode"
)

// jsonField is a struct field that encoding/json writes
type jsonField struct {
	name      string // the JSON name
	goName    string
	typ       reflect.Type
	index     []int // the path to the field through embedded structs
	tagged    bool  // the name comes from the json tag
	omittable bool  // has the omitempty or omitzero option
	quoted    bool  // has the string option
	optional  bool  // is inside an embedded pointer, which can be nil
}

func (f jsonField) required() bool {
	if f.omittable || f.optional {
		return false
	}

	switch f.typ.Kind() {
	case reflect.Slice:
		return false
	case reflect.Pointer:
		// Pointers are optional, but every event must have its tags.
		return f.name == "tags"
	}

	return true
}

// jsonFields returns the fields that encoding/json writes for the struct t, in
// the order of their declaration. Like encoding/json, it goes through embedded
// structs level by level, and the field with the shallowest level wins.
func jsonFields(t reflect.Type) []jsonField {
	type embedded struct {
		typ      reflect.Type
		index    []int
		optional bool
	}

	var fields []jsonField
	visited := map[reflect.Type]bool{}
	claimed := map[string]bool{}

	for level := []embedded{{typ: t}}; len(level) > 0; {
		var next []embedded
		var names []string
		candidates := map[string][]jsonField{}

		for _, parent := range level {
			if visited[parent.typ] {
				continue
			}

			for i := 0; i < parent.typ.NumField(); i++ {
				sf := parent.typ.Field(i)
				index := append(slices.Clone(parent.index), i)

				elem := sf.Type
				if elem.Name() == "" && elem.Kind() == reflect.Pointer {
					elem = elem.Elem()
				}

				isEmbeddedStruct := sf.Anonymous && elem.Kind() == reflect.Struct
				if !sf.IsExported() && !isEmbeddedStruct {
					continue
				}

				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}

				name, rest, _ := strings.Cut(tag, ",")
				options := strings.Split(rest, ",")
				tagged := isValidName(name)

				if isEmbeddedStruct && !tagged {
					next = append(next, embedded{
						typ:      elem,
						index:    index,
						optional: parent.optional || sf.Type.Kind() == reflect.Pointer,
					})
					continue
				}

				if !tagged {
					name = sf.Name
				}
				if _, ok := candidates[name]; !ok {
					names = append(names, name)
				}
				candidates[name] = append(candidates[name], jsonField{
					name:      name,
					goName:    sf.Name,
					typ:       sf.Type,
					index:     index,
					tagged:    tagged,
					omittable: slices.Contains(options, "omitempty") || slices.Contains(options, "omitzero"),
					quoted:    slices.Contains(options, "string"),
					optional:  parent.optional,
				})
			}
		}

		for _, name := range names {
			if claimed[name] {
				continue
			}
			// The name is taken even if the fields cancel each other out.
			claimed[name] = true
			if f, ok := dominantField(candidates[name]); ok {
				fields = append(fields, f)
			}
		}

		for _, parent := range level {
			visited[parent.typ] = true
		}
		level = next
	}

	slices.SortFunc(fields, func(a, b jsonField) int {
		return slices.Compare(a.index, b.index)
	})

	return fields
}

// dominantField picks the field that encoding/json writes when fields of the
// same level share a name: the only tagged one, or else the only one
func dominantField(fields []jsonField) (jsonField, bool) {
	if len(fields) == 1 {
		return fields[0], true
	}

	var tagged []jsonField
	for _, f := range fields {
		if f.tagged {
			tagged = append(tagged, f)
		}
	}
	if len(tagged) == 1 {
		return tagged[0], true
	}

	return jsonField{}, false
}

// isValidName reports whether encoding/json accepts the name in a json tag.
// A name with a double quote or a backslash is malformed: Go 1.27 keeps the part
// before it, while older versions and this package use the Go name.
func isValidName(name string) bool {
	for _, r := range name {
		if !strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r) &&
			!unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return name != ""
}
