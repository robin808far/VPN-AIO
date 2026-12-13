package contract

import (
	"bytes"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
)

func jsonBoundaryObjectChain(depth int, leaf string) string {
	return strings.Repeat(`{"next":`, depth-1) + leaf + strings.Repeat("}", depth-1)
}

func TestDecodeJSONExactByteBoundaryIncludesWhitespace(t *testing.T) {
	const body = `{"name":"مرز"}`
	padding := strings.Repeat(" ", MaxJSONBytes-len(body))
	for _, tc := range []struct{ name, body string }{
		{"leading", padding + body},
		{"trailing", body + padding},
		{"both", padding[:len(padding)/2] + body + padding[len(padding)/2:]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.body) != MaxJSONBytes {
				t.Fatalf("fixture bytes=%d want=%d", len(tc.body), MaxJSONBytes)
			}
			var out Node
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err != nil || out.Name != "مرز" {
				t.Fatalf("exact byte boundary rejected: name=%q err=%v", out.Name, err)
			}
		})
		t.Run(tc.name+"_one_byte_over", func(t *testing.T) {
			out := Node{Name: "unchanged"}
			before := out
			if err := DecodeJSON(strings.NewReader(tc.body+"\n"), &out); err == nil {
				t.Fatal("valid object plus one excess whitespace byte was accepted")
			}
			if out != before {
				t.Fatalf("oversize object changed destination: %+v", out)
			}
		})
	}
}

func TestDecodeJSONDepthBoundaryForMapShapes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  string
		valid bool
	}{
		{"empty_object_at_32", jsonBoundaryObjectChain(32, `{}`), true},
		{"empty_object_at_33", jsonBoundaryObjectChain(33, `{}`), false},
		// Scalars also consume a depth step: a value in object 32 is depth 33.
		{"scalar_at_32", jsonBoundaryObjectChain(31, `{"value":true}`), true},
		{"scalar_at_33", jsonBoundaryObjectChain(32, `{"value":true}`), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want map[string]any
			if err := json.Unmarshal([]byte(tc.body), &want); err != nil {
				t.Fatalf("fixture is not a valid JSON map: %v", err)
			}
			out := map[string]any{"unchanged": true}
			err := DecodeJSON(strings.NewReader(tc.body), &out)
			if !tc.valid {
				if err == nil {
					t.Fatal("depth 33 was accepted")
				}
				if !reflect.DeepEqual(out, map[string]any{"unchanged": true}) {
					t.Fatalf("excess depth changed destination: %+v", out)
				}
				return
			}
			delete(out, "unchanged") // Successful map decoding preserves existing keys.
			if err != nil || !reflect.DeepEqual(out, want) {
				t.Fatalf("depth 32 changed map: got=%+v want=%+v err=%v", out, want, err)
			}
		})
	}
}

func TestDecodeJSONRejectsEscapedDuplicateKeys(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"canonical_then_escape", `{"name":"first","na\u006de":"second"}`},
		{"escape_then_canonical", `{"\u006eame":"first","name":"second"}`},
		{"nested_map", `{"lookup":{"target":{"name":"first","\u006eame":"second"}}}`},
		{"surrogate_pair", `{"\uD83D\uDE00":1,"😀":2}`},
		{"escaped_backslash", `{"value":{"a\\b":1,"a\u005cb":2}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := map[string]any{"unchanged": true}
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err == nil {
				t.Fatal("different encodings of the same key were accepted")
			}
			if !reflect.DeepEqual(out, map[string]any{"unchanged": true}) {
				t.Fatalf("duplicate key changed destination: %+v", out)
			}
		})
	}
}

func TestDecodeJSONRejectsNestedStatusSchemaFields(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"health_unknown", `{"health":{"control":"ready","extra":true}}`},
		{"capabilities_unknown", `{"capabilities":{"management":true,"shell":true}}`},
		{"capabilities_case_alias", `{"capabilities":{"nodeInventory":true,"NodeInventory":false}}`},
		{"escaped_nested_alias", `{"capabilities":{"\u004danagement":true}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := Status{Health: Health{Control: "unchanged"}, Capabilities: Capabilities{Management: true}}
			before := out
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err == nil {
				t.Fatal("nested field outside the Status schema was accepted")
			}
			if out != before {
				t.Fatalf("invalid nested Status changed destination: %+v", out)
			}
		})
	}
}

