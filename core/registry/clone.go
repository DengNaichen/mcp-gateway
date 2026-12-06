package registry

import (
	"maps"
	"reflect"
	"slices"
)

func Clone(r Registry) Registry {
	r.Servers = slices.Clone(r.Servers)
	r.Tools = slices.Clone(r.Tools)
	for i := range r.Servers {
		r.Servers[i] = CloneServer(r.Servers[i])
	}
	for i := range r.Tools {
		r.Tools[i] = CloneTool(r.Tools[i])
	}
	return r
}

func CloneServer(s Server) Server {
	s.Headers = maps.Clone(s.Headers)
	s.Env = maps.Clone(s.Env)
	s.Args = slices.Clone(s.Args)
	s.RedactFields = slices.Clone(s.RedactFields)
	return s
}

func CloneTool(t Tool) Tool {
	t.Tags = slices.Clone(t.Tags)
	t.InputSchema = cloneMap(t.InputSchema)
	t.OutputSchema = cloneMap(t.OutputSchema)
	t.Example = cloneMap(t.Example)
	if t.Defaults != nil {
		defaults := *t.Defaults
		t.Defaults = &defaults
	}
	if t.HTTP != nil {
		h := *t.HTTP
		h.Parameters = slices.Clone(h.Parameters)
		h.Responses = maps.Clone(h.Responses)
		for k, v := range h.Responses {
			v.Schema = cloneMap(v.Schema)
			h.Responses[k] = v
		}
		t.HTTP = &h
	}
	return t
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	return cloneValue(reflect.ValueOf(m)).Interface().(map[string]any)
}
func cloneValue(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(cloneValue(v.Elem()))
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		it := v.MapRange()
		for it.Next() {
			out.SetMapIndex(it.Key(), cloneValue(it.Value()))
		}
		return out
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(cloneValue(v.Index(i)))
		}
		return out
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type().Elem())
		out.Elem().Set(cloneValue(v.Elem()))
		return out.Convert(v.Type())
	case reflect.Array:
		out := reflect.New(v.Type()).Elem()
		for i := 0; i < v.Len(); i++ {
			out.Index(i).Set(cloneValue(v.Index(i)))
		}
		return out
	case reflect.Struct:
		out := reflect.New(v.Type()).Elem()
		out.Set(v)
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				out.Field(i).Set(cloneValue(v.Field(i)))
			}
		}
		return out
	default:
		return v
	}
}
