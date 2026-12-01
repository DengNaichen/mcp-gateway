package openapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"gatewaylab/internal/registry"
)

// DocumentEndpoint resolves the first OpenAPI server against the spec URL.
// A pasted or local document needs an absolute server or an explicit base URL.
func DocumentEndpoint(data []byte, source string) (string, error) {
	var doc struct {
		Servers []struct {
			URL       string
			Variables map[string]struct{ Default string }
		}
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", invalid("cannot read OpenAPI servers. Supply an explicit base URL")
	}
	endpoint := "/"
	if len(doc.Servers) > 0 {
		first := doc.Servers[0]
		endpoint = first.URL
		for key, v := range first.Variables {
			endpoint = strings.ReplaceAll(endpoint, "{"+key+"}", v.Default)
		}
	}
	if endpoint == "" || strings.ContainsAny(endpoint, "{}") {
		return "", invalid("unresolved OpenAPI server URL. Supply an explicit base URL")
	}
	ref, err := url.Parse(endpoint)
	if err != nil {
		return "", invalid("invalid OpenAPI server URL. Supply an explicit base URL")
	}
	if !ref.IsAbs() {
		base, err := url.Parse(source)
		if err != nil || !base.IsAbs() {
			return "", invalid("relative OpenAPI server URL requires an explicit base URL")
		}
		ref = base.ResolveReference(ref)
	}
	return ref.String(), nil
}

// ImportOpenAPI supports JSON and YAML OpenAPI 3.0/3.1. External references and
// unsupported wire formats are errors, never silently guessed or dropped.
func ImportOpenAPI(serverID string, data []byte, operationIDs []string) ([]Tool, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse openapi: %w", err)
	}
	// YAML numbers/maps must have JSON semantics before generating JSON Schema.
	encoded, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("normalize openapi: %w", err)
	}
	if err := json.Unmarshal(encoded, &doc); err != nil {
		return nil, fmt.Errorf("decode openapi document: %w", err)
	}
	version, _ := doc["openapi"].(string)
	if !strings.HasPrefix(version, "3.0.") && !strings.HasPrefix(version, "3.1.") {
		return nil, invalid("支持 OpenAPI 3.0 / 3.1 文档")
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		return nil, invalid("OpenAPI 缺少 paths")
	}
	importer := openAPIImporter{doc: doc, version: version}
	names := slices.Sorted(maps.Keys(paths))
	tools := []Tool{}
	seen := map[string]bool{}
	selected := map[string]bool{}
	for _, path := range names {
		item, err := importer.object(paths[path])
		if err != nil {
			return nil, fmt.Errorf("path %s: %w", path, err)
		}
		if !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "?#") {
			return nil, invalid("OpenAPI 路径必须是相对路径且不能包含 query/fragment")
		}
		for _, method := range []string{"get", "head", "post", "put", "patch", "delete", "options", "trace"} {
			raw, exists := item[method]
			if !exists {
				continue
			}
			op, err := importer.object(raw)
			if err != nil {
				return nil, err
			}
			operationID, _ := op["operationId"].(string)
			if operationID == "" {
				operationID = method + "_" + strings.Trim(nonID.ReplaceAllString(path, "_"), "_")
			}
			if len(operationIDs) > 0 && !slices.Contains(operationIDs, operationID) {
				continue
			}
			selected[operationID] = true
			id := serverID + "." + operationID
			if !registry.ValidID(id) || seen[id] {
				return nil, invalid("OpenAPI operationId 重复或不能作为稳定工具 ID：" + operationID)
			}
			seen[id] = true
			if method == "trace" {
				return nil, invalid("TRACE 不支持暴露为工具：" + operationID)
			}
			t, err := importer.operation(operationSpec{
				ServerID: serverID,
				ID:       id,
				Name:     operationID,
				Method:   strings.ToUpper(method),
				Path:     path,
				Item:     item,
				Op:       op,
			})
			if err != nil {
				return nil, fmt.Errorf("operation %s: %w", operationID, err)
			}
			tools = append(tools, t)
		}
	}
	for _, id := range operationIDs {
		if !selected[id] {
			return nil, invalid("未找到所选 operationId：" + id)
		}
	}
	if len(tools) > 200 {
		return nil, invalid("OpenAPI 超过 200 个操作，请选择需要的 operationId")
	}
	return tools, nil
}

