Warning: truncated output (original token count: 42666)
Total output lines: 4302

package kry

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

type kirPEBindingID struct {
	name   string
	source string
	line   int
	column int
}

type kirPEFunction struct {
	function     kirPEFunctionView
	target       string
	label        int
	minArgs      int
	defaultsFrom int
	slots        map[kirPEBindingID]machineSlot
	nextSlot     int32
}

type kirPEValidatedProgram struct {
	entry     MIRNodeRefList
	main      MIRRef
	functions []*kirPEFunction
	byTarget  map[string]*kirPEFunction
}

// PE lowering views copy only one validated arena row. Recursive edges stay
// explicit MIR references and collections are consumed through arena ranges.
type kirPEExpression struct {
	KIRExpr
	Left, Right, Operand, Base, Receiver, Callee MIRRef
	Lambda, Binding, Const                       MIRRef
	Args, Items, MapKeys, Values                 []MIRRef
}

type kirPEStatement struct {
	KIRStmt
	Binding, Init, Expr, Target, Value MIRRef
	Cond, Iter, Return, Scrutinee      MIRRef
	Then, Else, Body                   MIRNodeRefList
	Arms                               MIRNodeRefList
}

type kirPEFunctionView struct {
	KIRFunction
	Body     MIRNodeRefList
	Params   []MIRIndex
	Captures MIRNodeRefList
}

type kirPEParameter struct {
	KIRParam
	Default, Binding MIRRef
}

