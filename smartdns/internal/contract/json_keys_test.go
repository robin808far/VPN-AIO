package contract

import (
	"reflect"
	"strings"
	"testing"
)

func TestDecodeJSONRequiresExactDTOKeys(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"alias_alone", `{"Name":"changed"}`},
		{"canonical_then_alias", `{"name":"first","NAME":"changed"}`},
		{"alias_then_canonical", `{"NAME":"first","name":"changed"}`},
		{"escaped_alias", `{"\u004eame":"changed"}`},
		{"mixed_case_tag_alias", `{"TrustRef":"changed"}`},
		{"unknown_field", `{"extra":"changed"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := Node{Name: "original", TrustRef: "original-ca"}
			before := out
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err == nil {
				t.Errorf("non-schema key accepted: %s", tc.body)
			}
			if out != before {
				t.Errorf("invalid object changed destination: %+v", out)
			}
		})
	}
	var out Node
	if err := DecodeJSON(strings.NewReader(`{"name":"Relay","trustRef":"relay-ca"}`), &out); err != nil || out.Name != "Relay" || out.TrustRef != "relay-ca" {
		t.Fatalf("canonical fields changed: %+v, %v", out, err)
	}
}

func TestDecodeJSONExactKeysAtNestedDTOBoundaries(t *testing.T) {
	type child struct {
		Name string `json:"name"`
	}
	type document struct {
		Child    *child           `json:"child"`
		Children []child          `json:"children"`
		Lookup   map[string]child `json:"lookup"`
	}
	for _, tc := range []struct{ name, body string }{
		{"pointer", `{"child":{"Name":"changed"}}`},
		{"slice", `{"children":[{"name":"first","NAME":"changed"}]}`},
		{"map_value", `{"lookup":{"FreeKey":{"Name":"changed"}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := document{Child: &child{Name: "original"}}
			before := document{Child: &child{Name: "original"}}
			if err := DecodeJSON(strings.NewReader(tc.body), &out); err == nil {
				t.Errorf("nested alias accepted: %s", tc.body)
			}
			if !reflect.DeepEqual(out, before) {
				t.Errorf("invalid object changed destination: %+v", out)
			}
		})
	}
	var out document
	if err := DecodeJSON(strings.NewReader(`{"child":{"name":"one"},"children":[{"name":"two"}],"lookup":{"FreeKey":{"name":"three"},"freekey":{"name":"four"}}}`), &out); err != nil || out.Child == nil || out.Child.Name != "one" || len(out.Children) != 1 || out.Children[0].Name != "two" || out.Lookup["FreeKey"].Name != "three" || out.Lookup["freekey"].Name != "four" {
		t.Fatalf("canonical nested fields or distinct map keys changed: %+v, %v", out, err)
	}
}
