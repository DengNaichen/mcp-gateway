//go:build ignore

// This checker guards the agent-facing MCP contracts at their Go declaration
// and call sites, without loading or type-checking the API package.
package main

import (
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

const (
	mcpPackage     = "github.com/modelcontextprotocol/go-sdk/mcp"
	mcputilPackage = "gatewaylab/internal/mcputil"
)

func main() {
	dir := flag.String("dir", "internal/api", "directory containing MCP source files")
	flag.Parse()
	if err := checkMCPBoundaries(*dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PASS: MCP agent boundary isolated (dedicated input/output views, strict decode, no control-plane leaks)")
}

func checkMCPBoundaries(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	files := token.NewFileSet()
	var sources []*ast.File
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !isMCPFile(name) {
			continue
		}
		// Keep parser object resolution to inspect locally declared decode targets.
		source, err := parser.ParseFile(files, filepath.Join(dir, name), nil, 0)
		if err != nil {
			return err
		}
		sources = append(sources, source)
	}
	if len(sources) == 0 {
		return fmt.Errorf("no MCP source files found in %s", dir)
	}
	checker := mcpBoundaryChecker{
		files:     files,
		callbacks: make(map[*ast.FuncLit]bool),
		handlers:  make(map[string]bool),
	}
	for _, source := range sources {
		checker.findHandlers(source)
	}
	for _, source := range sources {
		checker.checkFile(source)
	}
	if len(checker.violations) != 0 {
		return fmt.Errorf("%s", strings.Join(checker.violations, "\n"))
	}
	return nil
}

func isMCPFile(name string) bool {
	return name == "mcp.go" || (strings.HasPrefix(name, "mcp_") && strings.HasSuffix(name, ".go") &&
		!strings.HasSuffix(name, "_test.go") && name != "mcp_tracking.go")
}

type mcpBoundaryChecker struct {
	files      *token.FileSet
	callbacks  map[*ast.FuncLit]bool
	handlers   map[string]bool
	violations []string
}

func (c *mcpBoundaryChecker) report(n ast.Node, reason string) {
	pos := c.files.Position(n.Pos())
	c.violations = append(c.violations, fmt.Sprintf("%s:%d: %s", pos.Filename, pos.Line, reason))
}

func (c *mcpBoundaryChecker) findHandlers(source *ast.File) {
	ast.Inspect(source, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || exprName(call.Fun) != "AddTool" || len(call.Args) < 2 {
			return true
		}
		// Both s.AddTool and the SDK's generic mcp.AddTool take the handler last.
		switch handler := ast.Unparen(call.Args[len(call.Args)-1]).(type) {
		case *ast.FuncLit:
			c.callbacks[handler] = true
		case *ast.Ident:
			if literal, ok := ast.Unparen(variableInitializer(handler)).(*ast.FuncLit); ok {
				c.callbacks[literal] = true
			} else {
				c.handlers[handler.Name] = true
			}
		case *ast.SelectorExpr:
			c.handlers[handler.Sel.Name] = true
		}
		return true
	})
}

func (c *mcpBoundaryChecker) inHandler(stack []ast.Node) bool {
	for _, ancestor := range stack {
		switch fn := ancestor.(type) {
		case *ast.FuncDecl:
			name := fn.Name.Name
			if name != "decodeMCPArgs" && (strings.HasPrefix(name, "call") || c.handlers[name]) {
				return true
			}
		case *ast.FuncLit:
			if c.callbacks[fn] {
				return true
			}
		}
	}
	return false
}

func (c *mcpBoundaryChecker) checkFile(source *ast.File) {
	imports := make(map[string]string)
	for _, spec := range source.Imports {
		importPath, _ := strconv.Unquote(spec.Path.Value)
		name := path.Base(importPath)
		if spec.Name != nil {
			name = spec.Name.Name
		}
		imports[name] = importPath
	}
	ast.PreorderStack(source, nil, func(n ast.Node, stack []ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			c.checkCall(n, stack, imports)
		case *ast.CompositeLit:
			if fromPackage(n.Type, imports) == mcpPackage && exprName(n.Type) == "CallToolResult" {
				c.checkStructuredContent(n, imports)
			}
		case *ast.TypeSpec:
			c.checkContract(n)
		}
		return true
	})
}