var nonID = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

type openAPIImporter struct {
	doc     map[string]any
	version string
}

func (p openAPIImporter) object(v any) (map[string]any, error) {
	seen := map[string]bool{}
	for depth := 0; depth < 64; depth++ {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, invalid("OpenAPI 引用目标必须是对象")
		}
		ref, _ := obj["$ref"].(string)
		if ref == "" {
			return obj, nil
		}
		if !strings.HasPrefix(ref, "#/") || seen[ref] {
			return nil, invalid("不支持外部或循环结构引用：" + ref)
		}
		seen[ref] = true
		var current any = p.doc
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			key := strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			m, ok := current.(map[string]any)
			if !ok {
				return nil, invalid("无法解析引用：" + ref)
			}
			current, ok = m[key]
			if !ok {
				return nil, invalid("无法解析引用：" + ref)
			}
		}
		v = current
	}
	return nil, invalid("OpenAPI 引用层数过深")
}
func (p openAPIImporter) schema(raw any) (map[string]any, error) {
	schema, ok := raw.(map[string]any)
	if !ok {
		return nil, invalid("需要对象形式的 JSON Schema")
	}
	defs := map[string]any{}
	converted, err := p.convertSchema(schema, defs, 0)
	if err != nil {
		return nil, err
	}
	out := converted.(map[string]any)
	if len(defs) > 0 {
		out["$defs"] = defs
	}
	if _, err := registry.CompileSchema(out); err != nil {
		return nil, err
	}
	return out, nil
}
func (p openAPIImporter) convertSchema(v any, defs map[string]any, depth int) (any, error) {
	if depth > 80 {
		return nil, invalid("schema 嵌套过深")
	}
	value, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	out := map[string]any{}
	for key, x := range value {
		if key == "$ref" {
			targetRef, err := p.convertSchemaRef(x, defs, depth)
			if err != nil {
				return nil, err
			}
			out[key] = targetRef
			continue
		}
		if key == "nullable" || key == "discriminator" || key == "xml" || key == "example" {
			continue
		}
		if key == "exclusiveMinimum" || key == "exclusiveMaximum" {
			if applyExclusiveBound(key, x, value, out) {
				continue
			}
		}
		// Only descend through schema-valued keywords. Enum/default/example values
		// may themselves contain a literal "$ref" and must remain ordinary data.
		switch key {
		case "properties", "patternProperties", "$defs", "definitions", "dependentSchemas":
			mapped, err := p.convertSchemaMap(x, key, defs, depth)
			if err != nil {
				return nil, err
			}
			out[key] = mapped
		case "items", "additionalProperties", "contains", "not", "if", "then", "else", "propertyNames", "unevaluatedProperties":
			next, err := p.convertSchema(x, defs, depth+1)
			if err != nil {
				return nil, err
			}
			out[key] = next
		case "allOf", "anyOf", "oneOf", "prefixItems":
			mapped, err := p.convertSchemaArray(x, key, defs, depth)
			if err != nil {
				return nil, err
			}
			out[key] = mapped
		default:
			out[key] = x
		}
	}
	if nullable, _ := value["nullable"].(bool); nullable {
		out = map[string]any{"anyOf": []any{out, map[string]any{"type": "null"}}}
	}
	return out, nil
}

func (p openAPIImporter) convertSchemaRef(raw any, defs map[string]any, depth int) (string, error) {
	ref, ok := raw.(string)
	if !ok || !strings.HasPrefix(ref, "#/components/schemas/") {
		return "", invalid("schema 只支持本地 components/schemas 引用")
	}
	encodedName := strings.TrimPrefix(ref, "#/components/schemas/")
	name := decodePointer(encodedName)
	if strings.Contains(encodedName, "/") {
		return "", invalid("不支持 schema 子路径引用")
	}
	if _, exists := defs[name]; !exists {
		defs[name] = map[string]any{} // Reserve recursive definitions before descent.
		target, err := p.object(map[string]any{"$ref": ref})
		if err != nil {
			return "", err
		}
		converted, err := p.convertSchema(target, defs, depth+1)
		if err != nil {
			return "", err
		}
		defs[name] = converted
	}
	return "#/$defs/" + encodePointer(name), nil
}

