package config

import (
	"fmt"
	"math"

	rt "code.knabel.dev/zirric-lang/zirric/pkg/runtime"
	"code.knabel.dev/zirric-lang/zirric/pkg/vm"

	"code.knabel.dev/zirric-lang/hang/internal/lsp"
)

// serverValues turns server configs into hang.LanguageServer values, the
// defaults configure starts from.
func serverValues(m *vm.VM, servers []lsp.ServerConfig) (rt.Array, error) {
	out := rt.Array{}
	for _, s := range servers {
		files := rt.Dict{}
		for k, v := range s.Files {
			files[rt.String(k)] = rt.String(v)
		}
		settings, err := toZirric(map[string]any(s.Settings))
		if err != nil {
			return nil, fmt.Errorf("%s settings: %w", s.Name, err)
		}
		if s.Settings == nil {
			settings = rt.Dict{}
		}
		v, err := rt.MakeDataValueNamed(m, "hang", "LanguageServer", map[string]rt.RuntimeValue{
			"name": rt.String(s.Name), "command": stringArray(s.Command), "files": files,
			"rootMarkers": stringArray(s.RootMarkers), "autoFormat": rt.Bool(s.AutoFormat), "settings": settings,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func stringArray(list []string) rt.Array {
	out := make(rt.Array, len(list))
	for i, s := range list {
		out[i] = rt.String(s)
	}
	return out
}

// convertServers reads the servers configure returned. Env is kept from
// the built-in server of the same name.
func convertServers(v rt.RuntimeValue, defaults []lsp.ServerConfig) ([]lsp.ServerConfig, error) {
	list, ok := v.(rt.Array)
	if !ok {
		return nil, fmt.Errorf("servers is not a list")
	}
	var out []lsp.ServerConfig
	for i, s := range list {
		if rt.TypeName(s) != "LanguageServer" {
			return nil, fmt.Errorf("servers[%d] is a %s, not a hang.LanguageServer", i, rt.TypeName(s))
		}
		cfg := lsp.ServerConfig{Name: str(s.Lookup("name")), Files: map[string]string{}}
		where := fmt.Sprintf("servers[%d] (%s)", i, cfg.Name)
		var err error
		if cfg.Command, err = stringList(s.Lookup("command")); err != nil || len(cfg.Command) == 0 {
			return nil, fmt.Errorf("%s: command must be a non-empty list of strings", where)
		}
		if cfg.RootMarkers, err = stringList(s.Lookup("rootMarkers")); err != nil {
			return nil, fmt.Errorf("%s: rootMarkers: %w", where, err)
		}
		files, ok := s.Lookup("files").(rt.Dict)
		if !ok {
			return nil, fmt.Errorf("%s: files must be a dict", where)
		}
		for k, v := range files {
			ks, ok1 := k.(rt.String)
			vs, ok2 := v.(rt.String)
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("%s: files must map strings to strings", where)
			}
			cfg.Files[string(ks)] = string(vs)
		}
		auto, ok := s.Lookup("autoFormat").(rt.Bool)
		if !ok {
			return nil, fmt.Errorf("%s: autoFormat must be a Bool", where)
		}
		cfg.AutoFormat = bool(auto)
		settings, err := fromZirric(s.Lookup("settings"))
		if err != nil {
			return nil, fmt.Errorf("%s: settings: %w", where, err)
		}
		if m, ok := settings.(map[string]any); ok && len(m) > 0 {
			cfg.Settings = m
		} else if !ok && settings != nil {
			return nil, fmt.Errorf("%s: settings must be a dict", where)
		}
		for _, d := range defaults {
			if d.Name == cfg.Name {
				cfg.Env = d.Env
			}
		}
		out = append(out, cfg)
	}
	return out, nil
}

func stringList(v rt.RuntimeValue) ([]string, error) {
	list, ok := v.(rt.Array)
	if !ok {
		return nil, fmt.Errorf("not a list")
	}
	out := make([]string, len(list))
	for i, x := range list {
		s, ok := x.(rt.String)
		if !ok {
			return nil, fmt.Errorf("item %d is not a string", i)
		}
		out[i] = string(s)
	}
	return out, nil
}

// toZirric converts JSON-like Go values to Zirric values.
func toZirric(v any) (rt.RuntimeValue, error) {
	switch v := v.(type) {
	case nil:
		return nil, nil
	case bool:
		return rt.Bool(v), nil
	case string:
		return rt.String(v), nil
	case int:
		return rt.Int(v), nil
	case float64:
		if v == math.Trunc(v) && math.Abs(v) < 1<<53 {
			return rt.Int(v), nil
		}
		return rt.Float(v), nil
	case []any:
		out := make(rt.Array, len(v))
		for i, x := range v {
			z, err := toZirric(x)
			if err != nil {
				return nil, err
			}
			out[i] = z
		}
		return out, nil
	case map[string]any:
		out := rt.Dict{}
		for k, x := range v {
			z, err := toZirric(x)
			if err != nil {
				return nil, err
			}
			out[rt.String(k)] = z
		}
		return out, nil
	}
	return nil, fmt.Errorf("cannot pass a %T to Zirric", v)
}

// fromZirric converts Zirric values to JSON-like Go values: dicts need
// string keys.
func fromZirric(v rt.RuntimeValue) (any, error) {
	switch v := v.(type) {
	case nil:
		return nil, nil
	case rt.Bool:
		return bool(v), nil
	case rt.String:
		return string(v), nil
	case rt.Int:
		return int64(v), nil
	case rt.Float:
		return float64(v), nil
	case rt.Array:
		out := make([]any, len(v))
		for i, x := range v {
			g, err := fromZirric(x)
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			out[i] = g
		}
		return out, nil
	case rt.Dict:
		out := map[string]any{}
		for k, x := range v {
			ks, ok := k.(rt.String)
			if !ok {
				return nil, fmt.Errorf("a key is a %s, not a String", rt.TypeName(k))
			}
			g, err := fromZirric(x)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", ks, err)
			}
			out[string(ks)] = g
		}
		return out, nil
	}
	if rt.TypeName(v) == "Void" {
		return nil, nil
	}
	return nil, fmt.Errorf("a %s cannot be sent to a language server", rt.TypeName(v))
}