func (c *mcpBoundaryChecker) checkCall(call *ast.CallExpr, stack []ast.Node, imports map[string]string) {
	name := exprName(call.Fun)
	pkg := fromPackage(call.Fun, imports)
	switch {
	case strings.HasPrefix(name, "wire") || name == "discoveryPresentation":
		c.report(call, name+" is an HTTP presentation helper and cannot be called from MCP")
	case pkg == mcputilPackage && name == "Result":
		if len(call.Args) != 1 || !isMCPResultView(call.Args[0]) {
			c.report(call, "mcputil.Result requires an mcp*Presentation call or mcp* composite literal")
		}
	case name == "decodeMCPArgs" && c.inHandler(stack):
		if len(call.Args) != 2 || !isMCPInputType(call.Args[1]) {
			c.report(call, "decodeMCPArgs requires a dedicated mcp*Input target")
		}
	case pkg == "encoding/json" && (name == "Unmarshal" || name == "NewDecoder") && c.inHandler(stack):
		c.report(call, fmt.Sprintf("use decodeMCPArgs instead of json.%s in MCP tool handlers", name))
	case name == "metaToolSchema" && len(call.Args) > 0:
		c.checkSchema(call.Args[0])
	case pkg == mcpPackage && name == "NewServer" && len(call.Args) > 0:
		c.checkServerName(call.Args[0], imports)
	}
}

func isMCPResultView(arg ast.Expr) bool {
	switch arg := stripAddress(arg).(type) {
	case *ast.CallExpr:
		name, ok := baseExpr(arg.Fun).(*ast.Ident)
		return ok && strings.HasPrefix(name.Name, "mcp") && strings.HasSuffix(name.Name, "Presentation")
	case *ast.CompositeLit:
		name, ok := baseExpr(arg.Type).(*ast.Ident)
		return ok && strings.HasPrefix(name.Name, "mcp")
	}
	return false
}

func (c *mcpBoundaryChecker) checkStructuredContent(result *ast.CompositeLit, imports map[string]string) {
	for _, elem := range result.Elts {
		kv, ok := elem.(*ast.KeyValueExpr)
		if !ok || exprName(kv.Key) != "StructuredContent" {
			continue
		}
		// Wire helper calls are checked in checkCall. The toolError payload map
		// is allowed here, as are other values without a direct domain type.
		value := stripAddress(kv.Value)
		switch fromPackage(stripPointer(valueType(value)), imports) {
		case "gatewaylab/internal/apitypes", "gatewaylab/internal/gateway", "gatewaylab/internal/registry":
			c.report(kv.Value, "StructuredContent must use an MCP output view instead of a domain or HTTP wire value")
		}
	}
}

func (c *mcpBoundaryChecker) checkContract(spec *ast.TypeSpec) {
	contract, ok := ast.Unparen(spec.Type).(*ast.StructType)
	name := spec.Name.Name
	if !ok || !strings.HasPrefix(name, "mcp") {
		return
	}
	input := strings.HasSuffix(name, "Input")
	for _, field := range contract.Fields.List {
		if !input && len(field.Names) == 0 {
			if sel, ok := baseExpr(stripPointer(field.Type)).(*ast.SelectorExpr); ok {
				c.report(field, fmt.Sprintf("%s embeds external type %s.%s", name, exprName(sel.X), sel.Sel.Name))
			}
		}
		tag, _ := stringLiteral(field.Tag)
		key, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
		switch {
		case input && bannedInputKey(key):
			c.report(field, fmt.Sprintf("%s uses banned input JSON field %q", name, key))
		case !input && bannedOutputKey(key):
			c.report(field, fmt.Sprintf("%s uses banned output JSON field %q", name, key))
		}
	}
}

func bannedInputKey(key string) bool {
	switch key {
	case "actor", "include_demo", "sim_scope", "_gw_ctx":
		return true
	}
	return strings.HasPrefix(key, "_gw_ctx_")
}

func bannedOutputKey(key string) bool {
	switch key {
	case "prompt_tokens", "output_tokens", "duration_ms", "scope", "actors", "enabled", "adapter", "revision", "http", "output_schema", "protocol", "eligible", "model":
		return true
	}
	return false
}

func (c *mcpBoundaryChecker) checkSchema(arg ast.Expr) {
	properties, ok := ast.Unparen(arg).(*ast.CompositeLit)
	if !ok || !isMapLiteral(properties) {
		return
	}
	for _, elem := range properties.Elts {
		kv, ok := elem.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name, _ := stringLiteral(kv.Key)
		if bannedInputKey(name) {
			c.report(kv.Key, fmt.Sprintf("metaToolSchema uses banned input property %q", name))
		}
		property, ok := ast.Unparen(kv.Value).(*ast.CompositeLit)
		if ok && isMapLiteral(property) && !hasDescription(property) {
			c.report(kv.Key, fmt.Sprintf("metaToolSchema property %q requires a non-empty string literal description", name))
		}
	}
}