func applyExclusiveBound(key string, raw any, value, out map[string]any) bool {
	flag, ok := raw.(bool)
	if !ok {
		return false
	}
	bound := strings.TrimPrefix(key, "exclusive")
	bound = strings.ToLower(bound[:1]) + bound[1:]
	if flag {
		if number, ok := value[bound].(float64); ok {
			out[key] = number
		}
	}
	return true
}

func (p openAPIImporter) convertSchemaMap(raw any, keyword string, defs map[string]any, depth int) (map[string]any, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, invalid("schema map 无效：" + keyword)
	}
	mapped := make(map[string]any, len(m))
	for name, item := range m {
		next, err := p.convertSchema(item, defs, depth+1)
		if err != nil {
			return nil, err
		}
		mapped[name] = next
	}
	return mapped, nil
}

func (p openAPIImporter) convertSchemaArray(raw any, keyword string, defs map[string]any, depth int) ([]any, error) {
	arr, ok := raw.([]any)
	if !ok {
		return nil, invalid("schema array 无效：" + keyword)
	}
	mapped := make([]any, 0, len(arr))
	for _, item := range arr {
		next, err := p.convertSchema(item, defs, depth+1)
		if err != nil {
			return nil, err
		}
		mapped = append(mapped, next)
	}
	return mapped, nil
}

type operationSpec struct {
	ServerID string
	ID       string
	Name     string
	Method   string
	Path     string
	Item     map[string]any
	Op       map[string]any
}

func (p openAPIImporter) operation(spec operationSpec) (Tool, error) {
	t, err := initOperationTool(spec)
	if err != nil {
		return t, err
	}
	params, err := p.collectOperationParameters(spec.Item, spec.Op)
	if err != nil {
		return t, err
	}
	properties, requiredGroups, err := p.applyOperationParameters(&t, spec.Path, params)
	if err != nil {
		return t, err
	}
	requiredGroups, err = p.applyRequestBody(&t, spec.Op, properties, requiredGroups)
	if err != nil {
		return t, err
	}
	t.InputSchema = objectSchema(properties, requiredGroups...)
	// Nested schema documents need their own $id so their local $defs references
	// resolve at the group property rather than at the combined argument root.
	rebaseDefinitions(t.InputSchema)
	if err := p.applyOperationResponses(&t, spec.Op); err != nil {
		return t, err
	}
	if _, err := registry.CompileSchema(t.InputSchema); err != nil {
		return t, err
	}
	return t, nil
}

func initOperationTool(spec operationSpec) (Tool, error) {
	t := Tool{
		ID:       spec.ID,
		ServerID: spec.ServerID,
		Name:     spec.Name,
		Method:   spec.Method,
		Path:     spec.Path,
		Actors:   []string{"developer"},
		Tags:     []string{},
		ReadOnly: spec.Method == "GET" || spec.Method == "HEAD" || spec.Method == "OPTIONS",
		HTTP:     &HTTPMapping{Parameters: []HTTPParameter{}, Responses: map[string]HTTPResponse{}},
	}
	summary, _ := spec.Op["summary"].(string)
	description, _ := spec.Op["description"].(string)
	t.Description = strings.TrimSpace(summary + "\n" + description)
	if t.Description == "" {
		t.Description = spec.Method + " " + spec.Path
	}
	if tags, ok := spec.Op["tags"].([]any); ok {
		for _, tag := range tags {
			if s, ok := tag.(string); ok {
				t.Tags = append(t.Tags, s)
			}
		}
	}
	if callbacks, ok := spec.Op["callbacks"].(map[string]any); ok && len(callbacks) > 0 {
		return t, invalid("callbacks 需要自定义适配器")
	}
	return t, nil
}

func (p openAPIImporter) collectOperationParameters(item, op map[string]any) (map[string]map[string]any, error) {
	params := map[string]map[string]any{}
	for _, owner := range []map[string]any{item, op} {
		if owner["parameters"] == nil {
			continue
		}
		list, ok := owner["parameters"].([]any)
		if !ok {
			return nil, invalid("parameters 必须是数组")
		}
		for _, raw := range list {
			param, err := p.object(raw)
			if err != nil {
				return nil, err
			}
			in, _ := param["in"].(string)
			name, _ := param["name"].(string)
			params[in+":"+name] = param
		}
	}
	return params, nil
}