// lowerDirectPEKIR accepts only validated MIR. Both static and dynamic PE
// lowering read the arena's typed rows and checked references.
func lowerDirectPEKIR(mir *ValidatedMIR, limits Limits) ([]byte, error) {
	if mir == nil || mir.arena == nil {
		return nil, fmt.Errorf("direct PE backend requires validated MIR")
	}
	arena := mir.arena
	if err := arena.validateReferences(); err != nil {
		return nil, fmt.Errorf("invalid validated MIR arena: %w", err)
	}
	target := NativeTarget{OS: arena.Target.OS, Arch: arena.Target.Arch, GUI: arena.Target.GUI}
	if err := validateNativeOutputTarget("pe-direct", target); err != nil {
		return nil, err
	}
	if err := validateMIRFunctionValueSupport(mir, "pe-direct"); err != nil {
		return nil, err
	}
	if err := validateMIRNativeFeatureSupport(mir, "pe-direct", target); err != nil {
		return nil, err
	}
	output, staticErr := directStaticOutputMIR(arena, limits.MaxOutputBytes)
	if staticErr == nil {
		image, err := buildDirectStaticPE(output, arena.Target.GUI, limits)
		if err != nil {
			return nil, err
		}
		if limit := limits.MaxArtifactBytes; limit > 0 && len(image) > limit {
			return nil, fmt.Errorf("direct PE exceeds configured artifact limit")
		}
		return image, nil
	}
	validated, err := validateKIRDirectPE(arena)
	if err != nil {
		return nil, fmt.Errorf("direct PE dynamic subset: %w (static output path: %v)", err, staticErr)
	}
	machine := newDirectMachine()
	machine.windowsABI = true
	machine.fsReadLimit = max(0, min(int64(limits.MaxSourceBytes), int64(limits.MaxStringBytes), limits.MaxMemoryBytes))
	machine.outputLimit = limits.MaxOutputBytes
	machine.outputLimitSet = true
	for _, function := range validated.functions {
		function.label = machine.newLabel()
		machine.functionLabels[function.target] = function.label
	}
	if err := preparePEPolyHandlers(machine, arena, validated.functions); err != nil {
		return nil, err
	}
	entrySlots, entryNext, err := collectKIRPEBindings(arena, validated.entry, nil, "<entry>")
	if err != nil {
		return nil, fmt.Errorf("direct PE entry setup: %w", err)
	}
	entry := &kirPEFunction{target: "<entry>", slots: entrySlots, nextSlot: entryNext}
	if err := collectKIRPEFunctions(arena, validated.functions); err != nil {
		return nil, fmt.Errorf("direct PE function setup: %w", err)
	}
	lowerer := &kirPEMachine{machine: machine, arena: arena, program: validated, entry: entry, maxWallTimeMS: limits.MaxWallTimeMS, maxArrayElements: limits.MaxArrayElements, maxStringBytes: limits.MaxStringBytes}
	machine.outputLimitLabel = lowerer.runtimeFailureLabel("output limit exceeded")
	for _, function := range validated.functions {
		if err := lowerer.collectFunctionParameters(function); err != nil {
			return nil, fmt.Errorf("direct PE function setup: %w", err)
		}
	}
	if err := lowerer.emitEntry(); err != nil {
		return nil, err
	}
	if err := lowerer.emitFunctions(); err != nil {
		return nil, err
	}
	if err := machine.emitJump(machine.endLabel); err != nil {
		return nil, err
	}
	if machine.rfc3339NanoUsed {
		if err := machine.emitRFC3339NanoRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.polyDispatchUsed {
		if err := machine.emitPolyDispatchRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.sha256Used || machine.sha1Used || machine.md5Used || machine.sha512Used || machine.rfc3339NanoUsed || machine.stringAllocUsed {
		if err := machine.emitStringAllocRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsRemoveAllUsed {
		if err := machine.emitWindowsFSRemoveAllRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsReadDirUsed {
		if err := machine.emitWindowsFSReadDirRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsWriteBytesUsed || machine.fsCopyFileUsed {
		if err := machine.emitWindowsFSWriteRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsTempFileUsed {
		if err := machine.emitWindowsTempFileRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.randomBytesUsed {
		if err := machine.emitWindowsRandomBytesRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsAbsolutePathUsed || machine.fsTempDirUsed {
		if err := machine.emitWindowsFSPathRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsRemoveFileUsed || machine.fsMoveFileUsed {
		if err := machine.emitWindowsFSRemoveMoveRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsCreateDirUsed || machine.fsCreateDirAllUsed {
		if err := machine.emitWindowsFSMkdirRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsReadTextUsed {
		if err := machine.emitWindowsFSReadRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.processArgsUsed {
		if err := machine.emitWindowsProcessArgsRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.processRunUsed {
		if err := machine.emitWindowsProcessRunRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsStatUsed {
		if err := machine.emitWindowsFSStatRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.envGetUsed {
		if err := machine.emitWindowsEnvGetRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.fsJoinPathUsed {
		if err := machine.emitWindowsFSJoinPathRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.sha256Used {
		if err := machine.emitSHA256Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.sha512Used {
		if err := machine.emitSHA512Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.md5Used {
		if err := machine.emitMD5Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.sha1Used {
		if err := machine.emitSHA1Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.hmacSHA256Used {
		if err := machine.emitHMACSHA256Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.hkdfSHA256Used {
		if err := machine.emitHKDFSHA256Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.pbkdf2SHA256Used {
		if err := machine.emitPBKDF2SHA256Runtime(); err != nil {
			return nil, err
		}
	}
	if machine.aesGCMUsed {
		if err := machine.emitAESExpandKeyRuntime(); err != nil {
			return nil, err
		}
		if err := machine.emitAESEncryptBlockRuntime(); err != nil {
			return nil, err
		}
		if err := machine.emitAESGFMultiplyRuntime(); err != nil {
			return nil, err
		}
		if err := machine.emitAESGCMRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.boxRuntimeUsed {
		if err := machine.emitBoxAllocRuntime(); err != nil {
			return nil, err
		}
	}
	if machine.heapAllocUsed {
		if err := machine.emitELFHeapAllocRuntime(); err != nil {
			return nil, err
		}
	}
	if err := machine.bind(machine.endLabel); err != nil {
		return nil, err
	}
	if err := machine.emitExit(0); err != nil {
		return nil, err
	}
	if err := machine.bind(machine.trapLabel); err != nil {
		return nil, err
	}
	if err := machine.emitExit(1); err != nil {
		return nil, err
	}
	for _, failure := range lowerer.failures {
		if err := machine.bind(failure.label); err != nil {
			return nil, err
		}
		if err := machine.emitPEWriteStderr("kryndel: " + failure.message + "\n"); err != nil {
			return nil, err
		}
	}
	if err := machine.validateLabelReferences(); err != nil {
		return nil, err
	}
	image, err := buildDirectDynamicPE(machine.code, machine.data, machine.dataRefs, machine.peImportRefs, machine.peFunctions)
	if err != nil {
		return nil, err
	}
	if arena.Target.GUI {
		pePut16(image, peSubsystemOffset, peSubsystemGUI)
	}
	return image, nil
}

type kirPEMachine struct {
	machine          *directMachine
	arena            *KIRArena
	program          *kirPEValidatedProgram
	entry            *kirPEFunction
	current          *kirPEFunction
	scopes           []map[kirPEBindingID]machineSlot
	loops            []machineLoop
	inFunction       bool
	maxWallTimeMS    int64
	maxArrayElements int
	maxStringBytes   int
	failures         []kirPERuntimeFailure
}

type kirPERuntimeFailure struct {
	label   int
	message string
}

func emitPEWallClockStart(machine *directMachine, maxWallTimeMS int64) {
	if maxWallTimeMS > 0 {
		machine.emitPEImportedCall(peImportGetTickCount64)
		machine.code = append(machine.code, 0x49, 0x89, 0xc6)
	}
}

func emitPEWallClockCheck(machine *directMachine, maxWallTimeMS int64, failureLabel int) error {
	if maxWallTimeMS == 0 {
		return nil
	}
	if maxWallTimeMS < 0 {
		return machine.emitJump(failureLabel)
	}
	machine.emitPEImportedCall(peImportGetTickCount64)
	machine.code = append(machine.code, 0x4c, 0x29, 0xf0, 0x48, 0xb9)
	var limit [8]byte
	binary.LittleEndian.PutUint64(limit[:], uint64(maxWallTimeMS))
	machine.code = append(machine.code, limit[:]...)
	machine.code = append(machine.code, 0x48, 0x39, 0xc8)
	return machine.emitConditionalJump(0x83, failureLabel)
}

func (lowerer *kirPEMachine) emitWallClockCheck() error {
	if lowerer.maxWallTimeMS == 0 {
		return nil
	}
	return emitPEWallClockCheck(lowerer.machine, lowerer.maxWallTimeMS, lowerer.runtimeFailureLabel("wall-clock execution limit exceeded"))
}

func (lowerer *kirPEMachine) runtimeFailureLabel(message string) int {
	for _, failure := range lowerer.failures {
		if failure.message == message {
			return failure.label
		}
	}
	label := lowerer.machine.newLabel()
	lowerer.failures = append(lowerer.failures, kirPERuntimeFailure{label: label, message: message})
	return label
}

func kirPERefs(arena *KIRArena, list MIRNodeRefList) ([]MIRRef, error) {
	indexes, err := arena.indexList(arena.ExpressionRefs, list)
	if err != nil {
		return nil, err
	}
	refs := make([]MIRRef, len(indexes))
	for index, node := range indexes {
		refs[index] = MIRRef{Index: node, Present: true}
	}
	return refs, nil
}

func kirPEExpressionAt(arena *KIRArena, ref MIRRef) (*kirPEExpression, error) {
	if !ref.Present {
		return nil, nil
	}
	if uint64(ref.Index) >= uint64(len(arena.Expressions)) {
		return nil, fmt.Errorf("expression reference %d is out of bounds", ref.Index)
	}
	row := arena.Expressions[ref.Index]
	args, err := kirPERefs(arena, row.Args)
	if err != nil {
		return nil, err
	}
	items, err := kirPERefs(arena, row.Items)
	if err != nil {
		return nil, err
	}
	mapKeys, err := kirPERefs(arena, row.MapKeys)
	if err != nil {
		return nil, err
	}
	values, err := kirPERefs(arena, row.Values)
	if err != nil {
		return nil, err
	}
	return &kirPEExpression{
		KIRExpr: row.Value, Left: row.Left, Right: row.Right, Operand: row.Operand,
		Base: row.Base, Receiver: row.Receiver, Callee: row.Callee, Lambda: row.Lambda,
		Binding: row.Binding, Const: row.Const, Args: args, Items: items, MapKeys: mapKeys, Values: values,
	}, nil
}

func kirPEStatementAt(arena *KIRArena, index MIRIndex) (*kirPEStatement, error) {
	if uint64(index) >= uint64(len(arena.Statements)) {
		return nil, fmt.Errorf("statement reference %d is out of bounds", index)
	}
	row := arena.Statements[index]
	return &kirPEStatement{
		KIRStmt: row.Value, Binding: row.Binding, Init: row.Init, Expr: row.Expr,
		Target: row.Target, Value: row.ValueExpr, Cond: row.Cond, Iter: row.Iter,
		Return: row.Return, Scrutinee: row.Scrutinee, Then: row.Then, Else: row.Else,
		Body: row.Body, Arms: row.Arms,
	}, nil
}

func kirPEFunctionAt(arena *KIRArena, index MIRIndex) (*kirPEFunctionView, error) {
	if uint64(index) >= uint64(len(arena.Functions)) {
		return nil, fmt.Errorf("function reference %d is out of bounds", index)
	}
	row := arena.Functions[index]
	parameters, err := arena.indexList(arena.ParameterRefs, row.Params)
	if err != nil {
		return nil, err
	}
	return &kirPEFunctionView{KIRFunction: row.Value, Body: row.Body, Params: parameters, Captures: row.Captures}, nil
}

func kirPEParameterAt(arena *KIRArena, index MIRIndex) (*kirPEParameter, error) {
	if uint64(index) >= uint64(len(arena.Parameters)) {
		return nil, fmt.Errorf("parameter reference %d is out of bounds", index)
	}
	row := arena.Parameters[index]
	return &kirPEParameter{KIRParam: row.Value, Default: row.Default, Binding: row.Binding}, nil
}

func kirPEBindingAt(arena *KIRArena, ref MIRRef) (*KIRBinding, error) {
	if !ref.Present {
		return nil, nil
	}
	if uint64(ref.Index) >= uint64(len(arena.Bindings)) {
		return nil, fmt.Errorf("binding reference %d is out of bounds", ref.Index)
	}
	return &arena.Bindings[ref.Index], nil
}

func validateKIRDirectPE(arena *KIRArena) (*kirPEValidatedProgram, error) {
	if arena == nil {
		return nil, fmt.Errorf("missing validated KIR arena")
	}
	if arena.Format != KIRFormat || arena.Version <= 0 || arena.Version > KIRVersion {
		return nil, fmt.Errorf("unsupported validated KIR header")
	}
	if arena.Target.OS != "windows" || arena.Target.Arch != "amd64" {
		return nil, fmt.Errorf("direct PE backend requires windows-amd64")
	}
	if len(arena.Imports) != 0 {
		return nil, fmt.Errorf("module imports are not supported")
	}
	functionIndexes, err := arena.indexList(arena.FunctionRefs, arena.TopFunctions)
	if err != nil {
		return nil, err
	}
	statementIndexes, err := arena.indexList(arena.StatementRefs, arena.TopStatements)
	if err != nil {
		return nil, err
	}
	program := &kirPEValidatedProgram{entry: arena.TopStatements, byTarget: map[string]*kirPEFunction{}}
	if len(statementIndexes) != 0 {
		for _, index := range functionIndexes {
			function, err := kirPEFunctionAt(arena, index)
			if err != nil {
				return nil, err
			}
			if function.Name == "main" {
				return nil, fmt.Errorf("direct PE backend does not support both top-level statements and main")
			}
		}
	} else {
		for _, index := range functionIndexes {
			function, err := kirPEFunctionAt(arena, index)
			if err != nil {
				return nil, err
			}
			if function.Name != "main" {
				continue
			}
			if program.main.Present {
				return nil, fmt.Errorf("direct PE backend has duplicate main functions")
			}
			program.main = MIRRef{Index: index, Present: true}
		}
		if !program.main.Present {
			return nil, fmt.Errorf("program requires top-level statements or main() -> Nil")
		}
		main, err := kirPEFunctionAt(arena, program.main.Index)
		if err != nil {
			return nil, err
		}
		if len(main.Params) != 0 || main.Return != "Nil" {
			return nil, fmt.Errorf("main must have signature main() -> Nil")
		}
		program.entry = main.Body
	}

	nameCounts := map[string]int{}
	for _, index := range functionIndexes {
		function, err := kirPEFunctionAt(arena, index)
		if err != nil {
			return nil, err
		}
		nameCounts[function.Name]++
	}
	for _, index := range functionIndexes {
		function, err := kirPEFunctionAt(arena, index)
		if err != nil {
			return nil, err
		}
		if function.Receiver != "" || function.Unsafe || len(function.TypeParams) != 0 {
			return nil, fmt.Errorf("function '%s' has unsupported metadata (module=%q receiver=%t unsafe=%t type-parameters=%d)", function.Name, function.Module, function.Receiver != "", function.Unsafe, len(function.TypeParams))
		}
		if function.Name == "main" {
			continue
		}
		if len(function.Params) > directPEWindowsMaxArgs {
			return nil, fmt.Errorf("function '%s' has %d parameters; Win64 direct PE currently supports at most %d", function.Name, len(function.Params), directPEWindowsMaxArgs)
		}
		if !directPETypeNameInArena(function.Return, true, arena) {
			return nil, fmt.Errorf("function '%s' has unsupported return type %s", function.Name, function.Return)
		}
		for _, parameterIndex := range function.Params {
			parameter, err := kirPEParameterAt(arena, parameterIndex)
			if err != nil {
				return nil, err
			}
			binding, err := kirPEBindingAt(arena, parameter.Binding)
			if err != nil {
				return nil, err
			}
			if binding == nil {
				return nil, fmt.Errorf("function '%s' has incomplete parameter binding metadata", function.Name)
			}
			if !directPETypeNameInArena(parameter.Type, false, arena) || binding.Type != parameter.Type {
				return nil, fmt.Errorf("function '%s' parameter '%s' has unsupported type %s", function.Name, parameter.Name, parameter.Type)
			}
		}
	}
	for _, index := range functionIndexes {
		function, err := kirPEFunctionAt(arena, index)
		if err != nil {
			return nil, err
		}
		if function.Name == "main" {
			continue
		}
		target := function.Name
		if nameCounts[function.Name] > 1 {
			params := make([]string, 0, len(function.Params))
			for _, parameterIndex := range function.Params {
				parameter, err := kirPEParameterAt(arena, parameterIndex)
				if err != nil {
					return nil, err
				}
				params = append(params, parameter.Type)
			}
			target = kirFunctionIdentity(function.Name, function.Module, kirFunctionReceiverIdentity(function.Trait, function.Receiver), params)
		}
		if _, duplicate := program.byTarget[target]; duplicate {
			return nil, fmt.Errorf("function '%s' has duplicate KIR call target %q", function.Name, target)
		}
		entry := &kirPEFunction{function: *function, target: target, minArgs: len(function.Params), defaultsFrom: len(function.Params)}
		program.byTarget[target] = entry
		program.functions = append(program.functions, entry)
	}
	if err := validateKIRDirectPEStatements(arena, program.entry, false, false, program.byTarget); err != nil {
		return nil, err
	}
	for _, function := range program.functions {
		if err := validateKIRDirectPEStatements(arena, function.function.Body, true, false, program.byTarget); err != nil {
			return nil, fmt.Errorf("function '%s': %w", function.function.Name, err)
		}
	}
	// Defaults can call other functions with omitted arguments. Validate only
	// defaults that can run, including those discovered through such calls.
	for changed := true; changed; {
		changed = false
		for _, function := range program.functions {
			for function.defaultsFrom > function.minArgs {
				function.defaultsFrom--
				parameter, err := kirPEParameterAt(arena, function.function.Params[function.defaultsFrom])
				if err != nil {
					return nil, err
				}
				if err := validateKIRDirectPEExpr(arena, parameter.Default, false, program.byTarget); err != nil {
					return nil, fmt.Errorf("function '%s' default for '%s': %w", function.function.Name, parameter.Name, err)
				}
				changed = true
			}
		}
	}
	return program, nil
}

func validateKIRDirectPEStatements(arena *KIRArena, statements MIRNodeRefList, inFunction, inLoop bool, functions map[string]*kirPEFunction) error {
	indexes, err := arena.indexList(arena.StatementRefs, statements)
	if err != nil {
		return err
	}
	for _, index := range indexes {
		statement, err := kirPEStatementAt(arena, index)
		if err != nil {
			return err
		}
		binding, err := kirPEBindingAt(arena, statement.Binding)
		if err != nil {
			return err
		}
		switch statement.Kind {
		case "let", "const":
			init, err := kirPEExpressionAt(arena, statement.Init)
			if err != nil {
				return err
			}
			if init == nil || binding == nil || binding.Name != statement.Name || binding.Mutable != statement.Mutable || binding.Type == "" || !directPETypeNameInArena(binding.Type, false, arena) || init.Type != binding.Type {
				return fmt.Errorf("binding '%s' has an unsupported or incomplete type", statement.Name)
			}
			if err := validateKIRDirectPEExpr(arena, statement.Init, false, functions); err != nil {
				return err
			}
		case "assign":
			target, err := kirPEExpressionAt(arena, statement.Target)
			if err != nil {
				return err
			}
			value, err := kirPEExpressionAt(arena, statement.Value)
			if err != nil {
				return err
			}
			if target == nil || value == nil {
				return fmt.Errorf("assignment requires a scalar or String binding")
			}
			targetBinding, err := kirPEBindingAt(arena, target.Binding)
			if err != nil {
				return err
			}
			if target.Kind != "var" || targetBinding == nil || value.Type == "" || !directPETypeNameInArena(value.Type, false, arena) || targetBinding.Type != value.Type {
				return fmt.Errorf("assignment requires a scalar or String binding")
			}
			if err := validateKIRDirectPEExpr(arena, statement.Value, false, functions); err != nil {
				return err
			}
		case "expr":
			expression, err := kirPEExpressionAt(arena, statement.Expr)
			if err != nil {
				return err
			}
			if expression == nil || expression.Kind != "call" || expression.Receiver.Present {
				return fmt.Errorf("expression statements must be direct calls")
			}
			allowOutput := expression.CallTarget == "builtin:print" || expression.CallTarget == "builtin:println"
			if err := validateKIRDirectPEExpr(arena, statement.Expr, allowOutput, functions); err != nil {
				return err
			}
		case "if":
			condition, err := kirPEExpressionAt(arena, statement.Cond)
			if err != nil {
				return err
			}
			if condition == nil || condition.Type != "Bool" {
				return fmt.Errorf("if condition must be Bool")
			}
			if err := validateKIRDirectPEExpr(arena, statement.Cond, false, functions); err != nil {
				return err
			}
			if err := validateKIRDirectPEStatements(arena, statement.Then, inFunction, inLoop, functions); err != nil {
				return err
			}
			if err := validateKIRDirectPEStatements(arena, statement.Else, inFunction, inLoop, functions); err != nil {
				return err
			}
		case "while":
			condition, err := kirPEExpressionAt(arena, statement.Cond)
			if err != nil {
				return err
			}
			if condition == nil || condition.Type != "Bool" {
				return fmt.Errorf("while condition must be Bool")
			}
			if err := validateKIRDirectPEExpr(arena, statement.Cond, false, functions); err != nil {
				return err
			}
			if err := validateKIRDirectPEStatements(arena, statement.Body, inFunction, true, functions); err != nil {
				return err
			}
		case "unsafe":
			if err := validateKIRDirectPEStatements(arena, statement.Body, inFunction, inLoop, functions); err != nil {
				return err
			}
		case "for":
			iterator, err := kirPEExpressionAt(arena, statement.Iter)
			if err != nil || iterator == nil || binding == nil || binding.Name != statement.Name {
				return fmt.Errorf("direct PE for loop has incomplete iterator or binding metadata")
			}
			element, ok := directPEArrayElementType(iterator.Type)
			if !ok || binding.Type != element {
				return fmt.Errorf("direct PE for loop requires a matching scalar array")
			}
			if err := validateKIRDirectPEExpr(arena, statement.Iter, false, functions); err != nil {
				return err
			}
			if err := validateKIRDirectPEStatements(arena, statement.Body, inFunction, true, functions); err != nil {
				return err
			}
		case "match":
			scrutinee, err := kirPEExpressionAt(arena, statement.Scrutinee)
			if err != nil || scrutinee == nil {
				return fmt.Errorf("direct PE match has no scrutinee")
			}
			if err := validateKIRDirectPEExpr(arena, statement.Scrutinee, false, functions); err != nil {
				return err
			}
			arms, err := arena.indexList(arena.ArmRefs, statement.Arms)
			if err != nil {
				return err
			}
			for _, index := range arms {
				pattern, _, body, err := kirPEMatchArm(arena, index)
				if err != nil {
					return err
				}
				if pattern.Kind == "enum" {
					if _, ok := directKIREnumPatternOrdinal(pattern, scrutinee.Type, kirMetadataFromArena(arena)); !ok {
						return fmt.Errorf("invalid direct PE enum match pattern")
					}
				} else if err := validateNativeMatchBinding(pattern, scrutinee.Type); err != nil {
					return err
				}
				if err := validateKIRDirectPEStatements(arena, body, inFunction, inLoop, functions); err != nil {
					return err
				}
			}
		case "break", "continue":
			if !inLoop {
				return fmt.Errorf("%s is outside a loop", statement.Kind)
			}
		case "return":
			result, err := kirPEExpressionAt(arena, statement.Return)
			if err != nil {
				return err
			}
			if result != nil && result.Kind != "nil" {
				if err := validateKIRDirectPEExpr(arena, statement.Return, false, functions); err != nil {
					return err
				}
			}
		default:
			return fmt.Errorf("statement kind %s is not supported", statement.Kind)
		}
	}
	return nil
}

func validateKIRDirectPEExpr(arena *KIRArena, ref MIRRef, allowOutput bool, functions map[string]*kirPEFunction) error {
	expression, err := kirPEExpressionAt(arena, ref)
	if err != nil {
		return err
	}
	if expression == nil {
		return fmt.Errorf("missing expression")
	}
	if expression.Type == "" {
		return fmt.Errorf("expression is missing checked type metadata")
	}
	if expression.Type != "Nil" && !directPETypeNameInArena(expression.Type, false, arena) {
		return fmt.Errorf("expression type %s is not supported", expression.Type)
	}
	switch expression.Kind {
	case "int", "float", "bool", "string":
		return nil
	case "enum":
		if expression.Type != expression.EnumType {
			return fmt.Errorf("direct PE enum type does not match its declaration")
		}
		if _, ok := directKIREnumOrdinal(findKIREnum(kirMetadataFromArena(arena), expression.EnumType), expression.EnumVariant); !ok {
			return fmt.Errorf("direct PE enum variant is unknown")
		}
		return nil
	case "struct":
		structure := directKIRStruct(kirMetadataFromArena(arena), expression.StructName)
		if structure == nil || expression.Type != expression.StructName || expression.StructType != expression.StructName || len(expression.GenericArguments) != 0 || len(expression.Fields) != len(expression.Values) || len(expression.Fields) != len(structure.Fields) {
			return fmt.Errorf("direct PE requires a non-generic struct literal with complete fields")
		}
		seen := make(map[string]bool, len(expression.Fields))
		for index, name := range expression.Fields {
			field, _, ok := directKIRStructField(kirMetadataFromArena(arena), expression.StructName, name)
			value, err := kirPEExpressionAt(arena, expression.Values[index])
			if !ok || seen[name] || err != nil || value == nil || value.Type != field.Type {
				return fmt.Errorf("direct PE struct field %q has an invalid value", name)
			}
			seen[name] = true
			if err := validateKIRDirectPEExpr(arena, expression.Values[index], false, functions); err != nil {
				return err
			}
		}
		return nil
	case "field":
		base, err := kirPEExpressionAt(arena, expression.Base)
		if err != nil || base == nil {
			return fmt.Errorf("direct PE struct field has no base")
		}
		field, _, ok := directKIRStructField(kirMetadataFromArena(arena), base.Type, expression.Field)
		if !ok || field.Type != expression.Type {
			return fmt.Errorf("direct PE struct field %q does not match %s", expression.Field, base.Type)
		}
		return validateKIRDirectPEExpr(arena, expression.Base, false, functions)
	case "set":
		element, ok := directPESetElementType(expression.Type)
		if !ok {
			return fmt.Errorf("direct PE set literal requires scalar elements")
		}
		for _, item := range expression.Items {
			value, err := kirPEExpressionAt(arena, item)
			if err != nil || value == nil || value.Type != element {
				return fmt.Errorf("direct PE set literal has an incompatible element")
			}
			if err := validateKIRDirectPEExpr(arena, item, false, functions); err != nil {
				return err
			}
		}
		return nil
	case "map":
		keyType, valueType, ok := directPEMapTypes(expression.Type)
		if !ok || len(expression.MapKeys) != len(expression.Values) {
			return fmt.Errorf("direct PE map literal has an unsupported type or entry count")
		}
		for index, key := range expression.MapKeys {
			for _, item := range []struct {
				ref MIRRef
				typ string
			}{{key, keyType}, {expression.Values[index], valueType}} {
				value, err := kirPEExpressionAt(arena, item.ref)
				if err != nil || value == nil || value.Type != item.typ {
					return fmt.Errorf("direct PE map literal requires matching key and value types")
				}
				if err := validateKIRDirectPEExpr(arena, item.ref, false, functions); err != nil {
					return err
				}
			}
		}
		return nil
	case "array":
		elementType, ok := directPEArrayElementType(expression.Type)
		if !ok {
			return fmt.Errorf("direct PE array type %s is not supported", expression.Type)
		}
		for _, item := range expression.Items {
			if !item.Present || arena.Expressions[item.Index].Value.Type != elementType {
				return fmt.Errorf("direct PE array requires %s elements", elementType)
			}
			if err := validateKIRDirectPEExpr(arena, item, false, functions); err != nil {
				return err
			}
		}
		return nil
	case "index":
		if !expression.Base.Present || !expression.Left.Present {
			return fmt.Errorf("direct PE indexing requires an array and an Int index")
		}
		elementType, ok := directPEArrayElementType(arena.Expressions[expression.Base.Index].Value.Type)
		if !ok || expression.Type != elementType || arena.Expressions[expression.Left.Index].Value.Type != "Int" {
			return fmt.Errorf("direct PE indexing requires a scalar array and a matching element type")
		}
		if err := validateKIRDirectPEExpr(arena, expression.Base, false, functions); err != nil {
			return err
		}
		return validateKIRDirectPEExpr(arena, expression.Left, false, functions)
	case "var":
		binding, err := kirPEBindingAt(arena, expression.Binding)
		if err != nil {
			return err
		}
		if binding == nil || binding.Name != expression.Name || binding.Type != expression.Type {
			return fmt.Errorf("variable '%s' is missing resolved binding metadata", expression.Name)
		}
		return nil
	case "nil":
		return nil
	case "unary":
		switch expression.Operator {
		case "+", "-", "!", "~":
		default:
			return fmt.Errorf("unary operator %s is not supported", expression.Operator)
		}
		return validateKIRDirectPEExpr(arena, expression.Operand, false, functions)
	case "binary":
		if expression.Left.Present && directKIRStruct(kirMetadataFromArena(arena), arena.Expressions[expression.Left.Index].Value.Type) != nil {
			return fmt.Errorf("direct PE does not support struct binary operations")
		}
		if expression.Left.Present && findKIREnum(kirMetadataFromArena(arena), arena.Expressions[expression.Left.Index].Value.Type) != nil && expression.Operator != "==" && expression.Operator != "!=" {
			return fmt.Errorf("direct PE enum supports only equality")
		}
		_, resultArray := directPEArrayElementType(expression.Type)
		leftArray := false
		if expression.Left.Present {
			_, leftArray = directPEArrayElementType(arena.Expressions[expression.Left.Index].Value.Type)
		}
		if resultArray || leftArray {
			return fmt.Errorf("direct PE array binary operations are not supported")
		}
		if expression.Type == "String" && expression.Operator != "+" || expression.Type == "Nil" {
			return fmt.Errorf("non-scalar binary operation %s is not supported", expression.Operator)
		}
		if expression.Left.Present && arena.Expressions[expression.Left.Index].Value.Type == "String" && expression.Operator != "+" && expression.Operator != "==" && expression.Operator != "!=" {
			return fmt.Errorf("String comparison is not supported by the direct PE runtime")
		}
		if expression.Left.Present && arena.Expressions[expression.Left.Index].Value.Type == "Bytes" && expression.Operator != "==" && expression.Operator != "!=" {
			return fmt.Errorf("Bytes operations other than equality are not supported by direct PE")
		}
		switch expression.Operator {
		case "+", "-", "*", "/", "%", "&", "^", "|", "<<", ">>", "&&", "||", "==", "!=", "<", "<=", ">", ">=":
		default:
			return fmt.Errorf("binary operator %s is not supported", expression.Operator)
		}
		if err := validateKIRDirectPEExpr(arena, expression.Left, false, functions); err != nil {
			return err
		}
		return validateKIRDirectPEExpr(arena, expression.Right, false, functions)
	case "call":
		if expression.Receiver.Present || expression.Callee.Present || expression.CallTarget == "" {
			return fmt.Errorf("receiver calls and function values are not supported")
		}
		if strings.HasPrefix(expression.CallTarget, "function:") {
			target := strings.TrimPrefix(expression.CallTarget, "function:")
			entry, ok := functions[target]
			if !ok {
				return fmt.Errorf("function call %q has no supported KIR target", target)
			}
			if len(expression.Args) > len(entry.function.Params) || len(expression.Args) > directPEWindowsMaxArgs {
				return fmt.Errorf("function '%s' accepts at most %d arguments", entry.function.Name, len(entry.function.Params))
			}
			for _, parameterIndex := range entry.function.Params[len(expression.Args):] {
				parameter, err := kirPEParameterAt(arena, parameterIndex)
				if err != nil || !parameter.Default.Present {
					return fmt.Errorf("function '%s' is missing a required argument", entry.function.Name)
				}
			}
			if len(expression.Args) < entry.minArgs {
				entry.minArgs = len(expression.Args)
			}
			for index, argument := range expression.Args {
				parameter, err := kirPEParameterAt(arena, entry.function.Params[index])
				if err != nil {
					return err
				}
				if !argument.Present || arena.Expressions[argument.Index].Value.Type != parameter.Type {
					return fmt.Errorf("function '%s' argument %d is missing matching checked type metadata", entry.function.Name, index+1)
				}
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		}
		switch expression.CallTarget {
		case "builtin:json_kind":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("direct PE json_kind requires one Json and returns String")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_kind requires one Json and returns String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_is_null":
			if len(expression.Args) != 1 || expression.Type != "Bool" {
				return fmt.Errorf("direct PE json_is_null requires one Json and returns Bool")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_is_null requires one Json and returns Bool")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_array_get":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 2 || !ok || success != "Json" || failure != "String" {
				return fmt.Errorf("direct PE json_array_get requires Json and Int and returns Result[Json,String]")
			}
			value, valueErr := kirPEExpressionAt(arena, expression.Args[0])
			index, indexErr := kirPEExpressionAt(arena, expression.Args[1])
			if valueErr != nil || value == nil || value.Type != "Json" || indexErr != nil || index == nil || index.Type != "Int" {
				return fmt.Errorf("direct PE json_array_get requires Json and Int and returns Result[Json,String]")
			}
			if err := validateKIRDirectPEExpr(arena, expression.Args[0], false, functions); err != nil {
				return err
			}
			return validateKIRDirectPEExpr(arena, expression.Args[1], false, functions)
		case "builtin:json_object_get":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 2 || !ok || success != "Json" || failure != "String" {
				return fmt.Errorf("direct PE json_object_get requires Json and String and returns Result[Json,String]")
			}
			value, valueErr := kirPEExpressionAt(arena, expression.Args[0])
			key, keyErr := kirPEExpressionAt(arena, expression.Args[1])
			if valueErr != nil || value == nil || value.Type != "Json" || keyErr != nil || key == nil || key.Type != "String" {
				return fmt.Errorf("direct PE json_object_get requires Json and String and returns Result[Json,String]")
			}
			if err := validateKIRDirectPEExpr(arena, expression.Args[0], false, functions); err != nil {
				return err
			}
			return validateKIRDirectPEExpr(arena, expression.Args[1], false, functions)
		case "builtin:json_bool":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Bool" || failure != "String" {
				return fmt.Errorf("direct PE json_bool requires one Json and returns Result[Bool,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_bool requires one Json and returns Result[Bool,String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_string":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "String" || failure != "String" {
				return fmt.Errorf("direct PE json_string requires one Json and returns Result[String,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_string requires one Json and returns Result[String,String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_array_len":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Int" || failure != "String" {
				return fmt.Errorf("direct PE json_array_len requires one Json and returns Result[Int,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_array_len requires one Json and returns Result[Int,String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_int":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Int" || failure != "String" {
				return fmt.Errorf("direct PE json_int requires one Json and returns Result[Int,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_int requires one Json and returns Result[Int,String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_uint":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "UInt64" || failure != "String" {
				return fmt.Errorf("direct PE json_uint requires one Json and returns Result[UInt64,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_uint requires one Json and returns Result[UInt64,String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_temp_file":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "String" || failure != "String" {
				return fmt.Errorf("direct PE fs_temp_file requires String and returns Result[String,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			i…22666 tokens truncated…ssion.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONUInt(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:fs_temp_file":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.fsTempFileUsed, machine.fsTempDirUsed = true, true
			return machine.emitLabelCall(machine.fsTempFileLabel)
		case "builtin:crypto_random_bytes":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.randomBytesUsed = true
			return machine.emitLabelCall(machine.randomBytesLabel)
		case "builtin:fs_temp_dir":
			machine := lowerer.machine
			machine.fsTempDirUsed = true
			return machine.emitLabelCall(machine.fsTempDirLabel)
		case "builtin:fs_absolute_path":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.fsAbsolutePathUsed = true
			return machine.emitLabelCall(machine.fsAbsolutePathLabel)
		case "builtin:fs_remove_dir_all":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.fsRemoveAllUsed = true
			return machine.emitLabelCall(machine.fsRemoveAllLabel)
		case "builtin:fs_read_dir":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.fsReadDirUsed = true
			return machine.emitLabelCall(machine.fsReadDirLabel)
		case "builtin:fs_write_text", "builtin:fs_write_bytes", "builtin:fs_copy_file":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			machine.windowsStackDepth -= 8
			if expression.CallTarget == "builtin:fs_copy_file" {
				machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x5e, 0xba, 2, 0, 0, 0)
				machine.fsCopyFileUsed = true
				return machine.emitLabelCall(machine.fsCopyFileLabel)
			}
			mode := byte(0)
			if expression.CallTarget == "builtin:fs_write_bytes" {
				mode = 1
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f, 0xba, mode, 0, 0, 0)
			machine.fsWriteBytesUsed = true
			return machine.emitLabelCall(machine.fsWriteBytesLabel)
		case "builtin:fs_remove_file", "builtin:fs_move_file":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			if expression.CallTarget == "builtin:fs_remove_file" {
				machine.code = append(machine.code, 0x48, 0x89, 0xc7)
				machine.fsRemoveFileUsed = true
				return machine.emitLabelCall(machine.fsRemoveFileLabel)
			}
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
			machine.windowsStackDepth -= 8
			machine.fsMoveFileUsed = true
			return machine.emitLabelCall(machine.fsMoveFileLabel)
		case "builtin:fs_create_dir", "builtin:fs_create_dir_all":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			if expression.CallTarget == "builtin:fs_create_dir_all" {
				machine.fsCreateDirAllUsed = true
				return machine.emitLabelCall(machine.fsCreateDirAllLabel)
			}
			machine.fsCreateDirUsed = true
			return machine.emitLabelCall(machine.fsCreateDirLabel)
		case "builtin:fs_read_text", "builtin:fs_read_bytes":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			mode := byte(0)
			if expression.CallTarget == "builtin:fs_read_bytes" {
				mode = 1
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0xbe, mode, 0, 0, 0)
			machine.fsReadTextUsed, machine.boxRuntimeUsed = true, true
			return machine.emitLabelCall(machine.fsReadTextLabel)
		case "builtin:process_args":
			machine := lowerer.machine
			machine.processArgsUsed = true
			return machine.emitLabelCall(machine.processArgsLabel)
		case "builtin:process_run":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				machine.windowsStackDepth -= 8
				return err
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
			machine.windowsStackDepth -= 8
			machine.processRunUsed = true
			machine.boxRuntimeUsed = true
			return machine.emitLabelCall(machine.processRunLabel)
		case "builtin:fs_is_file", "builtin:fs_is_dir", "builtin:fs_exists", "builtin:fs_file_size", "builtin:fs_file_modified_time":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			operation := map[string]byte{"builtin:fs_is_file": fsStatIsFile, "builtin:fs_is_dir": fsStatIsDir, "builtin:fs_file_size": fsStatSize, "builtin:fs_file_modified_time": fsStatModified, "builtin:fs_exists": fsStatExists}[expression.CallTarget]
			machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0xbe, operation, 0, 0, 0)
			machine.fsStatUsed, machine.boxRuntimeUsed = true, true
			if err := machine.emitLabelCall(machine.fsStatLabel); err != nil {
				return err
			}
			if operation != fsStatExists {
				return nil
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xff)
			if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("path contains NUL")); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xfe)
			return machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("filesystem access failed"))
		case "builtin:env_get":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x89, 0xc7)
			machine.envGetUsed, machine.boxRuntimeUsed = true, true
			if err := machine.emitLabelCall(machine.envGetLabel); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xff)
			if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("environment name cannot contain NUL")); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xfe)
			return machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("environment value is not valid UTF-8"))
		case "builtin:fs_join_path":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
			machine.windowsStackDepth -= 8
			machine.fsJoinPathUsed = true
			return machine.emitLabelCall(machine.fsJoinPathLabel)
		case "builtin:poly_register", "builtin:poly_reorder", "builtin:poly_dispatch":
			return lowerer.emitPolyBuiltin(expression)
		case "builtin:datetime_now":
			return lowerer.machine.emitDateTimeNow()
		case "builtin:datetime_unix_ms":
			return lowerer.machine.emitUnixMilliseconds()
		case "builtin:sleep_ms":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitSleepMS(lowerer.runtimeFailureLabel("sleep duration cannot be negative"), lowerer.emitWallClockCheck)
		case "builtin:yield_now":
			return lowerer.machine.emitYieldNow()
		case "builtin:thread_spawn", "builtin:task_group", "builtin:task_spawn", "builtin:task_group_cancel", "builtin:task_group_wait", "builtin:await", "builtin:await_timeout":
			return lowerer.emitPEConcurrencyBuiltin(expression)
		case "builtin:shared_new", "builtin:shared_read", "builtin:shared_write", "builtin:shared_swap":
			return lowerer.emitSharedBuiltin(expression)
		case "builtin:actor_channel", "builtin:actor_channel_with_capacity", "builtin:actor_send", "builtin:actor_try_receive", "builtin:actor_receive_timeout", "builtin:actor_close":
			return lowerer.emitActorBuiltin(expression)
		case "builtin:array_pop":
			return lowerer.emitArrayPop(expression.Args[0])
		case "builtin:array_slice_range":
			return lowerer.emitArraySliceRange(expression.Args)
		case "builtin:set_contains", "builtin:set_insert", "builtin:set_remove", "builtin:set_len", "builtin:set_to_array":
			return lowerer.emitSetBuiltin(expression)
		case "builtin:map_get", "builtin:map_contains_key", "builtin:map_insert", "builtin:map_remove":
			return lowerer.emitMapBuiltin(expression)
		case "builtin:map_keys", "builtin:map_values":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0x48, 0xd1, 0xe8)
			machine.windowsStackDepth += 8
			defer func() { machine.windowsStackDepth -= 8 }()
			if err := lowerer.emitArrayAllocFromLength(); err != nil {
				return err
			}
			return machine.emitMapProjection(expression.CallTarget == "builtin:map_values")
		case "builtin:array_zip":
			return lowerer.emitArrayZip(expression.Args)
		case "builtin:string_format":
			return lowerer.emitStringFormat(expression.Args)
		case "builtin:string_pad_start", "builtin:string_pad_end":
			return lowerer.emitStringPad(expression.Args, expression.CallTarget == "builtin:string_pad_start")
		case "builtin:string_to_upper", "builtin:string_to_lower":
			return lowerer.emitStringCase(expression.Args[0], expression.CallTarget == "builtin:string_to_upper")
		case "builtin:replace":
			return lowerer.emitStringReplace(expression.Args)
		case "builtin:split":
			return lowerer.emitStringSplit(expression.Args)
		case "builtin:trim":
			return lowerer.emitStringTrim(expression.Args[0])
		case "builtin:string_lines":
			return lowerer.emitStringLines(expression.Args[0])
		case "builtin:codepoints":
			return lowerer.emitStringCodepoints(expression.Args[0])
		case "builtin:string_chars":
			return lowerer.emitStringChars(expression.Args[0])
		case "builtin:byte_at":
			return lowerer.emitStringByteAt(expression.Args)
		case "builtin:string_index_of":
			return lowerer.emitStringIndex(expression.Args)
		case "builtin:string_slice":
			return lowerer.emitStringSlice(expression.Args)
		case "builtin:substring":
			return lowerer.emitStringSliceMode(expression.Args, true)
		case "builtin:string_repeat":
			return lowerer.emitStringRepeat(expression.Args)
		case "builtin:crypto_aes_gcm_encrypt", "builtin:crypto_aes_gcm_decrypt":
			return lowerer.emitAESGCM(expression.Args, expression.CallTarget == "builtin:crypto_aes_gcm_decrypt")
		case "builtin:crypto_sha384", "builtin:crypto_sha512", "builtin:crypto_md5", "builtin:crypto_sha1", "builtin:crypto_sha256", "builtin:crypto_hmac_sha256", "builtin:crypto_hkdf_sha256", "builtin:crypto_pbkdf2_sha256":
			machine := lowerer.machine
			for index, argument := range expression.Args {
				if err := lowerer.emitExpr(argument); err != nil {
					return err
				}
				if index < len(expression.Args)-1 {
					machine.code = append(machine.code, 0x50)
					machine.windowsStackDepth += 8
				}
			}
			switch expression.CallTarget {
			case "builtin:crypto_sha384", "builtin:crypto_sha512":
				machine.code = append(machine.code, 0x48, 0x89, 0xc7)
				machine.sha512Used = true
				if expression.CallTarget == "builtin:crypto_sha384" {
					return machine.emitLabelCall(machine.sha384Label)
				}
				return machine.emitLabelCall(machine.sha512Label)
			case "builtin:crypto_md5":
				machine.code = append(machine.code, 0x48, 0x89, 0xc7)
				machine.md5Used = true
				return machine.emitLabelCall(machine.md5Label)
			case "builtin:crypto_sha1":
				machine.code = append(machine.code, 0x48, 0x89, 0xc7)
				machine.sha1Used = true
				return machine.emitLabelCall(machine.sha1Label)
			case "builtin:crypto_sha256":
				machine.code = append(machine.code, 0x48, 0x89, 0xc7)
				machine.sha256Used = true
				return machine.emitLabelCall(machine.sha256Label)
			case "builtin:crypto_hmac_sha256":
				machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
				machine.windowsStackDepth -= 8
				machine.sha256Used, machine.hmacSHA256Used = true, true
				return machine.emitLabelCall(machine.hmacSHA256Label)
			case "builtin:crypto_pbkdf2_sha256":
				machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x5a, 0x5e, 0x5f)
				machine.windowsStackDepth -= 24
				machine.hostRuntimeUsed, machine.sha256Used, machine.pbkdf2SHA256Used, machine.boxRuntimeUsed, machine.heapAllocUsed = true, true, true, true, true
				return machine.emitLabelCall(machine.pbkdf2SHA256Label)
			default:
				machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x5a, 0x5e, 0x5f)
				machine.windowsStackDepth -= 24
				machine.sha256Used, machine.hmacSHA256Used, machine.hkdfSHA256Used, machine.boxRuntimeUsed = true, true, true, true
				return machine.emitLabelCall(machine.hkdfSHA256Label)
			}
		case "builtin:crypto_xor", "builtin:crypto_constant_time_equal":
			return lowerer.emitByteCrypto(expression.Args, expression.CallTarget == "builtin:crypto_xor")
		case "builtin:array_join":
			return lowerer.emitArrayJoin(expression.Args)
		case "builtin:hex_decode":
			return lowerer.emitHexDecode(expression.Args[0])
		case "builtin:hex_encode":
			return lowerer.emitHexEncode(expression.Args[0])
		case "builtin:base64_encode", "builtin:base64url_encode":
			return lowerer.emitBase64Encode(expression.Args[0], expression.CallTarget == "builtin:base64url_encode")
		case "builtin:base64_decode", "builtin:base64url_decode":
			return lowerer.emitBase64Decode(expression.Args[0], expression.CallTarget == "builtin:base64url_decode")
		case "builtin:string_to_bytes":
			return lowerer.emitExpr(expression.Args[0])
		case "builtin:bytes_to_string":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitValidateUTF8(lowerer.runtimeFailureLabel("bytes are not valid UTF-8"))
		case "builtin:bytes", "builtin:bytes_from_u8":
			return lowerer.emitBytesFromArray(expression.Args[0], expression.CallTarget == "builtin:bytes")
		case "builtin:u8_array":
			return lowerer.emitBytesToArray(expression.Args[0])
		case "builtin:array_sort":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			array, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || array == nil {
				return fmt.Errorf("direct PE array_sort is missing its array")
			}
			element, _ := directPEArrayElementType(array.Type)
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			err = lowerer.emitArrayCopyFromStack()
			machine.windowsStackDepth -= 8
			if err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
			if element == "Float" {
				return machine.emitFloatArraySort(func() error {
					machine.windowsStackDepth += 8
					defer func() { machine.windowsStackDepth -= 8 }()
					return lowerer.emitArrayAllocFromLength()
				})
			}
			return machine.emitArraySort(element)
		case "builtin:array_set":
			return lowerer.emitArraySet(expression)
		case "builtin:array_contains", "builtin:array_index_of":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			err := lowerer.emitExpr(expression.Args[1])
			machine.windowsStackDepth -= 8
			if err != nil {
				return err
			}
			value, err := kirPEExpressionAt(lowerer.arena, expression.Args[1])
			if err != nil || value == nil {
				return fmt.Errorf("direct PE array search is missing its value")
			}
			if err := machine.emitArraySearch(value.Type); err != nil {
				return err
			}
			if expression.CallTarget == "builtin:array_contains" {
				return machine.emitSearchContains()
			}
			none, done := machine.newLabel(), machine.newLabel()
			machine.code = append(machine.code, 0x48, 0x85, 0xc0)
			if err := machine.emitConditionalJump(0x88, none); err != nil {
				return err
			}
			if err := lowerer.emitSome(); err != nil {
				return err
			}
			if err := machine.emitJump(done); err != nil {
				return err
			}
			if err := machine.bind(none); err != nil {
				return err
			}
			machine.emitMoveImmediate(0)
			return machine.bind(done)
		case "builtin:ok", "builtin:err", "builtin:is_ok", "builtin:is_err", "builtin:result_error", "builtin:result_unwrap":
			return lowerer.emitResultBuiltin(expression)
		case "builtin:some", "builtin:none", "builtin:is_some", "builtin:is_none", "builtin:unwrap_or",
			"builtin:array_get", "builtin:array_min", "builtin:array_max":
			return lowerer.emitOptionBuiltin(expression)
		case "builtin:bool":
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE bool is missing its argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			lowerer.machine.emitTruthValue(argument.Type)
			return nil
		case "builtin:float", "builtin:sqrt":
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE float/sqrt is missing its argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			if argument.Type == "Int" {
				lowerer.machine.emitFloatFromInt()
			}
			if expression.CallTarget == "builtin:sqrt" {
				return lowerer.machine.emitFloatSqrt(lowerer.runtimeFailureLabel("sqrt domain error"))
			}
			return nil
		case "builtin:log", "builtin:log10", "builtin:log2":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			name := strings.TrimPrefix(expression.CallTarget, "builtin:")
			return lowerer.machine.emitFloatLog(name, lowerer.runtimeFailureLabel(name+" domain error"))
		case "builtin:exp":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitFloatExp(lowerer.runtimeFailureLabel("exp result must be finite"))
		case "builtin:sin", "builtin:cos", "builtin:tan":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			name := strings.TrimPrefix(expression.CallTarget, "builtin:")
			return lowerer.machine.emitFloatTrig(name, lowerer.runtimeFailureLabel(name+" result must be finite"))
		case "builtin:atan", "builtin:atan2":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			if expression.CallTarget == "builtin:atan2" {
				lowerer.machine.code = append(lowerer.machine.code, 0x50)
				if err := lowerer.emitExpr(expression.Args[1]); err != nil {
					return err
				}
				lowerer.machine.code = append(lowerer.machine.code, 0x59, 0x48, 0x91)
			}
			return lowerer.machine.emitFloatAtan(expression.CallTarget == "builtin:atan2")
		case "builtin:pow":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x50)
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x59, 0x48, 0x91)
			return lowerer.machine.emitFloatPow(lowerer.runtimeFailureLabel("math result must be finite"))
		case "builtin:floor", "builtin:ceil", "builtin:round", "builtin:trunc", "builtin:is_nan", "builtin:is_finite":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			name := strings.TrimPrefix(expression.CallTarget, "builtin:")
			if name == "is_nan" || name == "is_finite" {
				value := uint64(0)
				if name == "is_finite" {
					value = 1
				}
				lowerer.machine.emitMoveImmediate(value)
				return nil
			}
			return lowerer.machine.emitFloatRounding(name, lowerer.runtimeFailureLabel("rounded value is outside Int range"))
		case "builtin:int":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE int expects one argument")
			}
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE int is missing its argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			switch argument.Type {
			case "Float":
				return lowerer.machine.emitIntFromFloat(lowerer.runtimeFailureLabel("float is outside Int range"))
			case "String":
				return lowerer.machine.emitDecimalInt(lowerer.runtimeFailureLabel("String must be a complete decimal String"))
			case "UInt64":
				lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
				return lowerer.machine.emitConditionalJump(0x88, lowerer.runtimeFailureLabel("UInt is outside Int range"))
			default:
				return nil
			}
		case "builtin:assert", "builtin:assert_eq":
			want := 1
			if expression.CallTarget == "builtin:assert_eq" {
				want = 2
			}
			if len(expression.Args) != want {
				return fmt.Errorf("direct PE assertion has invalid argument count")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			failureJump := byte(0x84)
			if want == 2 {
				machine.code = append(machine.code, 0x50)
				machine.windowsStackDepth += 8
				err := lowerer.emitExpr(expression.Args[1])
				machine.windowsStackDepth -= 8
				if err != nil {
					return err
				}
				machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58)
				argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
				if err != nil {
					return err
				}
				if argument.Type == "String" {
					if err := machine.emitStringEqualInline(false); err != nil {
						return err
					}
					machine.code = append(machine.code, 0x48, 0x85, 0xc0)
				} else {
					machine.code = append(machine.code, 0x48, 0x39, 0xc8)
					failureJump = 0x85
				}
			} else {
				machine.code = append(machine.code, 0x48, 0x85, 0xc0)
			}
			message := "assertion failed"
			if want == 2 {
				message = "assertion failed: values are not equal"
			}
			if err := machine.emitConditionalJump(failureJump, lowerer.runtimeFailureLabel(message)); err != nil {
				return err
			}
			machine.emitMoveImmediate(0)
			return nil
		case "builtin:contains", "builtin:starts_with", "builtin:ends_with":
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE string predicate expects two arguments")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			err := lowerer.emitExpr(expression.Args[1])
			machine.windowsStackDepth -= 8
			if err != nil {
				return err
			}
			return machine.emitStringPredicate(strings.TrimPrefix(expression.CallTarget, "builtin:"))
		case "builtin:sign":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE sign is missing its argument")
			}
			if argument.Type == "Float" {
				return lowerer.machine.emitFloatSign()
			}
			lowerer.machine.emitIntegerSign()
			return nil
		case "builtin:clamp":
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE clamp is missing its argument")
			}
			if argument.Type == "Float" {
				return lowerer.emitFloatClampCall(expression.Args)
			}
			return lowerer.emitIntegerClampCall(expression.Args)
		case "builtin:abs", "builtin:min", "builtin:max":
			want := 2
			if expression.CallTarget == "builtin:abs" {
				want = 1
			}
			if len(expression.Args) != want {
				return fmt.Errorf("direct PE abs/min/max has invalid argument count")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			if expression.CallTarget == "builtin:abs" {
				if expression.Type == "Float" {
					machine.emitFloatAbs()
					return nil
				}
				failure := 0
				if expression.Type == "Int" {
					failure = lowerer.runtimeFailureLabel("minimum Int cannot be represented by abs")
				}
				return machine.emitIntegerAbs(expression.Type, failure)
			}
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			err := lowerer.emitExpr(expression.Args[1])
			machine.windowsStackDepth -= 8
			if err != nil {
				return err
			}
			if expression.Type == "Float" {
				return machine.emitFloatMinMax(strings.TrimPrefix(expression.CallTarget, "builtin:"))
			}
			return machine.emitIntegerMinMax(strings.TrimPrefix(expression.CallTarget, "builtin:"), expression.Type)
		case "builtin:len":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE len expects one argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			argument, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
			if err != nil {
				return err
			}
			kind, ok := directPELenKind(argument.Type)
			if !ok {
				return fmt.Errorf("direct PE len does not support %s", argument.Type)
			}
			if kind == "Map" {
				lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x00, 0x48, 0xd1, 0xe8)
				return nil
			}
			if kind == "Set" || kind == "Array" || kind == "Bytes" {
				lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x00)
				return nil
			}
			if _, array := directPEArrayElementType(argument.Type); array || argument.Type == "Bytes" {
				lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x00)
				return nil
			}
			return lowerer.machine.emitStringLength()
		case "builtin:array_sum":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE array_sum expects one argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x48, 0x8b, 0x08, 0x48, 0x8d, 0x50, 0x08, 0x31, 0xc0, 0x48, 0x85, 0xc9)
			loop, done := machine.newLabel(), machine.newLabel()
			if err := machine.emitConditionalJump(0x84, done); err != nil {
				return err
			}
			if err := machine.bind(loop); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x03, 0x02)
			if err := machine.emitConditionalJump(0x80, lowerer.runtimeFailureLabel("array_sum overflow")); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xc2, 0x08, 0x48, 0xff, 0xc9)
			if err := machine.emitConditionalJump(0x85, loop); err != nil {
				return err
			}
			return machine.bind(done)
		case "builtin:array_push", "builtin:array_concat", "builtin:array_indices":
			return lowerer.emitArrayComposition(expression)
		case "builtin:array_slice", "builtin:array_take", "builtin:array_drop":
			return lowerer.emitArraySlice(expression)
		case "builtin:array_reverse":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE array_reverse expects one argument")
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			machine := lowerer.machine
			machine.code = append(machine.code, 0x50)
			machine.windowsStackDepth += 8
			defer func() { machine.windowsStackDepth -= 8 }()
			if err := lowerer.emitArrayAllocFromSource(); err != nil {
				return err
			}
			// RAX holds the new array. Read the source backwards into it.
			machine.code = append(machine.code, 0x48, 0x8b, 0x14, 0x24, 0x48, 0x8b, 0x0a, 0x48, 0x8d, 0x14, 0xca, 0x4c, 0x8d, 0x40, 0x08, 0x48, 0x85, 0xc9)
			loop, done := machine.newLabel(), machine.newLabel()
			if err := machine.emitConditionalJump(0x84, done); err != nil {
				return err
			}
			if err := machine.bind(loop); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x4c, 0x8b, 0x0a, 0x4d, 0x89, 0x08, 0x48, 0x83, 0xea, 0x08, 0x49, 0x83, 0xc0, 0x08, 0x48, 0xff, 0xc9)
			if err := machine.emitConditionalJump(0x85, loop); err != nil {
				return err
			}
			if err := machine.bind(done); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
			return nil
		case "builtin:str":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE str expects one argument")
			}
			return lowerer.emitStringConversion(expression.Args[0])
		case "builtin:u8", "builtin:u16", "builtin:u32", "builtin:u64":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE conversion %s expects one argument", expression.Name)
			}
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			if err := lowerer.emitUnsignedConversionCheck(expression.Args[0], kirPEBits(expression.Type)); err != nil {
				return err
			}
			lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
			return nil
		case "builtin:print", "builtin:println":
			return fmt.Errorf("print output is only valid as an expression statement")
		default:
			return fmt.Errorf("direct PE does not support builtin %q", expression.Name)
		}
	default:
		return fmt.Errorf("direct PE does not support expression kind %s", expression.Kind)
	}
}

func (lowerer *kirPEMachine) emitUnsignedConversionCheck(ref MIRRef, bits uint8) error {
	value, err := kirPEExpressionAt(lowerer.arena, ref)
	if err != nil {
		return err
	}
	if value == nil {
		return fmt.Errorf("direct PE backend cannot validate an incomplete unsigned conversion")
	}
	inputBits := kirPEBits(value.Type)
	if (value.Type != "Int" && inputBits == 0) || bits == 0 {
		return fmt.Errorf("direct PE backend cannot validate an incomplete unsigned conversion")
	}
	if value.Type == "Int" {
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
		if err := lowerer.machine.emitConditionalJump(0x88, lowerer.runtimeFailureLabel("Int is outside unsigned range")); err != nil {
			return err
		}
		inputBits = 64
	}
	if bits >= inputBits || bits >= 64 {
		return nil
	}
	mask := ^((uint64(1) << bits) - 1)
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xb9)
	var encoded [8]byte
	binary.LittleEndian.PutUint64(encoded[:], mask)
	lowerer.machine.code = append(lowerer.machine.code, encoded[:]...)
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc8)
	return lowerer.machine.emitConditionalJump(0x85, lowerer.runtimeFailureLabel("value is outside unsigned range"))
}

func (lowerer *kirPEMachine) emitBinary(expression *kirPEExpression) error {
	if expression.Operator == "&&" || expression.Operator == "||" {
		if err := lowerer.emitExpr(expression.Left); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
		shortCircuit, done := lowerer.machine.newLabel(), lowerer.machine.newLabel()
		condition := byte(0x84)
		if expression.Operator == "||" {
			condition = 0x85
		}
		if err := lowerer.machine.emitConditionalJump(condition, shortCircuit); err != nil {
			return err
		}
		if err := lowerer.emitExpr(expression.Right); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x95, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		if err := lowerer.machine.emitJump(done); err != nil {
			return err
		}
		if err := lowerer.machine.bind(shortCircuit); err != nil {
			return err
		}
		if expression.Operator == "&&" {
			lowerer.machine.emitMoveImmediate(0)
		} else {
			lowerer.machine.emitMoveImmediate(1)
		}
		return lowerer.machine.bind(done)
	}
	if err := lowerer.emitExpr(expression.Left); err != nil {
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x50)
	lowerer.machine.windowsStackDepth += 8
	if err := lowerer.emitExpr(expression.Right); err != nil {
		lowerer.machine.windowsStackDepth -= 8
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xc1, 0x58)
	lowerer.machine.windowsStackDepth -= 8
	if expression.Type == "String" && expression.Operator == "+" {
		return lowerer.machine.emitPEStringConcat()
	}
	leftExpression, err := kirPEExpressionAt(lowerer.arena, expression.Left)
	if err != nil {
		return err
	}
	if leftExpression.Type == "Float" {
		zero, finite := lowerer.machine.trapLabel, lowerer.machine.trapLabel
		if expression.Operator == "/" {
			zero = lowerer.runtimeFailureLabel("floating division by zero")
		}
		if expression.Operator == "+" || expression.Operator == "-" || expression.Operator == "*" || expression.Operator == "/" {
			finite = lowerer.runtimeFailureLabel("floating-point result must be finite")
		}
		return lowerer.machine.emitFloatBinary(expression.Operator, zero, finite)
	}
	if (leftExpression.Type == "String" || leftExpression.Type == "Bytes") && (expression.Operator == "==" || expression.Operator == "!=") {
		return lowerer.machine.emitStringEqualInline(expression.Operator == "!=")
	}
	leftType := kirPEType(leftExpression.Type)
	unsigned := strings.HasPrefix(leftExpression.Type, "UInt")
	switch expression.Operator {
	case "+":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x01, 0xc8)
		if !unsigned {
			if err := lowerer.machine.emitConditionalJump(0x80, lowerer.runtimeFailureLabel("checked integer arithmetic overflow")); err != nil {
				return err
			}
		}
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "-":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x29, 0xc8)
		if !unsigned {
			if err := lowerer.machine.emitConditionalJump(0x80, lowerer.runtimeFailureLabel("checked integer arithmetic overflow")); err != nil {
				return err
			}
		}
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "*":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x0f, 0xaf, 0xc1)
		if !unsigned {
			if err := lowerer.machine.emitConditionalJump(0x80, lowerer.runtimeFailureLabel("checked integer arithmetic overflow")); err != nil {
				return err
			}
		}
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "/", "%":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc9)
		zeroMessage := "division by zero"
		if expression.Operator == "%" {
			zeroMessage = "remainder by zero"
		}
		if err := lowerer.machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel(zeroMessage)); err != nil {
			return err
		}
		if unsigned {
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x31, 0xd2, 0x48, 0xf7, 0xf1)
		} else {
			safeDiv := lowerer.machine.newLabel()
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xba)
			var minimum [8]byte
			binary.LittleEndian.PutUint64(minimum[:], uint64(1<<63))
			lowerer.machine.code = append(lowerer.machine.code, minimum[:]...)
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x39, 0xd0)
			_ = lowerer.machine.emitConditionalJump(0x85, safeDiv)
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xf9, 0xff)
			_ = lowerer.machine.emitConditionalJump(0x85, safeDiv)
			if err := lowerer.machine.emitJump(lowerer.runtimeFailureLabel("checked integer arithmetic overflow")); err != nil {
				return err
			}
			if err := lowerer.machine.bind(safeDiv); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x99, 0x48, 0xf7, 0xf9)
		}
		if expression.Operator == "%" {
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xd0)
		}
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "&":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x21, 0xc8)
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "^":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x31, 0xc8)
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "|":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x09, 0xc8)
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	case "<<", ">>":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xf9, machineBits(leftType))
		if err := lowerer.machine.emitConditionalJump(0x83, lowerer.runtimeFailureLabel("shift count must be between 0 and UInt width minus one")); err != nil {
			return err
		}
		if expression.Operator == "<<" {
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xd3, 0xe0)
		} else {
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xd3, 0xe8)
		}
		lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
	default:
		token, ok := kirPEComparisonToken(expression.Operator)
		if !ok {
			return fmt.Errorf("direct PE does not support binary operator %s", expression.Operator)
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x39, 0xc8, 0x0f, machineSetcc(token, unsigned), 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
	}
	return nil
}

