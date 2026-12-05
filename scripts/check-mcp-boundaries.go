//go:build ignore

// This checker enforces the MCP agent-facing boundary using Go's type checker
// (go/types) rather than naming conventions or hardcoded field blacklists.
//
// Known limitations (kept intentionally simple; runtime tests guard these):
//   - Values laundered through `any` / interface{} (e.g. map[string]any) are not
//     tracked past the interface boundary.
//   - metaToolSchema property checks inspect inline composite literals only.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

const (
	mcpPackage     = "github.com/modelcontextprotocol/go-sdk/mcp"
	mcputilPackage = "github.com/DengNaichen/mcp-gateway/internal/mcputil"
	apitypesPkg    = "github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

var forbiddenBoundaryPackages = map[string]bool{
	"github.com/DengNaichen/mcp-gateway/core":          true,
	"github.com/DengNaichen/mcp-gateway/core/approval": true,
	apitypesPkg: true,
	"github.com/DengNaichen/mcp-gateway/internal/gateway": true,
	"github.com/DengNaichen/mcp-gateway/core/registry":    true,
}

func main() {
	dir := flag.String("dir", "core/mcpserver", "package directory containing MCP source files")
	flag.Parse()
	if err := checkMCPBoundaries(*dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("PASS: MCP agent boundary isolated (no domain/wire passthrough, strict decode, reserved hook fields protected)")
}

type listPackage struct {
	Dir        string   `json:"Dir"`
	ImportPath string   `json:"ImportPath"`
	Export     string   `json:"Export"`
	GoFiles    []string `json:"GoFiles"`
}

func checkMCPBoundaries(dir string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	cmd := exec.Command("go", "list", "-export", "-deps", "-json", ".")
	cmd.Dir = absDir
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && len(exitErr.Stderr) > 0 {
			return fmt.Errorf("go list %s: %w\n%s", dir, err, exitErr.Stderr)
		}
		return fmt.Errorf("go list %s: %w", dir, err)
	}

	exports := make(map[string]string)
	var target *listPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var pkg listPackage
		if err := dec.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			return fmt.Errorf("decode go list output: %w", err)
		}
		if pkg.Export != "" {
			exports[pkg.ImportPath] = pkg.Export
		}
		if filepath.Clean(pkg.Dir) == filepath.Clean(absDir) {
			copyPkg := pkg
			target = &copyPkg
		}
	}
	if target == nil {
		return fmt.Errorf("could not resolve Go package in %s", dir)
	}

	fset := token.NewFileSet()
	var allFiles []*ast.File
	var allNames []string
	var mcpFiles []*ast.File
	for _, name := range target.GoFiles {
		path := filepath.Join(target.Dir, name)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		allFiles = append(allFiles, file)
		allNames = append(allNames, name)
		if isMCPFile(name) {
			mcpFiles = append(mcpFiles, file)
		}
	}
	if len(mcpFiles) == 0 {
		return fmt.Errorf("no MCP source files found in %s", dir)
	}

	info := &types.Info{
		Types:      make(map[ast.Expr]types.TypeAndValue),
		Defs:       make(map[*ast.Ident]types.Object),
		Uses:       make(map[*ast.Ident]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
	}
	cfg := types.Config{
		Importer: importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
			exportFile, ok := exports[path]
			if !ok {
				return nil, fmt.Errorf("no export data for %s", path)
			}
			return os.Open(exportFile)
		}),
	}
	pkg, err := cfg.Check(target.ImportPath, fset, allFiles, info)
	if err != nil {
		return fmt.Errorf("type-check %s: %w", dir, err)
	}

	c := &boundaryChecker{fset: fset, pkg: pkg, info: info}
	for i, file := range allFiles {
		name := allNames[i]
		if !isMCPFile(name) && name != "demo.go" {
			// Ensure new MCP tools cannot bypass checks by living outside mcp.go / mcp_*.go.
			// demo.go is explicitly exempted as a synthetic upstream fixture server.
			c.checkNonMCPFile(file)
		}
	}
	for _, file := range mcpFiles {
		c.checkMCPFile(file)
	}
	if len(c.violations) > 0 {
		return fmt.Errorf("%s", strings.Join(c.violations, "\n"))
	}
	return nil
}

// isMCPFile selects agent-facing MCP tool and presentation files.
// mcp_tracking.go is HTTP JSON-RPC middleware (uses raw json.Unmarshal on transport envelopes).
func isMCPFile(name string) bool {
	return name == "mcp.go" || (strings.HasPrefix(name, "mcp_") && strings.HasSuffix(name, ".go") &&
		!strings.HasSuffix(name, "_test.go") && name != "mcp_tracking.go")
}

type boundaryChecker struct {
	fset       *token.FileSet
	pkg        *types.Package
	info       *types.Info
	violations []string
}