func (p openAPIImporter) applyOperationParameters(t *Tool, path string, params map[string]map[string]any) (map[string]any, []string, error) {
	groups := map[string]map[string]any{}
	var requiredGroups []string
	for _, key := range slices.Sorted(maps.Keys(params)) {
		param := params[key]
		httpParam, schema, required, err := p.parseOperationParameter(param)
		if err != nil {
			return nil, nil, err
		}
		group := registry.ArgumentGroup(httpParam.In)
		if groups[group] == nil {
			groups[group] = objectSchema(map[string]any{})
		}
		groups[group]["properties"].(map[string]any)[httpParam.Name] = schema
		if required {
			groups[group]["required"] = append(groups[group]["required"].([]string), httpParam.Name)
			if !slices.Contains(requiredGroups, group) {
				requiredGroups = append(requiredGroups, group)
			}
		}
		t.HTTP.Parameters = append(t.HTTP.Parameters, httpParam)
	}
	if err := validatePathParameters(path, params, t.HTTP.Parameters); err != nil {
		return nil, nil, err
	}
	properties := make(map[string]any, len(groups))
	for key, group := range groups {
		properties[key] = group
	}
	return properties, requiredGroups, nil
}

func (p openAPIImporter) parseOperationParameter(param map[string]any) (HTTPParameter, map[string]any, bool, error) {
	in, _ := param["in"].(string)
	name, _ := param["name"].(string)
	if name == "" || !slices.Contains([]string{"path", "query", "header", "cookie"}, in) {
		return HTTPParameter{}, nil, false, invalid("参数位置或名称无效")
	}
	if in == "header" && isForbiddenHeader(name) {
		return HTTPParameter{}, nil, false, invalid("认证和协议请求头请通过服务配置设置：" + name)
	}
	if param["content"] != nil || param["allowReserved"] == true {
		return HTTPParameter{}, nil, false, invalid("parameter content / allowReserved 需要自定义适配器")
	}
	schema, err := p.schema(param["schema"])
	if err != nil {
		return HTTPParameter{}, nil, false, err
	}
	if desc, ok := param["description"].(string); ok {
		schema["description"] = desc
	}
	style, explode := resolveParameterStyle(in, param)
	if !registry.SupportedParameterStyle(in, style, explode) {
		return HTTPParameter{}, nil, false, invalid("不支持的参数序列化：" + in + "/" + style)
	}
	required, _ := param["required"].(bool)
	if in == "path" && !required {
		return HTTPParameter{}, nil, false, invalid("path 参数必须 required")
	}
	return HTTPParameter{Name: name, In: in, Style: style, Explode: explode}, schema, required, nil
}

func resolveParameterStyle(in string, param map[string]any) (string, bool) {
	style, _ := param["style"].(string)
	if style == "" {
		style = "form"
		if in == "path" || in == "header" {
			style = "simple"
		}
	}
	explode := style == "form"
	if b, ok := param["explode"].(bool); ok {
		explode = b
	}
	return style, explode
}

func validatePathParameters(path string, params map[string]map[string]any, httpParams []HTTPParameter) error {
	for _, match := range registry.PathVariable.FindAllStringSubmatch(path, -1) {
		if _, ok := params["path:"+match[1]]; !ok {
			return invalid("路径模板缺少参数定义：" + match[1])
		}
	}
	for _, param := range httpParams {
		if param.In == "path" && !strings.Contains(path, "{"+param.Name+"}") {
			return invalid("多余的 path 参数：" + param.Name)
		}
	}
	return nil
}

func (p openAPIImporter) applyRequestBody(t *Tool, op, properties map[string]any, requiredGroups []string) ([]string, error) {
	raw := op["requestBody"]
	if raw == nil {
		return requiredGroups, nil
	}
	body, err := p.object(raw)
	if err != nil {
		return nil, err
	}
	content, ok := body["content"].(map[string]any)
	if !ok {
		return nil, invalid("requestBody 缺少 content")
	}
	media, ok := content["application/json"].(map[string]any)
	if !ok {
		return nil, invalid("目前支持 application/json 请求体；其他格式请使用适配器")
	}
	schema, err := p.schema(media["schema"])
	if err != nil {
		return nil, err
	}
	properties["body"] = schema
	t.HTTP.Body = true
	if required, _ := body["required"].(bool); required {
		requiredGroups = append(requiredGroups, "body")
	}
	return requiredGroups, nil
}

