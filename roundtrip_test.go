package schematic

import (
	"encoding/json"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/stretchr/testify/require"
)

// The tests in this file marshal real values with encoding/json and validate
// them against the generated schema, in each of these drafts.
var drafts = []string{
	"http://json-schema.org/draft-07/schema#",
	"https://json-schema.org/draft/2020-12/schema",
}

type UUID [16]byte

func (u UUID) MarshalText() ([]byte, error) {
	return []byte("f81d4fae-7dec-11d0-a765-00a0c91e6bf6"), nil
}

type PointerText struct{ Value string }

func (p *PointerText) MarshalText() ([]byte, error) { return []byte(p.Value), nil }

type CustomJSON struct{ Value string }

func (CustomJSON) MarshalJSON() ([]byte, error) { return []byte(`[1, "two"]`), nil }

type (
	Base struct {
		ID     string `json:"id"`
		Shared string `json:"shared"`
	}
	Audit struct {
		Shared string `json:"shared"`
		By     string `json:"by"`
	}
	hidden struct {
		FromHidden string `json:"from_hidden"`
	}
	Node struct {
		Name     string           `json:"name"`
		Next     *Node            `json:"next"`
		Children []Node           `json:"children,omitempty"`
		ByName   map[string]*Node `json:"by_name,omitempty"`
	}
	Holder struct {
		Root Node `json:"root"`
	}
	Tree         map[string]Tree
	Page[T any]  struct{ Items []T }
	City         struct{ Name string }
	Address      struct{ City City }
	TwoAddresses struct{ Home, Work Address }
)

func text(s string) *string { return &s }

func TestSchemaMatchesEncodingJSON(t *testing.T) {
	now := time.Now()

	t.Run("scalars", func(t *testing.T) {
		type event struct {
			S string  `json:"s"`
			I int64   `json:"i"`
			U uint8   `json:"u"`
			F float32 `json:"f"`
			B bool    `json:"b"`
		}
		check(t, []event{{}, {"a", -1, 2, 1.5, true}},
			`{}`,
			`{"s": 1, "i": 1, "u": 1, "f": 1, "b": true}`,
			`{"s": "", "i": 1.5, "u": 1, "f": 1, "b": true}`)
	})

	t.Run("names", func(t *testing.T) {
		type event struct {
			UserName string
			Dash     string `json:"-,"`
			Skipped  string `json:"-"`
			BadName  string `json:"'bad'"`
			private  string
		}
		check(t, []event{{private: "x"}}, `{"user_name": "a"}`)
	})

	t.Run("string option", func(t *testing.T) {
		type event struct {
			N int   `json:"n,string"`
			B bool  `json:"b,string"`
			P *int  `json:"p,string"`
			L []int `json:"l,string"`
		}
		n := 3
		check(t, []event{{}, {1, true, &n, []int{1}}}, `{"n": 1, "b": "true"}`)
	})

	t.Run("pointers", func(t *testing.T) {
		type event struct {
			Plain   *string   `json:"plain"`
			Omitted *string   `json:"omitted,omitempty"`
			Double  **string  `json:"double,omitempty"`
			Struct  *City     `json:"struct"`
			Slice   *[]string `json:"slice,omitempty"`
		}
		var none *string
		var empty []string
		some := text("a")
		check(t, []event{{}, {Double: &none, Slice: &empty}, {some, some, &some, &City{"b"}, &[]string{"c"}}},
			`{"plain": 1}`, `{"omitted": null}`, `{"struct": {}}`)
	})

	t.Run("slices and arrays", func(t *testing.T) {
		type event struct {
			Strings  []string    `json:"strings"`
			Omitted  []string    `json:"omitted,omitempty"`
			Pointers []*string   `json:"pointers"`
			Matrix   [][]string  `json:"matrix"`
			Times    []time.Time `json:"times"`
			Structs  []City      `json:"structs"`
			Bytes    []byte      `json:"bytes"`
			Array    [3]int      `json:"array"`
			Hash     [2]byte     `json:"hash"`
		}
		check(t, []event{{}, {
			Strings:  []string{"a"},
			Omitted:  []string{"a"},
			Pointers: []*string{nil, text("a")},
			Matrix:   [][]string{nil, {"a"}},
			Times:    []time.Time{now},
			Structs:  []City{{"a"}},
			Bytes:    []byte("abc"),
		}},
			`{"array": [1], "hash": [1], "matrix": [[1]]}`,
			`{"array": [1], "hash": [1], "times": ["yesterday"]}`,
			`{"array": [1], "hash": [1], "structs": [{}]}`,
			`{"array": ["a"], "hash": [1]}`)
	})

	t.Run("maps", func(t *testing.T) {
		type event struct {
			Counts  map[string]int  `json:"counts"`
			ByID    map[int]City    `json:"by_id"`
			ByUUID  map[UUID]string `json:"by_uuid"`
			Omitted map[string]int  `json:"omitted,omitempty"`
		}
		check(t, []event{{}, {
			Counts: map[string]int{"a": 1},
			ByID:   map[int]City{1: {"a"}},
			ByUUID: map[UUID]string{{}: "a"},
		}},
			`{"counts": {"a": "b"}, "by_id": null, "by_uuid": null}`,
			`{"counts": null, "by_id": {"1": {}}, "by_uuid": null}`)
	})

	t.Run("any value", func(t *testing.T) {
		type event struct {
			Any    any             `json:"any"`
			Raw    json.RawMessage `json:"raw"`
			Custom CustomJSON      `json:"custom"`
			Big    *big.Int        `json:"big"`
		}
		check(t, []event{{}, {Any: 1, Raw: json.RawMessage(`{"k": 1}`), Big: big.NewInt(1)}}, `{}`)
	})

	t.Run("known and text types", func(t *testing.T) {
		type event struct {
			Time        time.Time    `json:"time"`
			TimePtr     *time.Time   `json:"time_ptr"`
			UUID        UUID         `json:"uuid"`
			Number      json.Number  `json:"number"`
			IP          net.IP       `json:"ip"`
			TextValue   PointerText  `json:"text_value"`
			TextPointer *PointerText `json:"text_pointer"`
		}
		events := []event{{}, {now, &now, UUID{}, "1.5", net.IPv4(1, 1, 1, 1), PointerText{"a"}, &PointerText{"b"}}}
		check(t, events,
			`{"time": "yesterday", "uuid": "f81d4fae-7dec-11d0-a765-00a0c91e6bf6", "number": 1, "text_value": ""}`,
			`{"time": "2026-01-01T00:00:00Z", "uuid": "a", "number": 1, "text_value": ""}`)
		// Values behind a pointer are addressable, so encoding/json calls MarshalText.
		check(t, []*event{&events[0], &events[1]})
	})

	t.Run("embedded structs", func(t *testing.T) {
		type event struct {
			Base
			*Audit
			hidden
			City `json:"city"`
			Name string `json:"name"`
		}
		check(t, []event{{}, {Audit: &Audit{By: "a"}}},
			`{"id": "a", "from_hidden": "a", "city": {"Name": "a"}}`,
			`{"id": 1, "from_hidden": "a", "city": {"Name": "a"}, "name": "a"}`,
			`{"id": "a", "by": 1, "from_hidden": "a", "city": {"Name": "a"}, "name": "a"}`)
		require.NotContains(t, GenerateProperties(event{}), "shared",
			"encoding/json drops a name that two embedded structs share")
	})

	t.Run("outer field hides embedded field", func(t *testing.T) {
		type event struct {
			Base
			ID int `json:"id"`
		}
		check(t, []event{{}}, `{"id": "a", "shared": ""}`)
	})

	t.Run("recursive structs", func(t *testing.T) {
		leaf := Node{Name: "leaf"}
		node := Node{"a", &Node{"b", &leaf, nil, nil}, []Node{leaf}, map[string]*Node{"x": &leaf, "y": nil}}
		check(t, []Node{{}, node}, `{"name": "a", "next": {"name": "b", "next": {}}}`)
		check(t, []Holder{{}, {node}}, `{"root": {"name": "a", "children": [{"name": 1}]}}`)
	})

	t.Run("recursive map", func(t *testing.T) {
		type event struct {
			Tree Tree `json:"tree"`
		}
		check(t, []event{{}, {Tree{"a": {"b": nil}}}}, `{"tree": {"a": {"b": 1}}}`)
	})

	t.Run("reused struct", func(t *testing.T) {
		check(t, []TwoAddresses{{}}, `{"Home": {"City": {"Name": "a"}}, "Work": {"City": {}}}`)
	})

	t.Run("generic struct", func(t *testing.T) {
		type event struct {
			Cities Page[City]
			Times  Page[time.Time]
		}
		check(t, []event{{}, {Page[City]{[]City{{"a"}}}, Page[time.Time]{[]time.Time{now}}}},
			`{"Cities": {"Items": [{}]}, "Times": {"Items": []}}`)
	})

	t.Run("types with the same name", func(t *testing.T) {
		type City struct{ Zip int }
		type event struct {
			A Address
			B City
		}
		check(t, []event{{}},
			`{"A": {"City": {"Name": "a"}}, "B": {"Name": "a"}}`,
			`{"A": {"City": {"Zip": 1}}, "B": {"Zip": 1}}`)
	})

	t.Run("anonymous and empty structs", func(t *testing.T) {
		type event struct {
			Inline struct{ A int } `json:"inline"`
			Empty  struct{}        `json:"empty"`
		}
		check(t, []event{{}}, `{"inline": {}, "empty": {}}`, `{"inline": {"A": 1}, "empty": 1}`)
	})
}