func (c *boundaryChecker) report(n ast.Node, msg string) {
	pos := c.fset.Position(n.Pos())
	c.violations = append(c.violations, fmt.Sprintf("%s:%d: %s", pos.Filename, pos.Line, msg))
}

func (c *boundaryChecker) checkNonMCPFile(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn := c.calledFunc(call.Fun)
		if fn != nil && fn.Name() == "AddTool" && fn.Pkg() != nil && fn.Pkg().Path() == mcpPackage {
			c.report(call, "MCP tools must be registered in mcp.go or mcp_*.go so boundary checks apply")
		}
		return true
	})
}

func (c *boundaryChecker) checkMCPFile(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			// decodeMCPArgs is the sole sanctioned wrapper around json.NewDecoder.
			if n.Name.Name == "decodeMCPArgs" {
				return false
			}
		case *ast.CallExpr:
			c.checkCall(n)
		case *ast.CompositeLit:
			c.checkCallToolResult(n)
		case *ast.TypeSpec:
			c.checkStructType(n)
		}
		return true
	})
}

func (c *boundaryChecker) checkCall(call *ast.CallExpr) {
	fn := c.calledFunc(call.Fun)
	if fn == nil {
		return
	}
	pkgPath := ""
	if fn.Pkg() != nil {
		pkgPath = fn.Pkg().Path()
	}

	switch {
	case pkgPath == mcpPackage && fn.Name() == "AddTool":
		// Package-level generic mcp.AddTool[In, Out] decodes and serializes via the
		// SDK directly, bypassing ensureMCPCallScope and decodeMCPArgs strict decoding.
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() == nil {
			c.report(call, "use (*mcp.Server).AddTool with decodeMCPArgs instead of generic mcp.AddTool")
		}

	case pkgPath == c.pkg.Path() && fn.Name() == "discoveryPresentation":
		c.report(call, "discoveryPresentation is an HTTP control-plane helper and must not be called from MCP")

	case pkgPath == c.pkg.Path() && returnsPackage(fn, apitypesPkg):
		c.report(call, fmt.Sprintf("%s returns HTTP control-plane apitypes and must not be called from MCP", fn.Name()))

	case pkgPath == mcputilPackage && fn.Name() == "Result" && len(call.Args) == 1:
		if bad := forbiddenTypeName(c.info.TypeOf(call.Args[0]), nil); bad != "" {
			c.report(call.Args[0], fmt.Sprintf("mcputil.Result must not pass domain or HTTP wire type %s directly", bad))
		}

	case pkgPath == c.pkg.Path() && fn.Name() == "decodeMCPArgs" && len(call.Args) == 2:
		if bad := forbiddenTypeName(c.info.TypeOf(call.Args[1]), nil); bad != "" {
			c.report(call.Args[1], fmt.Sprintf("decodeMCPArgs must not decode into domain or HTTP wire type %s", bad))
		}

	case pkgPath == "encoding/json" && (fn.Name() == "Unmarshal" || fn.Name() == "NewDecoder"):
		c.report(call, fmt.Sprintf("use decodeMCPArgs instead of json.%s in MCP files", fn.Name()))

	case pkgPath == c.pkg.Path() && fn.Name() == "metaToolSchema" && len(call.Args) > 0:
		c.checkSchema(call.Args[0])
	}
}

func returnsPackage(fn *types.Func, pkgPath string) bool {
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	results := sig.Results()
	for i := 0; i < results.Len(); i++ {
		if containsPackage(results.At(i).Type(), pkgPath, nil) {
			return true
		}
	}
	return false
}

func containsPackage(t types.Type, pkgPath string, seen map[types.Type]bool) bool {
	if t == nil {
		return false
	}
	if seen == nil {
		seen = make(map[types.Type]bool)
	}
	if seen[t] {
		return false
	}
	seen[t] = true

	switch u := t.(type) {
	case *types.Alias:
		return containsPackage(types.Unalias(u), pkgPath, seen)
	case *types.Named:
		if obj := u.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == pkgPath {
			return true
		}
		return containsPackage(u.Underlying(), pkgPath, seen)
	case *types.Pointer:
		return containsPackage(u.Elem(), pkgPath, seen)
	case *types.Slice:
		return containsPackage(u.Elem(), pkgPath, seen)
	case *types.Array:
		return containsPackage(u.Elem(), pkgPath, seen)
	case *types.Map:
		return containsPackage(u.Key(), pkgPath, seen) || containsPackage(u.Elem(), pkgPath, seen)
	case *types.Struct:
		for field := range u.Fields() {
			if containsPackage(field.Type(), pkgPath, seen) {
				return true
			}
		}
	}
	return false
}