func (p openAPIImporter) applyOperationResponses(t *Tool, op map[string]any) error {
	responses, ok := op["responses"].(map[string]any)
	if !ok {
		return invalid("operation 缺少 responses")
	}
	for _, status := range slices.Sorted(maps.Keys(responses)) {
		if !strings.HasPrefix(status, "2") && status != "default" {
			continue
		}
		response, err := p.object(responses[status])
		if err != nil {
			return err
		}
		content, _ := response["content"].(map[string]any)
		if len(content) == 0 {
			t.HTTP.Responses[status] = HTTPResponse{MediaType: "empty"}
			continue
		}
		mediaType, media, ok := selectResponseMedia(content)
		if !ok {
			return invalid("响应只支持 application/json 或 text/plain")
		}
		var schema map[string]any
		if raw, exists := media["schema"]; exists {
			schema, err = p.schema(raw)
			if err != nil {
				return err
			}
		}
		t.HTTP.Responses[status] = HTTPResponse{MediaType: mediaType, Schema: schema}
		if t.OutputSchema == nil && strings.HasPrefix(status, "2") {
			if mediaType == "text/plain" {
				t.OutputSchema = objectSchema(map[string]any{"text": map[string]any{"type": "string"}}, "text")
			} else {
				t.OutputSchema = schema
			}
		}
	}
	return nil
}

func selectResponseMedia(content map[string]any) (string, map[string]any, bool) {
	for _, mediaType := range []string{"application/json", "text/plain"} {
		if media, ok := content[mediaType].(map[string]any); ok {
			return mediaType, media, true
		}
	}
	return "", nil, false
}

// Hoist each independently resolved schema's definitions to unique root names.
func rebaseDefinitions(root map[string]any) {
	merged := map[string]any{}
	counter := 0
	var visit func(any, map[string]string)
	visit = func(v any, names map[string]string) {
		switch value := v.(type) {
		case map[string]any:
			local := names
			if defs, ok := value["$defs"].(map[string]any); ok {
				local = map[string]string{}
				for key, val := range names {
					local[key] = val
				}
				counter++
				prefix := fmt.Sprintf("s%d_", counter)
				for _, key := range slices.Sorted(maps.Keys(defs)) {
					local[key] = prefix + key
				}
				delete(value, "$defs")
				for _, key := range slices.Sorted(maps.Keys(defs)) {
					visit(defs[key], local)
					merged[local[key]] = defs[key]
				}
			}
			if ref, ok := value["$ref"].(string); ok && strings.HasPrefix(ref, "#/$defs/") {
				name := decodePointer(strings.TrimPrefix(ref, "#/$defs/"))
				if mapped, ok := local[name]; ok {
					value["$ref"] = "#/$defs/" + encodePointer(mapped)
				}
			}
			for _, key := range slices.Sorted(maps.Keys(value)) {
				switch key {
				case "properties", "patternProperties", "definitions", "dependentSchemas":
					if fields, ok := value[key].(map[string]any); ok {
						for _, name := range slices.Sorted(maps.Keys(fields)) {
							visit(fields[name], local)
						}
					}
				case "items", "additionalProperties", "contains", "not", "if", "then", "else", "propertyNames", "unevaluatedProperties", "allOf", "anyOf", "oneOf", "prefixItems":
					visit(value[key], local)
				}
			}
		case []any:
			for _, child := range value {
				visit(child, names)
			}
		}
	}
	visit(root, nil)
	if len(merged) > 0 {
		root["$defs"] = merged
	}
}

func decodePointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~1", "/"), "~0", "~")
}
func encodePointer(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

type Tool = registry.Tool
type HTTPMapping = registry.HTTPMapping
type HTTPParameter = registry.HTTPParameter
type HTTPResponse = registry.HTTPResponse

var ErrInvalid = errors.New("invalid OpenAPI")

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrInvalid }
func invalid(message string) error       { return &ValidationError{Message: message} }

func objectSchema(properties map[string]any, required ...string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

// Mirrors internal/upstream/http_mapping.go; openapi and upstream are sibling
// packages under registry and cannot cross-import.
var forbiddenHeaders = []string{
	"authorization",
	"proxy-authorization",
	"host",
	"cookie",
	"connection",
	"content-length",
	"content-type",
}

func isForbiddenHeader(name string) bool {
	return slices.Contains(forbiddenHeaders, strings.ToLower(name))
}
