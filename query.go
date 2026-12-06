package pinga

import (
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// encodeQuery lê os campos com tag `url:"nome"` de uma struct (ou ponteiro para struct). Valor
// zero é omitido; para mandar `false` ou `0`, use ponteiro (pinga.Bool, pinga.Int).
func encodeQuery(params any) url.Values {
	values := url.Values{}
	if params == nil {
		return values
	}
	v := reflect.ValueOf(params)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return values
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return values
	}
	t := v.Type()
	for i := range t.NumField() {
		name, ok := t.Field(i).Tag.Lookup("url")
		if !ok || name == "-" {
			continue
		}
		name, _, _ = strings.Cut(name, ",")
		addQuery(values, name, v.Field(i))
	}
	return values
}

func addQuery(values url.Values, name string, f reflect.Value) {
	if f.Kind() == reflect.Pointer {
		if f.IsNil() {
			return
		}
		f = f.Elem()
		// Ponteiro não nulo: manda mesmo o valor zero.
		if s, ok := formatScalar(f); ok {
			values.Add(name, s)
		}
		return
	}
	if f.Kind() == reflect.Slice {
		for j := range f.Len() {
			if s, ok := formatScalar(f.Index(j)); ok {
				values.Add(name, s)
			}
		}
		return
	}
	if f.IsZero() {
		return
	}
	if s, ok := formatScalar(f); ok {
		values.Add(name, s)
	}
}

func formatScalar(f reflect.Value) (string, bool) {
	if t, ok := f.Interface().(time.Time); ok {
		return t.UTC().Format(time.RFC3339Nano), true
	}
	switch f.Kind() {
	case reflect.String:
		return f.String(), true
	case reflect.Bool:
		return strconv.FormatBool(f.Bool()), true
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(f.Int(), 10), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(f.Uint(), 10), true
	}
	return "", false
}

// Bool devolve um ponteiro para b (campos opcionais).
func Bool(b bool) *bool { return &b }

// Int devolve um ponteiro para i (campos opcionais).
func Int(i int) *int { return &i }

// String devolve um ponteiro para s (campos opcionais).
func String(s string) *string { return &s }
