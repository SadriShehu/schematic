# Schematic

[![CI](https://github.com/SadriShehu/schematic/actions/workflows/ci.yml/badge.svg)](https://github.com/SadriShehu/schematic/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/sadrishehu/schematic/schematic.svg)](https://pkg.go.dev/github.com/sadrishehu/schematic/schematic)

Schematic generates JSON Schemas from Go structs, so a service can publish the definition of the events that it produces.

The schemas follow the rules of `encoding/json`. The tests marshal real values and validate them against the generated schemas, in draft-07 and draft 2020-12.

## Install

```sh
go get github.com/sadrishehu/schematic@latest
```

Schematic needs Go 1.24 or later.

## Example

This struct:

```go
type Item struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

type OrderCreated struct {
	ID       string    `json:"id"`
	PlacedAt time.Time `json:"placed_at"`
	Note     *string   `json:"note"`
	Items    []Item    `json:"items,omitempty"`
}
```

becomes this schema:

```json
{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "title": "Order Created",
  "type": "object",
  "required": [
    "id",
    "placed_at"
  ],
  "properties": {
    "id": {
      "type": "string",
      "description": "ID"
    },
    "items": {
      "type": "array",
      "description": "Items",
      "items": {
        "$ref": "#/$defs/Item"
      }
    },
    "note": {
      "type": [
        "string",
        "null"
      ],
      "description": "Note"
    },
    "placed_at": {
      "type": "string",
      "description": "PlacedAt",
      "format": "date-time"
    }
  },
  "$defs": {
    "Item": {
      "type": "object",
      "required": [
        "sku",
        "quantity"
      ],
      "properties": {
        "quantity": {
          "type": "integer",
          "description": "Quantity"
        },
        "sku": {
          "type": "string",
          "description": "SKU"
        }
      }
    }
  }
}
```

## Usage

Create a `main.go` file that maps each event name to its schema, and write the files with `BuildEvents`:

```go
package main

import (
	"flag"
	"log"

	"github.com/sadrishehu/schematic/schematic"
)

var events = map[string]schematic.Schema{
	"order.created": schematic.GenerateSchema(
		OrderCreated{},
		"Order Created",
		"https://json-schema.org/draft/2020-12/schema",
	),
}

func main() {
	path := flag.String("path", "/tmp/schemas/", "directory for the schemas")
	flag.Parse()

	if err := schematic.BuildEvents(path, events); err != nil {
		log.Fatal(err)
	}
}
```

```sh
go run . -path ./schemas
```

This writes `./schemas/order_created.json`. See [main.go](main.go) for a complete program.

## How Go types map to JSON Schema

| Go | JSON Schema |
| --- | --- |
| `string`, `bool`, integers, floats | `string`, `boolean`, `integer`, `number` |
| `time.Time` | `string` with format `date-time` |
| `[]byte` | `string` with format `byte` (base64) |
| Slice, array | `array` |
| Map | `object` with `additionalProperties` |
| Named struct | `$ref` to a definition in `$defs`, also for recursive types |
| Embedded struct | Its fields, in the outer object |
| `any`, `json.RawMessage`, a type with `MarshalJSON` | Any value |
| A type with `MarshalText` | `string` |

- **Names** come from the `json` tag, or else from the Go field name.
- **Required fields** are all fields except pointers, slices, and fields with `omitempty` or `omitzero`. A pointer field named `tags` is also required, unless it has one of these options.
- **Null** is valid for pointers, slices, and maps, unless the field has `omitempty` or `omitzero`.
- **Unsupported types**, such as channels and functions, cause a panic, because `encoding/json` cannot encode them.

## Contributors

[@endrit101](https://github.com/endrit101) - Endrit Toplica