func kirPEComparisonToken(operator string) (TokenKind, bool) {
	switch operator {
	case "==":
		return EQEQ, true
	case "!=":
		return NEQ, true
	case "<":
		return LESS, true
	case "<=":
		return LEQ, true
	case ">":
		return GREATER, true
	case ">=":
		return GEQ, true
	default:
		return 0, false
	}
}

func kirPEBits(name string) uint8 {
	switch name {
	case "UInt8":
		return 8
	case "UInt16":
		return 16
	case "UInt32":
		return 32
	case "UInt64":
		return 64
	default:
		return 0
	}
}

func (lowerer *kirPEMachine) emitFunctionCall(expression *kirPEExpression) error {
	target := strings.TrimPrefix(expression.CallTarget, "function:")
	function, ok := lowerer.program.byTarget[target]
	if !ok {
		return fmt.Errorf("direct PE has no function target %q", target)
	}
	spillBytes := (len(expression.Args)*8 + 15) &^ 15
	if spillBytes > 0 {
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xec, byte(spillBytes))
	}
	for index, argument := range expression.Args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0x44, 0x24, byte(index*8))
	}
	stackArgumentCount := len(expression.Args) - 4
	if stackArgumentCount < 0 {
		stackArgumentCount = 0
	}
	outgoingBytes := 32 + stackArgumentCount*8
	if remainder := (lowerer.machine.windowsStackDepth + outgoingBytes) % 16; remainder != 0 {
		outgoingBytes += 16 - remainder
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xec, byte(outgoingBytes))
	for index := 4; index < len(expression.Args); index++ {
		sourceOffset := outgoingBytes + index*8
		destinationOffset := 32 + (index-4)*8
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x44, 0x24, byte(sourceOffset), 0x48, 0x89, 0x44, 0x24, byte(destinationOffset))
	}
	registerLoads := [4][]byte{{0x48, 0x8b, 0x4c, 0x24}, {0x48, 0x8b, 0x54, 0x24}, {0x4c, 0x8b, 0x44, 0x24}, {0x4c, 0x8b, 0x4c, 0x24}}
	for index := 0; index < len(expression.Args) && index < 4; index++ {
		lowerer.machine.code = append(lowerer.machine.code, registerLoads[index]...)
		lowerer.machine.code = append(lowerer.machine.code, byte(outgoingBytes+index*8))
	}
	if function.defaultsFrom < len(function.function.Params) {
		lowerer.machine.code = append(lowerer.machine.code, 0x41, 0xba, byte(len(expression.Args)), 0, 0, 0) // mov r10d, argc
	}
	lowerer.machine.code = append(lowerer.machine.code, 0xe8)
	if err := lowerer.machine.emitLabelDisplacement(function.label); err != nil {
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xc4, byte(outgoingBytes))
	if spillBytes > 0 {
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x83, 0xc4, byte(spillBytes))
	}
	return nil
}