func TestUnsupportedTypesPanic(t *testing.T) {
	type channel struct{ C chan int }
	type function struct{ F func() }
	type badKey struct{ M map[float64]string }

	require.PanicsWithValue(t, "schematic: schematic.channel.C: encoding/json cannot encode chan int",
		func() { GenerateSchema(channel{}, "", "") })
	require.Panics(t, func() { GenerateSchema(function{}, "", "") })
	require.Panics(t, func() { GenerateSchema(badKey{}, "", "") })
	require.Panics(t, func() { GenerateSchema("text", "", "") })
	require.Panics(t, func() { GenerateSchema[any](nil, "", "") })
}

// check requires that the schema of T accepts all values and rejects all the
// invalid JSON documents
func check[T any](t *testing.T, values []T, invalid ...string) {
	t.Helper()

	for _, draft := range drafts {
		raw, err := json.Marshal(GenerateSchema(values[0], "test", draft))
		require.NoError(t, err)
		schema := compile(t, raw)

		for _, value := range values {
			data, err := json.Marshal(value)
			require.NoError(t, err)
			require.NoError(t, schema.Validate(decode(t, string(data))), "schema: %s\ndata: %s", raw, data)
		}
		for _, data := range invalid {
			require.Error(t, schema.Validate(decode(t, data)), "schema: %s\naccepts: %s", raw, data)
		}
	}
}

func compile(t *testing.T, raw []byte) *jsonschema.Schema {
	t.Helper()

	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	require.NoError(t, compiler.AddResource("test.json", decode(t, string(raw))))
	schema, err := compiler.Compile("test.json")
	require.NoError(t, err, "schema: %s", raw)

	return schema
}

func decode(t *testing.T, data string) any {
	t.Helper()

	value, err := jsonschema.UnmarshalJSON(strings.NewReader(data))
	require.NoError(t, err)

	return value
}
