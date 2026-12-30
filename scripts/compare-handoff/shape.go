package main

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type fields = map[string]any

// Read the required members and scalar types from the CLI result structs.
// Keep the original object for comparison so newer fields survive decoding.
func shape(path string, value any, typ reflect.Type) string {
	switch typ.Kind() {
	case reflect.Pointer:
		if value == nil {
			return ""
		}
		return shape(path, value, typ.Elem())
	case reflect.Struct:
		obj, ok := value.(fields)
		if !ok {
			return path
		}
		for field := range typ.Fields() {
			if field.Anonymous {
				if problem := shape(path, value, field.Type); problem != "" {
					return problem
				}
				continue
			}
			key, options, _ := strings.Cut(field.Tag.Get("json"), ",")
			member, ok := obj[key]
			if !ok && options == "omitempty" {
				continue
			}
			if !ok || member == nil && options == "omitempty" {
				return path + "." + key
			}
			if problem := shape(path+"."+key, member, field.Type); problem != "" {
				return problem
			}
		}
	case reflect.Slice:
		array, ok := value.([]any)
		if !ok {
			return path
		}
		for i, item := range array {
			if problem := shape(fmt.Sprintf("%s[%d]", path, i), item, typ.Elem()); problem != "" {
				return problem
			}
		}
	case reflect.Map:
		obj, ok := value.(fields)
		if !ok {
			return path
		}
		for _, v := range obj {
			if shape(path, v, typ.Elem()) != "" {
				return path
			}
		}
	case reflect.Int, reflect.Int64:
		number, ok := value.(json.Number)
		if !ok {
			return path
		}
		if _, err := number.Int64(); err != nil {
			return path
		}
	case reflect.String:
		if _, ok := value.(string); !ok {
			return path
		}
	case reflect.Bool:
		if _, ok := value.(bool); !ok {
			return path
		}
	default:
		return path
	}
	return ""
}

func difference(path string, a, b any) string {
	if reflect.DeepEqual(a, b) {
		return ""
	}
	switch left := a.(type) {
	case fields:
		right, ok := b.(fields)
		if !ok {
			return path
		}
		keys := make([]string, 0, len(left)+len(right))
		for key := range left {
			keys = append(keys, key)
		}
		for key := range right {
			if _, ok := left[key]; !ok {
				keys = append(keys, key)
			}
		}
		slices.Sort(keys)
		for _, key := range keys {
			x, xok := left[key]
			y, yok := right[key]
			child := path + "." + key
			if xok != yok {
				return child
			}
			if field := difference(child, x, y); field != "" {
				return field
			}
		}
	case []any:
		right, ok := b.([]any)
		if !ok || len(right) != len(left) {
			return path
		}
		for i, v := range left {
			if field := difference(fmt.Sprintf("%s[%d]", path, i), v, right[i]); field != "" {
				return field
			}
		}
	}
	return path
}
