package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	cAOT, err := stringCases("codegen.go", "builtinCall")
	if err != nil {
		fail(err)
	}
	directELF, err := stringCases("kir_machine_direct_values.go", "emitBuiltin")
	if err != nil {
		fail(err)
	}

	directELFExprKinds, err := kirLanguageKinds("kir_machine_direct.go", "emitExpr", "Kind", map[string]string{
		"int": "ExInt", "float": "ExFloat", "bool": "ExBool", "string": "ExString", "nil": "ExNil", "struct": "ExStruct",
		"field": "ExField", "array": "ExArray", "map": "ExMap", "set": "ExSet", "index": "ExIndex", "var": "ExVar",
		"unary": "ExUnary", "binary": "ExBinary", "call": "ExCall", "enum": "ExEnum", "propagate": "ExPropagate",
	})
	if err != nil {
		fail(err)
	}
	directELFStmtKinds, err := kirLanguageKinds("kir_machine_direct.go", "emitStmt", "Kind", map[string]string{
		"let": "StLet", "const": "StConst", "assign": "StAssign", "expr": "StExpr", "if": "StIf",
		"while": "StWhile", "for": "StFor", "match": "StMatch", "unsafe": "StUnsafe", "break": "StBreak", "continue": "StContinue", "return": "StReturn",
	})
	if err != nil {
		fail(err)
	}
	directPatternKinds, err := kirLanguageKinds("machine_match.go", "nativeMatchBindingType", "Kind", map[string]string{
		"wildcard": "PatWildcard", "nil": "PatNil", "bool": "PatBool", "int": "PatInt", "string": "PatString", "option": "PatOption", "result": "PatResult",
	})
	if err != nil {
		fail(err)
	}
	directELFUnaryOperators, err := kirOperatorCases("kir_machine_direct.go", "emitExpr", "unary")
	if err != nil {
		fail(err)
	}
	directELFBinaryOperators, err := kirBinaryOperatorCases("kir_machine_direct.go", "emitBinary")
	if err != nil {
		fail(err)
	}
	directELFPrimitiveTypes, err := stringSwitchCases("kir_machine_types.go", "directKIRTypeSupported", "encoded")
	if err != nil {
		fail(err)
	}
	directELFContainerTypes, err := stringSwitchCases("kir_machine_types.go", "directKIRTypeSupported", "name")
	if err != nil {
		fail(err)
	}
	directELFTypes := []string{"TyStruct", "TyEnum"}
	for _, name := range append(directELFPrimitiveTypes, directELFContainerTypes...) {
		if kind := languageTypeForSourceName(name); kind != "" {
			directELFTypes = append(directELFTypes, kind)
		}
	}
	sort.Strings(directELFTypes)
	directELFTypes = unique(directELFTypes)
	directPETargets, err := stringSwitchCases("kir_machine_pe.go", "validateKIRDirectPEExpr", "CallTarget")
	if err != nil {
		fail(err)
	}
	directPE := make([]string, 0, len(directPETargets))
	for _, target := range directPETargets {
		if strings.HasPrefix(target, "builtin:") {
			directPE = append(directPE, strings.TrimPrefix(target, "builtin:"))
		}
	}
	directPEExprKinds, err := kirLanguageKinds("kir_machine_pe.go", "validateKIRDirectPEExpr", "Kind", map[string]string{
		"int": "ExInt", "float": "ExFloat", "bool": "ExBool", "string": "ExString", "var": "ExVar",
		"nil": "ExNil", "unary": "ExUnary", "binary": "ExBinary", "call": "ExCall", "array": "ExArray", "map": "ExMap", "set": "ExSet", "index": "ExIndex", "enum": "ExEnum", "struct": "ExStruct", "field": "ExField", "propagate": "ExPropagate",
	})
	if err != nil {
		fail(err)
	}
	directPEStaticExprKinds, err := kirLanguageKinds("kir_machine_static_arena.go", "directStaticMIRValue", "Kind", map[string]string{
		"int": "ExInt", "float": "ExFloat", "bool": "ExBool", "string": "ExString", "var": "ExVar", "nil": "ExNil", "binary": "ExBinary", "call": "ExCall",
	})
	if err != nil {
		fail(err)
	}
	directPEExprKinds = append(directPEExprKinds, directPEStaticExprKinds...)
	sort.Strings(directPEExprKinds)
	directPEExprKinds = unique(directPEExprKinds)
	directPEStmtKinds, err := kirLanguageKinds("kir_machine_pe.go", "validateKIRDirectPEStatements", "Kind", map[string]string{
		"let": "StLet", "const": "StConst", "assign": "StAssign", "expr": "StExpr",
		"if": "StIf", "while": "StWhile", "for": "StFor", "match": "StMatch", "unsafe": "StUnsafe", "break": "StBreak", "continue": "StContinue", "return": "StReturn",
	})
	if err != nil {
		fail(err)
	}
	directPEUnaryOperators, err := kirOperatorCases("kir_machine_pe.go", "validateKIRDirectPEExpr", "unary")
	if err != nil {
		fail(err)
	}
	directPEBinaryOperators, err := kirOperatorCases("kir_machine_pe.go", "validateKIRDirectPEExpr", "binary")
	if err != nil {
		fail(err)
	}
	directPETypeNames, err := stringSwitchCases("machine_pe.go", "directPETypeName", "name")
	if err != nil {
		fail(err)
	}
	directPEArrayTypes, err := stringSwitchCases("machine_pe.go", "directPEArrayElementType", "name")
	if err != nil {
		fail(err)
	}
	directPETypeNames = append(directPETypeNames, directPEArrayTypes...)
	directPEOptionTypes, err := stringSwitchCases("machine_pe.go", "directPEOptionElementType", "kind")
	if err != nil {
		fail(err)
	}
	directPETypeNames = append(directPETypeNames, directPEOptionTypes...)
	directPEResultTypes, err := stringSwitchCases("machine_pe.go", "directPEResultElementTypes", "kind")
	if err != nil {
		fail(err)
	}
	directPETypeNames = append(directPETypeNames, directPEResultTypes...)
	directPEMapTypes, err := stringSwitchCases("machine_pe.go", "directPEMapTypes", "kind")
	if err != nil {
		fail(err)
	}
	directPETypeNames = append(directPETypeNames, directPEMapTypes...)
	directPESetTypes, err := stringSwitchCases("machine_pe.go", "directPESetElementType", "kind")
	if err != nil {
		fail(err)
	}
	directPETypeNames = append(directPETypeNames, directPESetTypes...)
	directPETypes := []string{"TyFloat", "TyNil", "TyEnum", "TyStruct"}
	for _, name := range directPETypeNames {
		if kind := languageTypeForSourceName(name); kind != "" {
			directPETypes = append(directPETypes, kind)
		}
	}
	sort.Strings(directPETypes)
	directPETypes = unique(directPETypes)
	interpreter, err := stringCases("runtime.go", "evalBuiltin")
	if err != nil {
		fail(err)
	}
	selfHosted, err := selfHostedBuiltinNames("../../selfhost/source_kir_compiler.kry", "builtin.go")
	if err != nil {
		fail(err)
	}
	languageTypes, err := typeIdentifiers("types.go", "TypeKind", "Ty")
	if err != nil {
		fail(err)
	}
	languageTypes = filterNames(languageTypes, map[string]bool{"TyError": true, "TyUnknown": true})
	languageExprKinds, err := typeIdentifiers("ast.go", "ExprKind", "Ex")
	if err != nil {
		fail(err)
	}
	languageStmtKinds, err := typeIdentifiers("ast.go", "StmtKind", "St")
	if err != nil {
		fail(err)
	}
	languagePatternKinds, err := typeIdentifiers("ast.go", "PatternKind", "Pat")
	if err != nil {
		fail(err)
	}
	languageUnaryOperators, err := grammarOperatorCases("parser.go", "unary", "match")
	if err != nil {
		fail(err)
	}
	languageBinaryOperators, err := identifierCases("parser.go", "precedence", "k", "@OP")
	if err != nil {
		fail(err)
	}
	selfHostedKinds, err := selfHostedKindInventories("../../selfhost/source_kir_compiler.kry")
	if err != nil {
		fail(err)
	}
	caseInventories := []struct {
		name, file, function, selector, prefix string
	}{
		{"generatedCAOTExprKinds", "codegen.go", "expr", "Kind", "Ex"},
		{"generatedCAOTStmtKinds", "codegen.go", "stmt", "Kind", "St"},
		{"generatedCAOTPatternKinds", "codegen.go", "patternCond", "Kind", "Pat"},
		{"generatedCAOTUnaryOperators", "codegen.go", "unary", "Op", "@OP"},
		{"generatedCAOTBinaryOperators", "codegen.go", "binary", "Op", "@OP"},
		{"generatedInterpreterExprKinds", "runtime.go", "evalExpr", "Kind", "Ex"},
		{"generatedInterpreterStmtKinds", "runtime.go", "execStmt", "Kind", "St"},
		{"generatedInterpreterPatternKinds", "runtime.go", "matchPattern", "Kind", "Pat"},
		{"generatedInterpreterUnaryOperators", "runtime.go", "evalExpr", "Op", "@OP"},
		{"generatedInterpreterBinaryOperators", "runtime.go", "evalBinary", "Op", "@OP"},
	}
	generatedCases := make(map[string][]string, len(caseInventories))
	for _, inventory := range caseInventories {
		values, err := identifierCases(inventory.file, inventory.function, inventory.selector, inventory.prefix)
		if err != nil {
			fail(err)
		}
		generatedCases[inventory.name] = values
	}
	var out bytes.Buffer
	fmt.Fprintln(&out, "// Code generated by go generate; DO NOT EDIT.")
	fmt.Fprintln(&out, "package kry")
	fmt.Fprintln(&out, "var generatedCAOTBuiltinCases = map[string]struct{}{")
	writeCases(&out, cAOT)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedDirectELFBuiltinCases = map[string]struct{}{")
	writeCases(&out, directELF)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedDirectPEBuiltinCases = map[string]struct{}{")
	writeCases(&out, directPE)
	fmt.Fprintln(&out, "}")
	for _, inventory := range []struct {
		name   string
		values []string
	}{
		{"generatedDirectELFExprKinds", directELFExprKinds},
		{"generatedDirectELFStmtKinds", directELFStmtKinds},
		{"generatedDirectELFPatternKinds", append(append([]string{}, directPatternKinds...), "PatEnum")},
		{"generatedDirectELFUnaryOperators", directELFUnaryOperators},
		{"generatedDirectELFBinaryOperators", directELFBinaryOperators},
		{"generatedDirectELFTypes", directELFTypes},
		{"generatedDirectPEExprKinds", directPEExprKinds},
		{"generatedDirectPEStmtKinds", directPEStmtKinds},
		{"generatedDirectPEPatternKinds", append(append([]string{}, directPatternKinds...), "PatEnum")},
		{"generatedDirectPEUnaryOperators", directPEUnaryOperators},
		{"generatedDirectPEBinaryOperators", directPEBinaryOperators},
		{"generatedDirectPETypes", directPETypes},
	} {
		fmt.Fprintf(&out, "var %s = map[string]struct{}{\n", inventory.name)
		writeCases(&out, inventory.values)
		fmt.Fprintln(&out, "}")
	}
	fmt.Fprintln(&out, "var generatedInterpreterBuiltinCases = map[string]struct{}{")
	writeCases(&out, interpreter)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedSelfHostedBuiltinNames = map[string]struct{}{")
	writeCases(&out, selfHosted)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguageTypeKinds = map[string]struct{}{")
	writeCases(&out, languageTypes)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguageExprKinds = map[string]struct{}{")
	writeCases(&out, languageExprKinds)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguageStmtKinds = map[string]struct{}{")
	writeCases(&out, languageStmtKinds)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguagePatternKinds = map[string]struct{}{")
	writeCases(&out, languagePatternKinds)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguageUnaryOperators = map[string]struct{}{")
	writeCases(&out, languageUnaryOperators)
	fmt.Fprintln(&out, "}")
	fmt.Fprintln(&out, "var generatedLanguageBinaryOperators = map[string]struct{}{")
	writeCases(&out, languageBinaryOperators)
	fmt.Fprintln(&out, "}")
	for _, inventory := range caseInventories {
		fmt.Fprintf(&out, "var %s = map[string]struct{}{\n", inventory.name)
		writeCases(&out, generatedCases[inventory.name])
		fmt.Fprintln(&out, "}")
	}
	selfHostedKindNames := make([]string, 0, len(selfHostedKinds))
	for name := range selfHostedKinds {
		selfHostedKindNames = append(selfHostedKindNames, name)
	}
	sort.Strings(selfHostedKindNames)
	for _, name := range selfHostedKindNames {
		fmt.Fprintf(&out, "var %s = map[string]struct{}{\n", name)
		writeCases(&out, selfHostedKinds[name])
		fmt.Fprintln(&out, "}")
	}
	source, err := format.Source(out.Bytes())
	if err != nil {
		fail(err)
	}
	if err := os.WriteFile("native_features_gen.go", source, 0o644); err != nil {
		fail(err)
	}
}

func identifierCases(filename, functionName, selector, prefix string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var function *ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == functionName {
			function = fn
			break
		}
	}
	if function == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, filename)
	}
	seen := map[string]bool{}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		sw, ok := node.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		matches := false
		switch tag := sw.Tag.(type) {
		case *ast.SelectorExpr:
			matches = tag.Sel.Name == selector
		case *ast.Ident:
			matches = tag.Name == selector
		case *ast.CallExpr:
			// The C AOT backend consumes KIR, whose string kind tags are
			// converted back to the language enums before dispatch. Inventory
			// those same dispatch cases instead of silently generating empty
			// maps after the AST-to-KIR lowering.
			callee, ok := tag.Fun.(*ast.Ident)
			if ok && len(tag.Args) == 1 {
				arg, argOK := tag.Args[0].(*ast.SelectorExpr)
				matches = argOK && arg.Sel.Name == selector &&
					(callee.Name == "kirExprKind" || callee.Name == "kirStmtKind" || callee.Name == "kirPatternKind")
			}
		}
		if !matches {
			return true
		}
		for _, raw := range sw.Body.List {
			clause := raw.(*ast.CaseClause)
			for _, expr := range clause.List {
				if ident, ok := expr.(*ast.Ident); ok && matchesPrefix(ident.Name, prefix) {
					seen[ident.Name] = true
				}
			}
		}
		return true
	})
	if selector == "Op" {
		ast.Inspect(function.Body, func(node ast.Node) bool {
			binary, ok := node.(*ast.BinaryExpr)
			if !ok || (binary.Op != token.EQL && binary.Op != token.NEQ) {
				return true
			}
			for _, pair := range [][2]ast.Expr{{binary.X, binary.Y}, {binary.Y, binary.X}} {
				tag, ok := pair[0].(*ast.SelectorExpr)
				ident, identOK := pair[1].(*ast.Ident)
				if ok && identOK && tag.Sel.Name == selector && matchesPrefix(ident.Name, prefix) {
					seen[ident.Name] = true
				}
			}
			return true
		})
		// KIR stores operators as source strings rather than TokenKind
		// constants. Keep the generated backend inventory in the public
		// TokenKind vocabulary used by the other backend inventories.
		var operatorErr error
		ast.Inspect(function.Body, func(node ast.Node) bool {
			sw, ok := node.(*ast.SwitchStmt)
			if !ok {
				return true
			}
			tag, ok := sw.Tag.(*ast.SelectorExpr)
			if !ok || tag.Sel.Name != "Operator" {
				return true
			}
			for _, raw := range sw.Body.List {
				clause := raw.(*ast.CaseClause)
				for _, expr := range clause.List {
					literal, ok := expr.(*ast.BasicLit)
					if !ok || literal.Kind != token.STRING {
						continue
					}
					operator, err := strconv.Unquote(literal.Value)
					if err != nil {
						operatorErr = err
						return false
					}
					kind := operatorKind(operator)
					if kind == "" {
						operatorErr = fmt.Errorf("unknown KIR operator %q in %s.%s", operator, filename, functionName)
						return false
					}
					seen[kind] = true
				}
			}
			return true
		})
		if operatorErr != nil {
			return nil, operatorErr
		}
	}
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func matchesPrefix(value, prefix string) bool {
	if prefix == "@OP" {
		return strings.ToUpper(value) == value
	}
	return strings.HasPrefix(value, prefix)
}

func typeIdentifiers(filename, typeName, prefix string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var values []string
	for _, decl := range f.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		active := false
		for _, raw := range gen.Specs {
			spec, ok := raw.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if typ, ok := spec.Type.(*ast.Ident); ok {
				active = typ.Name == typeName
			} else if spec.Type != nil {
				active = false
			}
			if !active {
				continue
			}
			for _, name := range spec.Names {
				if strings.HasPrefix(name.Name, prefix) {
					values = append(values, name.Name)
				}
			}
		}
	}
	sort.Strings(values)
	return values, nil
}

func grammarOperatorCases(filename, functionName, method string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var function *ast.FuncDecl
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == functionName {
			function = fn
			break
		}
	}
	if function == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, filename)
	}
	seen := map[string]bool{}
	if len(function.Body.List) == 0 {
		return nil, fmt.Errorf("function %s has no grammar condition in %s", functionName, filename)
	}
	first, ok := function.Body.List[0].(*ast.IfStmt)
	if !ok {
		return nil, fmt.Errorf("function %s does not begin with a grammar condition in %s", functionName, filename)
	}
	ast.Inspect(first.Cond, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != method {
			return true
		}
		if receiver, ok := selector.X.(*ast.Ident); !ok || receiver.Name != "p" {
			return true
		}
		if ident, ok := call.Args[0].(*ast.Ident); ok && matchesPrefix(ident.Name, "@OP") {
			seen[ident.Name] = true
		}
		return true
	})
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func filterNames(values []string, excluded map[string]bool) []string {
	filtered := make([]string, 0, len(values))
	for _, value := range values {
		if !excluded[value] {
			filtered = append(filtered, value)
		}
	}
	return filtered
}

