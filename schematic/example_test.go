package schematic_test

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/sadrishehu/schematic/schematic"
)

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

func ExampleGenerateSchema() {
	schema := schematic.GenerateSchema(
		OrderCreated{},
		"Order Created",
		"https://json-schema.org/draft/2020-12/schema",
	)

	out, _ := json.MarshalIndent(schema, "", "  ")
	fmt.Println(string(out))
	// Output:
	// {
	//   "$schema": "https://json-schema.org/draft/2020-12/schema",
	//   "title": "Order Created",
	//   "type": "object",
	//   "required": [
	//     "id",
	//     "placed_at"
	//   ],
	//   "properties": {
	//     "id": {
	//       "type": "string",
	//       "description": "ID"
	//     },
	//     "items": {
	//       "type": "array",
	//       "description": "Items",
	//       "items": {
	//         "$ref": "#/$defs/Item"
	//       }
	//     },
	//     "note": {
	//       "type": [
	//         "string",
	//         "null"
	//       ],
	//       "description": "Note"
	//     },
	//     "placed_at": {
	//       "type": "string",
	//       "description": "PlacedAt",
	//       "format": "date-time"
	//     }
	//   },
	//   "$defs": {
	//     "Item": {
	//       "type": "object",
	//       "required": [
	//         "sku",
	//         "quantity"
	//       ],
	//       "properties": {
	//         "quantity": {
	//           "type": "integer",
	//           "description": "Quantity"
	//         },
	//         "sku": {
	//           "type": "string",
	//           "description": "SKU"
	//         }
	//       }
	//     }
	//   }
	// }
}
