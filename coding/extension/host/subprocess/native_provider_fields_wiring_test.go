package subprocess

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// carrierFieldExpectedRed lists known drops open on this branch between a
// provider object's wire declaration and the registration carrier the host
// builds from it (nativeProviderProxy.auth); an entry whose field survives
// fails. It is empty since #201.
var carrierFieldExpectedRed = map[string]string{}

// declarationOnlyFields are declaration fields the host consumes itself
// instead of carrying them into the registry.
var declarationOnlyFields = map[string]string{
	"Key":     "the provider's callback key addresses its requests on the extension's connection",
	"Handle":  "the host-assigned handle addresses provider.object calls from other extensions",
	"Methods": "each method is checked below as the carrier member it becomes",
	"OAuth":   "publishNativeProvider registers the legacy OAuth login proxy from it",
}

// unsentDeclarationPaths are declaration leaves of a shared wire type that no
// SDK sends in that position.
var unsentDeclarationPaths = map[string]string{
	"Auth.APIKey.IsSubscription": "Pi's ApiKeyAuth has no isSubscription (auth/types.ts); the wire type is shared with OAuth",
	"Auth.APIKey.LoginLabel":     "Pi's ApiKeyAuth has no loginLabel (auth/types.ts); the wire type is shared with OAuth",
}

// fillDeclaration sets every leaf: strings to "probe-<path>", bools to true,
// pointers to filled values, maps and slices to one filled element.
func fillDeclaration(value reflect.Value, path string) {
	switch value.Kind() {
	case reflect.Pointer:
		value.Set(reflect.New(value.Type().Elem()))
		fillDeclaration(value.Elem(), path)
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() {
				fillDeclaration(value.Field(i), strings.TrimPrefix(path+"."+value.Type().Field(i).Name, "."))
			}
		}
	case reflect.String:
		value.SetString("probe-" + path)
	case reflect.Bool:
		value.SetBool(true)
	case reflect.Map:
		value.Set(reflect.MakeMap(value.Type()))
		key, elem := reflect.New(value.Type().Key()).Elem(), reflect.New(value.Type().Elem()).Elem()
		fillDeclaration(key, path+".key")
		fillDeclaration(elem, path)
		value.SetMapIndex(key, elem)
	case reflect.Slice:
		elem := reflect.New(value.Type().Elem()).Elem()
		fillDeclaration(elem, path)
		value.Set(reflect.Append(reflect.MakeSlice(value.Type(), 0, 1), elem))
	}
}

// carrierPath resolves a dotted path in the carrier, matching each segment case-insensitively.
func carrierPath(value reflect.Value, path string) (reflect.Value, bool) {
	for segment := range strings.SplitSeq(path, ".") {
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return reflect.Value{}, false
			}
			value = value.Elem()
		}
		if value.Kind() != reflect.Struct {
			return reflect.Value{}, false
		}
		field, ok := value.Type().FieldByNameFunc(func(name string) bool { return strings.EqualFold(name, segment) })
		if !ok {
			return reflect.Value{}, false
		}
		value = value.FieldByIndex(field.Index)
	}
	return value, true
}

// wireValue renders a value as JSON after dereferencing, so a *string and a
// string, or a header map and ai.ProviderHeaders, compare by content.
func wireValue(value reflect.Value) string {
	for value.Kind() == reflect.Pointer && !value.IsNil() {
		value = value.Elem()
	}
	data, err := json.Marshal(value.Interface())
	if err != nil {
		return fmt.Sprintf("%v", value.Interface())
	}
	return string(data)
}

// callCarrierMember calls a carrier function with zero arguments and a bounded context and returns the object methods it requested.
func callCarrierMember(t *testing.T, fn reflect.Value, invoked <-chan string) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	args := make([]reflect.Value, fn.Type().NumIn())
	for i := range args {
		if fn.Type().In(i) == reflect.TypeFor[context.Context]() {
			args[i] = reflect.ValueOf(ctx)
		} else {
			args[i] = reflect.New(fn.Type().In(i)).Elem()
		}
	}
	fn.Call(args)
	var sent []string
	for {
		select {
		case method := <-invoked:
			sent = append(sent, method)
		default:
			return sent
		}
	}
}