func selfHostedKindInventories(filename string) (map[string][]string, error) {
	source, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	text := string(source)
	exprKindNames := map[string]string{
		"array": "ExArray", "binary": "ExBinary", "bool": "ExBool", "call": "ExCall",
		"enum": "ExEnum", "field": "ExField", "float": "ExFloat", "index": "ExIndex",
		"int": "ExInt", "uint": "ExInt", "map": "ExMap", "nil": "ExNil", "propagate": "ExPropagate",
		"set": "ExSet", "string": "ExString", "struct": "ExStruct", "unary": "ExUnary", "var": "ExVar",
	}
	stmtKindNames := map[string]string{
		"assign": "StAssign", "break": "StBreak", "const": "StConst", "continue": "StContinue",
		"defer": "StDefer", "expr": "StExpr", "for": "StFor", "if": "StIf", "let": "StLet",
		"match": "StMatch", "return": "StReturn", "unsafe": "StUnsafe", "while": "StWhile",
	}
	// The source frontend constructs schema-shaped rows directly. JSON spelling
	// belongs only to the portable serializer and cannot describe parser support.
	kindPattern := regexp.MustCompile(`KIRTypedExpression\s*\{\s*kind:\s*"([a-z_]+)"`)
	statementPattern := regexp.MustCompile(`KIRTypedStatement\s*\{\s*kind:\s*"([a-z_]+)"`)
	operatorPattern := regexp.MustCompile(`current_token\(parsed\.parser\)\.text == "([!%&()*+\-./<=>^|]+)"`)
	unaryPattern := regexp.MustCompile(`token\.text != "([!~+\-])"`)
	exprs := map[string]bool{}
	for _, match := range kindPattern.FindAllStringSubmatch(text, -1) {
		if name := exprKindNames[match[1]]; name != "" {
			exprs[name] = true
		}
	}
	statements := map[string]bool{}
	for _, match := range statementPattern.FindAllStringSubmatch(text, -1) {
		if name := stmtKindNames[match[1]]; name != "" {
			statements[name] = true
		}
	}
	if strings.Contains(text, "KIRTypedStatement{ kind: keyword,") {
		if strings.Contains(text, `token.text == "let"`) {
			statements["StLet"] = true
		}
		if strings.Contains(text, `keyword == "const"`) {
			statements["StConst"] = true
		}
	}
	if strings.Contains(text, `token.text == "break"`) {
		statements["StBreak"] = true
	}
	if strings.Contains(text, `token.text == "continue"`) {
		statements["StContinue"] = true
	}
	unaryOperators := map[string]bool{}
	binaryOperators := map[string]bool{}
	for _, match := range operatorPattern.FindAllStringSubmatch(text, -1) {
		if name := operatorKind(match[1]); name != "" {
			// Only parser loops in binary-expression precedence functions use this
			// exact current_token(parsed.parser) form.
			binaryOperators[name] = true
		}
	}
	for _, match := range unaryPattern.FindAllStringSubmatch(text, -1) {
		if name := operatorKind(match[1]); name != "" {
			unaryOperators[name] = true
		}
	}
	// The Stage 3 parser recognizes only a deliberately small language slice.
	// Its source type predicates are the authoritative subset for these rows.
	types := map[string]bool{}
	if exprs["ExNil"] {
		types["TyNil"] = true
	}
	typeSourceStart := strings.Index(text, "fn source_is_scalar_type(")
	typeSourceEnd := strings.Index(text[typeSourceStart+1:], "\nfn ")
	if typeSourceStart >= 0 && typeSourceEnd >= 0 {
		typeSource := text[typeSourceStart : typeSourceStart+1+typeSourceEnd]
		for _, match := range regexp.MustCompile(`type_name == "([A-Za-z0-9]+)"`).FindAllStringSubmatch(typeSource, -1) {
			if name := languageTypeForSourceName(match[1]); name != "" {
				types[name] = true
			}
		}
		for _, match := range regexp.MustCompile(`starts_with\(type_name, "([A-Za-z0-9]+\[?)"\)`).FindAllStringSubmatch(typeSource, -1) {
			if name := languageTypeForSourceName(strings.TrimSuffix(match[1], "[")); name != "" {
				types[name] = true
			}
		}
	}
	if strings.Contains(text, "map_contains_key(parser.structs, type_name)") {
		types["TyStruct"] = true
	}
	return map[string][]string{
		"generatedSelfHostedExprKinds":       sortedSet(exprs),
		"generatedSelfHostedStmtKinds":       sortedSet(statements),
		"generatedSelfHostedUnaryOperators":  sortedSet(unaryOperators),
		"generatedSelfHostedBinaryOperators": sortedSet(binaryOperators),
		"generatedSelfHostedTypes":           sortedSet(types),
	}, nil
}