func TestDecodeJSONRejectsNumbersOutsideTypedDTO(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"uint64_overflow", "18446744073709551616"},
		{"negative", "-1"},
		{"fraction", "1.25"},
		{"positive_float_overflow", "1e309"},
		{"negative_float_overflow", "-1e309"},
		{"tiny_exponent", "1e-400"},
		{"integer_as_string", `"18446744073709551616"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out Node
			if err := DecodeJSON(strings.NewReader(`{"revision":`+tc.value+`}`), &out); err == nil {
				t.Fatalf("number outside uint64 DTO accepted: value=%s decoded=%d", tc.value, out.Revision)
			}
		})
	}
	// DecodeJSON checks the Go type; Node.Validate enforces the smaller API limit.
	// The token validation pass must not round this integer through float64.
	var out Node
	if err := DecodeJSON(strings.NewReader(`{"revision":18446744073709551615}`), &out); err != nil || out.Revision != math.MaxUint64 {
		t.Fatalf("uint64 boundary lost precision: revision=%d err=%v", out.Revision, err)
	}
}

func TestDecodeJSONRejectsNonObjectAndTrailingTokens(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"array_root", `[{"name":"relay"}]`},
		{"boolean_root", `true`},
		{"string_root", `"relay"`},
		{"trailing_array", `{"name":"relay"} []`},
		{"trailing_null", `{"name":"relay"} null`},
		{"trailing_nul", "{\"name\":\"relay\"}\x00"},
		{"trailing_comment", "{\"name\":\"relay\"} // comment"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := Node{Name: "unchanged"}
			before := out
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err == nil {
				t.Fatal("non-object or trailing token was accepted")
			}
			if out != before {
				t.Fatalf("invalid framing changed destination: %+v", out)
			}
		})
	}
}

func FuzzDecodeJSON(f *testing.F) {
	for _, seed := range []string{
		`{}`,
		`{"name":"relay","revision":9007199254740991}`,
		`{"name":"first","na\u006de":"second"}`,
		`{"lookup":{"target":{"Name":"alias"}}}`,
		`{"health":{"unknown":true}}`,
		`{"revision":18446744073709551615}`,
		`{"revision":18446744073709551616}`,
		`{"revision":1e309}`,
		`{} []`,
		`[]`,
		`null`,
		jsonBoundaryObjectChain(32, `{}`),
		jsonBoundaryObjectChain(33, `{}`),
		jsonBoundaryObjectChain(31, `{"value":true}`),
		jsonBoundaryObjectChain(32, `{"value":true}`),
		`{}` + strings.Repeat(" ", MaxJSONBytes-2),
		`{}` + strings.Repeat(" ", MaxJSONBytes-1),
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, body []byte) {
		var got map[string]json.RawMessage
		if err := DecodeJSON(bytes.NewReader(body), &got); err == nil {
			if len(body) > MaxJSONBytes || got == nil {
				t.Fatal("accepted an oversized body or a non-object root")
			}
			var want map[string]json.RawMessage
			if err := json.Unmarshal(body, &want); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("accepted object disagrees with standard JSON: err=%v", err)
			}
		}
		var gotNode Node
		if err := DecodeJSON(bytes.NewReader(body), &gotNode); err != nil {
			return
		}
		if len(body) > MaxJSONBytes {
			t.Fatal("typed DTO accepted an oversized body")
		}
		var wantNode Node
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
			t.Fatalf("typed DTO accepted a non-object root: %v", err)
		}
		for key := range fields {
			switch key {
			case "id", "role", "name", "endpoint", "trustRef", "revision":
			default:
				t.Fatalf("typed DTO accepted a non-schema key: %q", key)
			}
		}
		if err := json.Unmarshal(body, &wantNode); err != nil || gotNode != wantNode {
			t.Fatalf("accepted DTO changed a typed value: got=%+v want=%+v err=%v", gotNode, wantNode, err)
		}
	})
}
