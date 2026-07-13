// Copyright 2025 TasteCode - AutoByTaste Corporation. All rights reserved.
// Use of this source code is governed by the TasteCode Commercial License
// found in the LICENSE file.
// JsonType enum (Null/Bool/Number/String/Array/Object) for introspecting JSON values during config validation. Provides type-checking helpers used by the validator.
package config

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// JsonType represents the type of a JSON value.
type JsonType int

const (
	JsonNull   JsonType = iota // null
	JsonBool                   // true/false
	JsonNumber                 // integer or float
	JsonString                 // string
	JsonArray                  // array
	JsonObject                 // object
)

// JsonType.String returns the string representation used for display and logging.
func (t JsonType) String() string {
	switch t {
	case JsonNull:
		return "null"
	case JsonBool:
		return "bool"
	case JsonNumber:
		return "number"
	case JsonString:
		return "string"
	case JsonArray:
		return "array"
	case JsonObject:
		return "object"
	default:
		return fmt.Sprintf("unknown(%d)", t)
	}
}

// JsonValue represents a JSON value with type-safe accessors.
type JsonValue struct {
	Type  JsonType
	Value interface{}
}

// JsonError represents an error during JSON parsing or manipulation.
type JsonError struct {
	Message string
}

// JsonError.Error returns the error message for this error value.
func (e *JsonError) Error() string { return e.Message }

// NewJsonValue creates a JsonValue from any Go value.
func NewJsonValue(v interface{}) JsonValue {
	switch val := v.(type) {
	case nil:
		return JsonValue{Type: JsonNull, Value: nil}
	case bool:
		return JsonValue{Type: JsonBool, Value: val}
	case int:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case int8:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case int16:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case int32:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case int64:
		return JsonValue{Type: JsonNumber, Value: val}
	case uint:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case uint8:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case uint16:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case uint32:
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case uint64:
		if val > 0x7FFFFFFFFFFFFFFF {
			return JsonValue{Type: JsonString, Value: strconv.FormatUint(val, 10)}
		}
		return JsonValue{Type: JsonNumber, Value: int64(val)}
	case float32:
		return JsonValue{Type: JsonNumber, Value: float64(val)}
	case float64:
		return JsonValue{Type: JsonNumber, Value: val}
	case string:
		return JsonValue{Type: JsonString, Value: val}
	case []interface{}:
		arr := make([]JsonValue, len(val))
		for i, item := range val {
			arr[i] = NewJsonValue(item)
		}
		return JsonValue{Type: JsonArray, Value: arr}
	case map[string]interface{}:
		obj := make(map[string]JsonValue, len(val))
		for k, v := range val {
			obj[k] = NewJsonValue(v)
		}
		return JsonValue{Type: JsonObject, Value: obj}
	default:
		return JsonValue{Type: JsonNull, Value: nil}
	}
}

// Parse parses a JSON string into a JsonValue.
func Parse(source string) (JsonValue, error) {
	var raw interface{}
	if err := json.Unmarshal([]byte(source), &raw); err != nil {
		return JsonValue{}, &JsonError{Message: fmt.Sprintf("invalid JSON: %v", err)}
	}
	return NewJsonValue(raw), nil
}

// Render serializes a JsonValue back to a compact JSON string.
func (j JsonValue) Render() string {
	data, _ := json.Marshal(j.ToInterface())
	return string(data)
}

// ToInterface converts the JsonValue back to a plain Go value.
func (j JsonValue) ToInterface() interface{} {
	switch j.Type {
	case JsonNull:
		return nil
	case JsonBool:
		if v, ok := j.Value.(bool); ok {
			return v
		}
		return false
	case JsonNumber:
		return j.Value
	case JsonString:
		if v, ok := j.Value.(string); ok {
			return v
		}
		return ""
	case JsonArray:
		if arr, ok := j.Value.([]JsonValue); ok {
			result := make([]interface{}, len(arr))
			for i, item := range arr {
				result[i] = item.ToInterface()
			}
			return result
		}
		return nil
	case JsonObject:
		if obj, ok := j.Value.(map[string]JsonValue); ok {
			result := make(map[string]interface{}, len(obj))
			for k, v := range obj {
				result[k] = v.ToInterface()
			}
			return result
		}
		return nil
	default:
		return nil
	}
}

// AsObject returns the value as a map of string to JsonValue.
func (j *JsonValue) AsObject() map[string]JsonValue {
	if j.Type == JsonObject {
		if obj, ok := j.Value.(map[string]JsonValue); ok {
			return obj
		}
	}
	return nil
}

// AsArray returns the value as a slice of JsonValue.
func (j *JsonValue) AsArray() []JsonValue {
	if j.Type == JsonArray {
		if arr, ok := j.Value.([]JsonValue); ok {
			return arr
		}
	}
	return nil
}

// AsString returns the value as a string.
func (j *JsonValue) AsString() string {
	if j.Type == JsonString {
		if v, ok := j.Value.(string); ok {
			return v
		}
	}
	return ""
}