func operatorKind(value string) string {
	return map[string]string{
		"!": "BANG", "%": "PERCENT", "&": "BITAND", "&&": "AND", "*": "STAR", "+": "PLUS",
		"-": "MINUS", "/": "SLASH", "<": "LESS", "<=": "LEQ", "==": "EQEQ", ">": "GREATER",
		">=": "GEQ", "!=": "NEQ", "^": "BITXOR", "|": "PIPE", "||": "OR", "<<": "SHL", ">>": "SHR", "~": "BITNOT",
	}[value]
}

func languageTypeForSourceName(name string) string {
	if strings.HasPrefix(name, "UInt") {
		return "TyUInt"
	}
	return map[string]string{
		"Int": "TyInt", "UInt": "TyUInt", "Float": "TyFloat", "Bool": "TyBool", "String": "TyString", "Bytes": "TyBytes",
		"Array": "TyArray", "Array[Int]": "TyArray", "Option": "TyOption", "Result": "TyResult", "Map": "TyMap", "Set": "TySet", "Json": "TyJSON", "Nil": "TyNil",
	}[name]
}

func sortedSet(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func selfHostedBuiltinNames(sourcePath, registryPath string) ([]string, error) {
	registrySource, err := os.ReadFile(registryPath)
	if err != nil {
		return nil, err
	}
	registryPattern := regexp.MustCompile(`\{\s*"([a-z][a-z0-9_]*)"\s*,`)
	registered := map[string]bool{}
	for _, match := range registryPattern.FindAllSubmatch(registrySource, -1) {
		registered[string(match[1])] = true
	}
	source, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, err
	}
	namePattern := regexp.MustCompile(`(?:name|token\.text)\s*==\s*"([a-z][a-z0-9_]*)"`)
	seen := map[string]bool{}
	for _, match := range namePattern.FindAllSubmatch(source, -1) {
		name := string(match[1])
		if registered[name] {
			seen[name] = true
		}
	}
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func stringCases(filename, functionName string) ([]string, error) {
	return stringSwitchCases(filename, functionName, "Name")
}

func stringSwitchCases(filename, functionName, selector string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var function *ast.FuncDecl
	for _, declaration := range f.Decls {
		if candidate, ok := declaration.(*ast.FuncDecl); ok && candidate.Name.Name == functionName {
			function = candidate
			break
		}
	}
	if function == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, filename)
	}
	seen := map[string]bool{}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switchStmt, ok := node.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		matches := false
		switch tag := switchStmt.Tag.(type) {
		case *ast.SelectorExpr:
			matches = tag.Sel.Name == selector
		case *ast.Ident:
			matches = tag.Name == selector
		}
		if !matches {
			return true
		}
		for _, raw := range switchStmt.Body.List {
			clause := raw.(*ast.CaseClause)
			for _, expression := range clause.List {
				literal, ok := expression.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(literal.Value)
				if err == nil {
					seen[value] = true
				}
			}
		}
		return true
	})
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func kirLanguageKinds(filename, functionName, selector string, names map[string]string) ([]string, error) {
	values, err := stringSwitchCases(filename, functionName, selector)
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		name, ok := names[value]
		if !ok {
			return nil, fmt.Errorf("unmapped KIR %s kind %q in %s.%s", selector, value, filename, functionName)
		}
		if name != "" {
			result = append(result, name)
		}
	}
	return result, nil
}