func isMapLiteral(lit *ast.CompositeLit) bool {
	_, isMap := ast.Unparen(lit.Type).(*ast.MapType)
	return isMap || lit.Type == nil // Nested map literals may elide their type.
}

func hasDescription(property *ast.CompositeLit) bool {
	for _, elem := range property.Elts {
		kv, ok := elem.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, _ := stringLiteral(kv.Key); key == "description" {
			value, ok := stringLiteral(kv.Value)
			return ok && strings.TrimSpace(value) != ""
		}
	}
	return false
}

func (c *mcpBoundaryChecker) checkServerName(arg ast.Expr, imports map[string]string) {
	impl, ok := stripAddress(arg).(*ast.CompositeLit)
	if !ok || fromPackage(impl.Type, imports) != mcpPackage || exprName(impl.Type) != "Implementation" {
		return
	}
	for _, elem := range impl.Elts {
		if kv, ok := elem.(*ast.KeyValueExpr); ok && exprName(kv.Key) == "Name" {
			if name, _ := stringLiteral(kv.Value); name == "gateway-lab" {
				c.report(kv.Value, `mcp.NewServer must not hardcode the implementation name "gateway-lab"`)
			}
		}
	}
}

func isMCPInputType(arg ast.Expr) bool {
	name, ok := baseExpr(stripPointer(valueType(stripAddress(arg)))).(*ast.Ident)
	return ok && strings.HasPrefix(name.Name, "mcp") && strings.HasSuffix(name.Name, "Input")
}

// valueType follows direct local declarations and explicit constructors. It
// does not infer results from function signatures or follow assignments.
func valueType(expr ast.Expr) ast.Expr {
	id, ok := expr.(*ast.Ident)
	if !ok || id.Obj == nil {
		return writtenType(expr)
	}
	switch decl := id.Obj.Decl.(type) {
	case *ast.Field:
		return decl.Type
	case *ast.ValueSpec:
		if decl.Type != nil {
			return decl.Type
		}
	}
	return writtenType(variableInitializer(id))
}

func variableInitializer(id *ast.Ident) ast.Expr {
	if id.Obj == nil {
		return nil
	}
	switch decl := id.Obj.Decl.(type) {
	case *ast.ValueSpec:
		for i, name := range decl.Names {
			if name.Obj == id.Obj && len(decl.Values) == len(decl.Names) {
				return decl.Values[i]
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range decl.Lhs {
			if name, ok := lhs.(*ast.Ident); ok && name.Obj == id.Obj && len(decl.Rhs) == len(decl.Lhs) {
				return decl.Rhs[i]
			}
		}
	}
	return nil
}

func writtenType(expr ast.Expr) ast.Expr {
	switch expr := stripAddress(expr).(type) {
	case *ast.CompositeLit:
		return expr.Type
	case *ast.CallExpr:
		if id, ok := ast.Unparen(expr.Fun).(*ast.Ident); ok && id.Name == "new" && id.Obj == nil && len(expr.Args) == 1 {
			return expr.Args[0]
		}
		return expr.Fun
	case *ast.SelectorExpr:
		return expr
	}
	return nil
}

func baseExpr(expr ast.Expr) ast.Expr {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		return ast.Unparen(expr.X)
	case *ast.IndexListExpr:
		return ast.Unparen(expr.X)
	default:
		return expr
	}
}

func exprName(expr ast.Expr) string {
	switch expr := baseExpr(expr).(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.SelectorExpr:
		return expr.Sel.Name
	}
	return ""
}

func fromPackage(expr ast.Expr, imports map[string]string) string {
	if selector, ok := baseExpr(expr).(*ast.SelectorExpr); ok {
		if id, ok := ast.Unparen(selector.X).(*ast.Ident); ok && id.Obj == nil {
			return imports[id.Name]
		}
	}
	return ""
}

func stripPointer(expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	for {
		ptr, ok := expr.(*ast.StarExpr)
		if !ok {
			return expr
		}
		expr = ast.Unparen(ptr.X)
	}
}

func stripAddress(expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	if unary, ok := expr.(*ast.UnaryExpr); ok && unary.Op == token.AND {
		return ast.Unparen(unary.X)
	}
	return expr
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || lit == nil || lit.Kind != token.STRING {
		return "", false
	}
	value, err := strconv.Unquote(lit.Value)
	return value, err == nil
}
