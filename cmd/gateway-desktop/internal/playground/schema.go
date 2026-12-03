package playground

func exampleFromSchema(schema map[string]any) map[string]any {
	out := map[string]any{}
	if schema == nil {
		return out
	}
	props, _ := schema["properties"].(map[string]any)
	var reqKeys []string
	switch raw := schema["required"].(type) {
	case []string:
		reqKeys = raw
	case []any:
		for _, item := range raw {
			if s, ok := item.(string); ok {
				reqKeys = append(reqKeys, s)
			}
		}
	}
	for _, key := range reqKeys {
		p, _ := props[key].(map[string]any)
		if p == nil {
			out[key] = ""
			continue
		}
		if def, ok := p["default"]; ok && def != nil {
			out[key] = def
			continue
		}
		if ex, ok := p["examples"].([]any); ok && len(ex) > 0 {
			out[key] = ex[0]
			continue
		}
		if en, ok := p["enum"].([]any); ok && len(en) > 0 {
			out[key] = en[0]
			continue
		}
		switch p["type"] {
		case "integer", "number":
			if minVal, ok := p["minimum"]; ok && minVal != nil {
				out[key] = minVal
			} else {
				out[key] = 1
			}
		case "boolean":
			out[key] = false
		case "object":
			out[key] = map[string]any{}
		case "array":
			out[key] = []any{}
		default:
			out[key] = ""
		}
	}
	return out
}
