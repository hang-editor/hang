package lsp

import (
	"encoding/json"
	"reflect"
	"strings"

	"typefox.dev/lsp"
)

// typefox.dev/lsp models many "boolean | options" capabilities as options
// only, so a server's `"hoverProvider": true` does not decode. normalize
// rewrites such values against the Go types before decoding: true becomes
// {} (supported, no options) and false is dropped (not supported). A bare
// textDocumentSync kind becomes the options it stands for.

var unmarshaler = reflect.TypeFor[json.Unmarshaler]()

func decodeCapabilities(raw json.RawMessage) (lsp.InitializeResult, error) {
	var res lsp.InitializeResult
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return res, err
	}
	fixed, err := json.Marshal(normalize(v, reflect.TypeFor[lsp.InitializeResult]()))
	if err != nil {
		return res, err
	}
	err = json.Unmarshal(fixed, &res)
	return res, err
}

func normalize(v any, t reflect.Type) any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reflect.PointerTo(t).Implements(unmarshaler) {
		return v // unions decode themselves
	}
	switch t.Kind() {
	case reflect.Struct:
		obj, ok := v.(map[string]any)
		if !ok {
			return v
		}
		fields := jsonFields(t)
		for k, val := range obj {
			ft, ok := fields[k]
			if !ok {
				continue
			}
			base := ft
			for base.Kind() == reflect.Pointer {
				base = base.Elem()
			}
			switch x := val.(type) {
			case bool:
				switch {
				case base.Kind() == reflect.Struct && !reflect.PointerTo(base).Implements(unmarshaler):
					if x {
						obj[k] = map[string]any{}
					} else {
						delete(obj, k)
					}
				case base.Kind() == reflect.String:
					// "string | boolean", typed as string (such as
					// workspaceFolders.changeNotifications): hang does not
					// use these yet, so the boolean is dropped.
					delete(obj, k)
				}
			case float64:
				if base == reflect.TypeFor[lsp.TextDocumentSyncOptions]() {
					obj[k] = map[string]any{"openClose": x != 0, "change": x}
				}
			default:
				obj[k] = normalize(val, ft)
			}
		}
		return obj
	case reflect.Slice:
		arr, ok := v.([]any)
		if !ok {
			return v
		}
		for i := range arr {
			arr[i] = normalize(arr[i], t.Elem())
		}
		return arr
	case reflect.Map:
		obj, ok := v.(map[string]any)
		if !ok {
			return v
		}
		for k := range obj {
			obj[k] = normalize(obj[k], t.Elem())
		}
		return obj
	}
	return v
}

// jsonFields maps the JSON names of a struct's fields, embedded ones
// included, to their types.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				for k, v := range jsonFields(ft) {
					out[k] = v
				}
			}
			continue
		}
		if name == "-" || !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = f.Type
	}
	return out
}