func (c *boundaryChecker) checkCallToolResult(lit *ast.CompositeLit) {
	named, ok := deref(c.info.TypeOf(lit)).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != mcpPackage || named.Obj().Name() != "CallToolResult" {
		return
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if id, ok := kv.Key.(*ast.Ident); !ok || id.Name != "StructuredContent" {
			continue
		}
		if bad := forbiddenTypeName(c.info.TypeOf(kv.Value), nil); bad != "" {
			c.report(kv.Value, fmt.Sprintf("StructuredContent must not pass domain or HTTP wire type %s directly", bad))
		}
	}
}

// checkStructType enforces that no struct declared in MCP files embeds a
// domain/wire type or exposes the reserved Hook provenance field.
func (c *boundaryChecker) checkStructType(spec *ast.TypeSpec) {
	st, ok := ast.Unparen(spec.Type).(*ast.StructType)
	if !ok || st.Fields == nil {
		return
	}
	for _, field := range st.Fields.List {
		if len(field.Names) == 0 {
			if bad := forbiddenTypeName(c.info.TypeOf(field.Type), nil); bad != "" {
				c.report(field, fmt.Sprintf("%s must not embed domain or HTTP wire type %s", spec.Name.Name, bad))
			}
		}
		if field.Tag != nil {
			if tag, ok := stringLiteral(field.Tag); ok {
				key, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
				if isReservedHookField(key) {
					c.report(field, fmt.Sprintf("%s must not declare reserved hook field %q", spec.Name.Name, key))
				}
			}
		}
	}
}

func (c *boundaryChecker) checkSchema(arg ast.Expr) {
	props, ok := ast.Unparen(arg).(*ast.CompositeLit)
	if !ok {
		return
	}
	for _, elt := range props.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		name, ok := c.constString(kv.Key)
		if !ok {
			continue
		}
		if isReservedHookField(name) {
			c.report(kv.Key, fmt.Sprintf("metaToolSchema must not declare reserved hook property %q", name))
		}
		propLit, ok := ast.Unparen(kv.Value).(*ast.CompositeLit)
		if ok && !c.hasNonEmptyDescription(propLit) {
			c.report(kv.Key, fmt.Sprintf("metaToolSchema property %q requires a non-empty description", name))
		}
	}
}

func (c *boundaryChecker) hasNonEmptyDescription(prop *ast.CompositeLit) bool {
	for _, elt := range prop.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		if key, ok := c.constString(kv.Key); ok && key == "description" {
			val, ok := c.constString(kv.Value)
			return ok && strings.TrimSpace(val) != ""
		}
	}
	return false
}

func (c *boundaryChecker) constString(expr ast.Expr) (string, bool) {
	if tv, ok := c.info.Types[expr]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
		return constant.StringVal(tv.Value), true
	}
	return stringLiteral(expr)
}

func (c *boundaryChecker) calledFunc(expr ast.Expr) *types.Func {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		fn, _ := c.info.Uses[e].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		if sel, ok := c.info.Selections[e]; ok {
			fn, _ := sel.Obj().(*types.Func)
			return fn
		}
		fn, _ := c.info.Uses[e.Sel].(*types.Func)
		return fn
	case *ast.IndexExpr:
		return c.calledFunc(e.X)
	case *ast.IndexListExpr:
		return c.calledFunc(e.X)
	}
	return nil
}

func isReservedHookField(name string) bool {
	return name == "_gw_ctx" || strings.HasPrefix(name, "_gw_ctx_")
}

func deref(t types.Type) types.Type {
	for {
		p, ok := t.(*types.Pointer)
		if !ok {
			return t
		}
		t = p.Elem()
	}
}

func forbiddenTypeName(t types.Type, seen map[types.Type]bool) string {
	if t == nil {
		return ""
	}
	if seen == nil {
		seen = make(map[types.Type]bool)
	}
	if seen[t] {
		return ""
	}
	seen[t] = true

	switch u := t.(type) {
	case *types.Alias:
		return forbiddenTypeName(types.Unalias(u), seen)
	case *types.Named:
		if obj := u.Obj(); obj != nil && obj.Pkg() != nil && forbiddenBoundaryPackages[obj.Pkg().Path()] {
			return obj.Pkg().Name() + "." + obj.Name()
		}
		return forbiddenTypeName(u.Underlying(), seen)
	case *types.Pointer:
		return forbiddenTypeName(u.Elem(), seen)
	case *types.Slice:
		return forbiddenTypeName(u.Elem(), seen)
	case *types.Array:
		return forbiddenTypeName(u.Elem(), seen)
	case *types.Map:
		if bad := forbiddenTypeName(u.Key(), seen); bad != "" {
			return bad
		}
		return forbiddenTypeName(u.Elem(), seen)
	case *types.Struct:
		for field := range u.Fields() {
			if bad := forbiddenTypeName(field.Type(), seen); bad != "" {
				return bad
			}
		}
	}
	return ""
}

func stringLiteral(expr ast.Expr) (string, bool) {
	lit, ok := ast.Unparen(expr).(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	val, err := strconv.Unquote(lit.Value)
	return val, err == nil
}