func kirOperatorCases(filename, functionName, kind string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var function *ast.FuncDecl
	for _, declaration := range f.Decls {
		if candidate, ok := declaration.(*ast.FuncDecl); ok && candidate.Name.Name == functionName {
			function = candidate
			break
		}
	}
	if function == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, filename)
	}
	seen := map[string]bool{}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		outer, ok := node.(*ast.SwitchStmt)
		if !ok {
			return true
		}
		tag, ok := outer.Tag.(*ast.SelectorExpr)
		if !ok || tag.Sel.Name != "Kind" {
			return true
		}
		for _, raw := range outer.Body.List {
			clause := raw.(*ast.CaseClause)
			matches := false
			for _, expression := range clause.List {
				literal, ok := expression.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(literal.Value)
				matches = matches || err == nil && value == kind
			}
			if !matches {
				continue
			}
			ast.Inspect(clause, func(inner ast.Node) bool {
				switchStmt, ok := inner.(*ast.SwitchStmt)
				if !ok {
					return true
				}
				operatorTag, ok := switchStmt.Tag.(*ast.SelectorExpr)
				if !ok || operatorTag.Sel.Name != "Operator" {
					return true
				}
				for _, operatorRaw := range switchStmt.Body.List {
					operatorClause := operatorRaw.(*ast.CaseClause)
					for _, expression := range operatorClause.List {
						literal, ok := expression.(*ast.BasicLit)
						if !ok || literal.Kind != token.STRING {
							continue
						}
						value, err := strconv.Unquote(literal.Value)
						if err == nil {
							if name := operatorKind(value); name != "" {
								seen[name] = true
							}
						}
					}
				}
				return false
			})
		}
		return true
	})
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func kirBinaryOperatorCases(filename, functionName string) ([]string, error) {
	f, err := parser.ParseFile(token.NewFileSet(), filename, nil, parser.AllErrors)
	if err != nil {
		return nil, err
	}
	var function *ast.FuncDecl
	for _, declaration := range f.Decls {
		if candidate, ok := declaration.(*ast.FuncDecl); ok && candidate.Name.Name == functionName {
			function = candidate
			break
		}
	}
	if function == nil {
		return nil, fmt.Errorf("function %s not found in %s", functionName, filename)
	}
	seen := map[string]bool{}
	add := func(expression ast.Expr) {
		literal, ok := expression.(*ast.BasicLit)
		if !ok || literal.Kind != token.STRING {
			return
		}
		operator, err := strconv.Unquote(literal.Value)
		if err != nil {
			return
		}
		kind := operatorKind(operator)
		if kind == "" {
			return
		}
		seen[kind] = true
	}
	isOperator := func(expression ast.Expr) bool {
		switch value := expression.(type) {
		case *ast.Ident:
			return value.Name == "operator"
		case *ast.SelectorExpr:
			return value.Sel.Name == "Operator"
		default:
			return false
		}
	}
	ast.Inspect(function.Body, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.SwitchStmt:
			if !isOperator(value.Tag) {
				return true
			}
			for _, rawClause := range value.Body.List {
				for _, expression := range rawClause.(*ast.CaseClause).List {
					add(expression)
				}
			}
		case *ast.BinaryExpr:
			if (value.Op == token.EQL || value.Op == token.NEQ) && isOperator(value.X) {
				add(value.Y)
			} else if (value.Op == token.EQL || value.Op == token.NEQ) && isOperator(value.Y) {
				add(value.X)
			}
		case *ast.CompositeLit:
			mapping, ok := value.Type.(*ast.MapType)
			if !ok {
				return true
			}
			keyType, ok := mapping.Key.(*ast.Ident)
			if !ok || keyType.Name != "string" {
				return true
			}
			for _, rawElement := range value.Elts {
				if element, ok := rawElement.(*ast.KeyValueExpr); ok {
					add(element.Key)
				}
			}
		}
		return true
	})
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Strings(values)
	return values, nil
}

func unique(values []string) []string {
	result := values[:0]
	for index, value := range values {
		if index == 0 || value != values[index-1] {
			result = append(result, value)
		}
	}
	return result
}

func writeCases(out *bytes.Buffer, values []string) {
	for _, value := range values {
		fmt.Fprintf(out, "\t%q: {},\n", value)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "kry-capgen:", err)
	os.Exit(1)
}