// AsBool returns the value as a bool.
func (j *JsonValue) AsBool() bool {
	if j.Type == JsonBool {
		if v, ok := j.Value.(bool); ok {
			return v
		}
	}
	return false
}

// AsInt64 returns the value as an int64.
func (j *JsonValue) AsInt64() int64 {
	if j.Type == JsonNumber {
		switch v := j.Value.(type) {
		case int64:
			return v
		case float64:
			return int64(v)
		default:
			return 0
		}
	}
	return 0
}

// AsFloat64 returns the value as a float64.
func (j *JsonValue) AsFloat64() float64 {
	if j.Type == JsonNumber {
		switch v := j.Value.(type) {
		case float64:
			return v
		case int64:
			return float64(v)
		default:
			return 0
		}
	}
	return 0
}

// Get retrieves a field from an object by key.
func (j *JsonValue) Get(key string) *JsonValue {
	obj := j.AsObject()
	if obj == nil {
		return nil
	}
	if v, ok := obj[key]; ok {
		return &v
	}
	return nil
}

// Index retrieves an element from an array by index.
func (j *JsonValue) Index(idx int) *JsonValue {
	arr := j.AsArray()
	if arr == nil || idx < 0 || idx >= len(arr) {
		return nil
	}
	return &arr[idx]
}

// Len returns the length of an array or object, or -1 if not applicable.
func (j *JsonValue) Len() int {
	switch j.Type {
	case JsonArray:
		if arr, ok := j.Value.([]JsonValue); ok {
			return len(arr)
		}
	case JsonObject:
		if obj, ok := j.Value.(map[string]JsonValue); ok {
			return len(obj)
		}
	}
	return -1
}

// Keys returns the keys of an object.
func (j *JsonValue) Keys() []string {
	obj := j.AsObject()
	if obj == nil {
		return nil
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	return keys
}

// unmarshalJSON is a helper for config loading.
func unmarshalJSON(data []byte, v interface{}) error {
	return json.Unmarshal(data, v)
}

// MustParse parses JSON and panics on error (for constants/defaults).
func MustParse(source string) JsonValue {
	v, err := Parse(source)
	if err != nil {
		panic(fmt.Sprintf("jsonutil: failed to parse JSON: %v", err))
	}
	return v
}

// Pretty renders a JsonValue as indented JSON.
func (j JsonValue) Pretty() string {
	data, _ := json.MarshalIndent(j.ToInterface(), "", "  ")
	return string(data)
}

// Contains checks if an object has the given key.
func (j *JsonValue) Contains(key string) bool {
	obj := j.AsObject()
	if obj == nil {
		return false
	}
	_, ok := obj[key]
	return ok
}

// MergeInto merges a JsonValue's fields into a map[string]interface{}.
func (j *JsonValue) MergeInto(m map[string]interface{}) {
	obj := j.AsObject()
	if obj == nil {
		return
	}
	for k, v := range obj {
		m[k] = v.ToInterface()
	}
}

// Flatten flattens a nested JsonValue into dot-notation keys.
func (j *JsonValue) Flatten(prefix string) map[string]string {
	result := make(map[string]string)
	j.flattenInto(result, prefix)
	return result
}

// JsonValue.flattenInto implements the flatten into operation for the JsonValue receiver.
func (j *JsonValue) flattenInto(result map[string]string, prefix string) {
	switch j.Type {
	case JsonObject:
		obj := j.AsObject()
		for k, v := range obj {
			key := prefix + "." + k
			if prefix == "" {
				key = k
			}
			v.flattenInto(result, key)
		}
	default:
		result[prefix] = j.Render()
	}
}

// Stringify converts a JsonValue to a human-readable string representation.
func (j *JsonValue) Stringify() string {
	switch j.Type {
	case JsonNull:
		return "null"
	case JsonBool:
		if v, ok := j.Value.(bool); ok {
			return strconv.FormatBool(v)
		}
		return "false"
	case JsonNumber:
		switch v := j.Value.(type) {
		case int64:
			return strconv.FormatInt(v, 10)
		case float64:
			s := strconv.FormatFloat(v, 'g', -1, 64)
			if strings.Contains(s, ".") || strings.Contains(s, "e") {
				return s
			}
			return s + ".0"
		default:
			return fmt.Sprintf("%v", v)
		}
	case JsonString:
		if v, ok := j.Value.(string); ok {
			return escapeForDisplay(v)
		}
		return "null"
	case JsonArray:
		arr := j.AsArray()
		parts := make([]string, len(arr))
		for i, item := range arr {
			parts[i] = item.Stringify()
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case JsonObject:
		obj := j.AsObject()
		pairs := make([]string, 0, len(obj))
		for k, v := range obj {
			pairs = append(pairs, fmt.Sprintf("%s=%s", k, v.Stringify()))
		}
		return "{" + strings.Join(pairs, ", ") + "}"
	default:
		return "null"
	}
}

// escapeForDisplay escapes control characters for display.
func escapeForDisplay(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(fmt.Sprintf("\\u%04x", r))
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
