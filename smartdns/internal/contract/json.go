package contract

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
)

// DecodeJSON accepts one bounded object, rejects duplicate keys at every depth
// and requires exact JSON field names for destination structs.
func DecodeJSON(r io.Reader, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r, MaxJSONBytes+1))
	if err != nil {
		return err
	}
	if len(b) > MaxJSONBytes {
		return errors.New("JSON body exceeds limit")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	if err := checkObject(d, reflect.TypeOf(dst)); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return errors.New("trailing JSON")
	}
	d = json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	return d.Decode(dst)
}

func checkObject(d *json.Decoder, dst reflect.Type) error {
	t, err := d.Token()
	if err != nil || t != json.Delim('{') {
		return errors.New("expected JSON object")
	}
	return checkMembers(d, 1, dst)
}

func checkMembers(d *json.Decoder, depth int, dst reflect.Type) error {
	if depth > 32 {
		return errors.New("JSON nesting exceeds limit")
	}
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return err
		}
		key, ok := t.(string)
		if !ok || seen[key] {
			return errors.New("duplicate or invalid JSON key")
		}
		seen[key] = true
		member, err := jsonMemberType(dst, key)
		if err != nil {
			return err
		}
		if err := checkValue(d, depth+1, member); err != nil {
			return err
		}
	}
	t, err := d.Token()
	if err != nil || t != json.Delim('}') {
		return errors.New("invalid JSON object")
	}
	return nil
}

func checkValue(d *json.Decoder, depth int, dst reflect.Type) error {
	if depth > 32 {
		return errors.New("JSON nesting exceeds limit")
	}
	t, err := d.Token()
	if err != nil {
		return err
	}
	switch t {
	case json.Delim('{'):
		return checkMembers(d, depth, dst)
	case json.Delim('['):
		var element reflect.Type
		if dst = jsonIndirectType(dst); dst != nil && (dst.Kind() == reflect.Slice || dst.Kind() == reflect.Array) {
			element = dst.Elem()
		}
		for d.More() {
			if err := checkValue(d, depth+1, element); err != nil {
				return err
			}
		}
		end, err := d.Token()
		if err != nil || end != json.Delim(']') {
			return errors.New("invalid JSON array")
		}
	}
	return nil
}

func jsonIndirectType(dst reflect.Type) reflect.Type {
	for dst != nil && dst.Kind() == reflect.Pointer {
		dst = dst.Elem()
	}
	return dst
}

func jsonMemberType(dst reflect.Type, key string) (reflect.Type, error) {
	dst = jsonIndirectType(dst)
	if dst == nil {
		return nil, nil
	}
	switch dst.Kind() {
	case reflect.Map:
		return dst.Elem(), nil
	case reflect.Struct:
		for i := 0; i < dst.NumField(); i++ {
			field := dst.Field(i)
			if !field.IsExported() {
				continue
			}
			name := strings.SplitN(field.Tag.Get("json"), ",", 2)[0]
			if name == "-" {
				continue
			}
			if name == "" {
				name = field.Name
			}
			if key == name {
				return field.Type, nil
			}
		}
		return nil, errors.New("unknown JSON field")
	}
	return nil, nil
}
