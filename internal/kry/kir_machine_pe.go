package kry

import (
	"encoding/binary"
	"encoding/json"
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
	case "propagate":
		operand, err := kirPEExpressionAt(arena, expression.Operand)
		if err != nil || operand == nil {
			return fmt.Errorf("direct PE propagation requires a typed Option or Result")
		}
		kind, arguments, composite := parseKIRContainerType(operand.Type)
		validContainer := composite && (kind == "Option" && len(arguments) == 1 || kind == "Result" && len(arguments) == 2)
		if !validContainer || !compatibleKIRTypes(expression.Type, arguments[0]) {
			return fmt.Errorf("direct PE propagation requires a typed Option or Result")
		}
		return validateKIRDirectPEExpr(arena, expression.Operand, false, functions)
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
		case "builtin:json_object_keys":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Array[String]" || failure != "String" {
				return fmt.Errorf("direct PE json_object_keys requires one Json and returns Result[Array[String],String]")
			}
			value, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || value == nil || value.Type != "Json" {
				return fmt.Errorf("direct PE json_object_keys requires one Json and returns Result[Array[String],String]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:json_object_keys_allowed":
			if len(expression.Args) != 2 || expression.Type != "Bool" {
				return fmt.Errorf("direct PE json_object_keys_allowed requires Json and String and returns Bool")
			}
			value, valueErr := kirPEExpressionAt(arena, expression.Args[0])
			fields, fieldsErr := kirPEExpressionAt(arena, expression.Args[1])
			if valueErr != nil || value == nil || value.Type != "Json" || fieldsErr != nil || fields == nil || fields.Type != "String" {
				return fmt.Errorf("direct PE json_object_keys_allowed requires Json and String and returns Bool")
			}
			if err := validateKIRDirectPEExpr(arena, expression.Args[0], false, functions); err != nil {
				return err
			}
			return validateKIRDirectPEExpr(arena, expression.Args[1], false, functions)
		case "builtin:json_object_fields_empty_except":
			if len(expression.Args) != 4 || expression.Type != "Bool" {
				return fmt.Errorf("direct PE json_object_fields_empty_except requires Json and three String values and returns Bool")
			}
			for index, expected := range []string{"Json", "String", "String", "String"} {
				argument, argumentErr := kirPEExpressionAt(arena, expression.Args[index])
				if argumentErr != nil || argument == nil || argument.Type != expected {
					return fmt.Errorf("direct PE json_object_fields_empty_except requires Json and three String values and returns Bool")
				}
				if err := validateKIRDirectPEExpr(arena, expression.Args[index], false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:json_stringify":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("direct PE json_stringify requires one Json and returns String")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Json" {
				return fmt.Errorf("direct PE json_stringify requires one Json and returns String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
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
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE fs_temp_file requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:crypto_random_bytes":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Bytes" || failure != "String" {
				return fmt.Errorf("direct PE crypto_random_bytes requires Int and returns Result[Bytes,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Int" {
				return fmt.Errorf("direct PE crypto_random_bytes requires Int")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_temp_dir":
			if len(expression.Args) != 0 || expression.Type != "String" {
				return fmt.Errorf("direct PE fs_temp_dir takes no arguments and returns String")
			}
			return nil
		case "builtin:fs_absolute_path":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "String" || failure != "String" {
				return fmt.Errorf("direct PE fs_absolute_path requires a path and returns Result[String,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE fs_absolute_path requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_remove_dir_all":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Nil" || failure != "String" {
				return fmt.Errorf("direct PE directory removal requires a path and returns Result[Nil,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE directory removal requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_read_dir":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Array[String]" || failure != "String" {
				return fmt.Errorf("direct PE directory listing requires a path and returns Result[Array[String],String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE directory listing requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_write_text", "builtin:fs_write_bytes", "builtin:fs_copy_file":
			secondType := "String"
			if expression.CallTarget == "builtin:fs_write_bytes" {
				secondType = "Bytes"
			}
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 2 || !ok || success != "Nil" || failure != "String" {
				return fmt.Errorf("direct PE file write or copy requires two arguments and returns Result[Nil,String]")
			}
			for index, ref := range expression.Args {
				want := "String"
				if index == 1 {
					want = secondType
				}
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != want {
					return fmt.Errorf("direct PE file write or copy requires %s", want)
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:fs_remove_file", "builtin:fs_move_file":
			count := 1
			if expression.CallTarget == "builtin:fs_move_file" {
				count = 2
			}
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != count || !ok || success != "Nil" || failure != "String" {
				return fmt.Errorf("direct PE file removal or move requires paths and returns Result[Nil,String]")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "String" {
					return fmt.Errorf("direct PE file removal or move requires String paths")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:fs_create_dir", "builtin:fs_create_dir_all":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Nil" || failure != "String" {
				return fmt.Errorf("direct PE directory creation requires a path and returns Result[Nil,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE directory creation requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_read_text", "builtin:fs_read_bytes":
			valueType := "String"
			if expression.CallTarget == "builtin:fs_read_bytes" {
				valueType = "Bytes"
			}
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != valueType || failure != "String" {
				return fmt.Errorf("direct PE file read requires a path and returns Result[%s,String]", valueType)
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE file read requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:process_args":
			if len(expression.Args) != 0 || expression.Type != "Array[String]" {
				return fmt.Errorf("direct PE process_args returns Array[String] and takes no arguments")
			}
			return nil
		case "builtin:process_run":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 2 || !ok || success != "Int" || failure != "String" {
				return fmt.Errorf("direct PE process_run requires String and Array[String] and returns Result[Int,String]")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				want := "String"
				if index == 1 {
					want = "Array[String]"
				}
				if err != nil || argument == nil || argument.Type != want {
					return fmt.Errorf("direct PE process_run argument %d requires %s", index+1, want)
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:fs_is_file", "builtin:fs_is_dir", "builtin:fs_exists", "builtin:fs_file_size", "builtin:fs_file_modified_time":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE filesystem metadata requires one path")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE filesystem metadata requires String")
			}
			if expression.CallTarget == "builtin:fs_is_file" || expression.CallTarget == "builtin:fs_is_dir" || expression.CallTarget == "builtin:fs_exists" {
				if expression.Type != "Bool" {
					return fmt.Errorf("direct PE filesystem predicate requires Bool")
				}
			} else {
				success, failure, ok := directPEResultElementTypes(expression.Type)
				if !ok || success != "Int" || failure != "String" {
					return fmt.Errorf("direct PE filesystem metadata requires Result[Int,String]")
				}
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:env_get":
			result, ok := directPEOptionElementType(expression.Type)
			if len(expression.Args) != 1 || !ok || result != "String" {
				return fmt.Errorf("direct PE env_get requires String and returns Option[String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE env_get requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:fs_join_path":
			if len(expression.Args) != 2 || expression.Type != "String" {
				return fmt.Errorf("direct PE fs_join_path requires String and Array[String]")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				want := []string{"String", "Array[String]"}[index]
				if err != nil || argument == nil || argument.Type != want {
					return fmt.Errorf("direct PE fs_join_path has incompatible types")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:poly_register", "builtin:poly_reorder", "builtin:poly_dispatch":
			want := []string{"String", "String"}
			resultType := "Nil"
			if expression.CallTarget == "builtin:poly_register" {
				want = append(want, "Int")
			}
			if expression.CallTarget == "builtin:poly_reorder" {
				want = append(want, "String")
			}
			if expression.CallTarget == "builtin:poly_dispatch" {
				resultType = "String"
			}
			value, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != len(want) || !ok || value != resultType || failure != "String" {
				return fmt.Errorf("direct PE polymorphic dispatch has incompatible types")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != want[index] {
					return fmt.Errorf("direct PE polymorphic dispatch requires %s", want[index])
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:datetime_now":
			if len(expression.Args) != 0 || expression.Type != "String" {
				return fmt.Errorf("direct PE datetime_now requires no arguments and returns String")
			}
			return nil
		case "builtin:datetime_unix_ms":
			if len(expression.Args) != 0 || expression.Type != "Int" {
				return fmt.Errorf("direct PE datetime_unix_ms requires no arguments and returns Int")
			}
			return nil
		case "builtin:sleep_ms":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE sleep_ms requires one Int")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			value, failure, ok := directPEResultElementTypes(expression.Type)
			if err != nil || argument == nil || argument.Type != "Int" || !ok || value != "Nil" || failure != "String" {
				return fmt.Errorf("direct PE sleep_ms has incompatible types")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:yield_now":
			if len(expression.Args) != 0 || expression.Type != "Nil" {
				return fmt.Errorf("direct PE yield_now requires no arguments and returns Nil")
			}
			return nil
		case "builtin:thread_spawn", "builtin:task_group", "builtin:task_spawn", "builtin:task_group_cancel", "builtin:task_group_wait", "builtin:await", "builtin:await_timeout":
			return validateKIRDirectPEConcurrencyBuiltin(arena, expression, functions)
		case "builtin:shared_new", "builtin:shared_read", "builtin:shared_write", "builtin:shared_swap":
			argumentTypes := make([]string, len(expression.Args))
			for index, reference := range expression.Args {
				argument, err := kirPEExpressionAt(arena, reference)
				if err != nil || argument == nil {
					return fmt.Errorf("direct PE %s has an invalid argument", expression.CallTarget)
				}
				argumentTypes[index] = argument.Type
				if err := validateKIRDirectPEExpr(arena, reference, false, functions); err != nil {
					return err
				}
			}
			name := strings.TrimPrefix(expression.CallTarget, "builtin:")
			if !directKIRSharedBuiltinSignature(name, expression.Type, argumentTypes) {
				return fmt.Errorf("direct PE %s has incompatible types", name)
			}
			return nil
		case "builtin:actor_channel", "builtin:actor_channel_with_capacity", "builtin:actor_send", "builtin:actor_try_receive", "builtin:actor_receive_timeout", "builtin:actor_close":
			argumentTypes := make([]string, len(expression.Args))
			for index, reference := range expression.Args {
				argument, err := kirPEExpressionAt(arena, reference)
				if err != nil || argument == nil {
					return fmt.Errorf("direct PE %s has an invalid argument", expression.CallTarget)
				}
				argumentTypes[index] = argument.Type
				if err := validateKIRDirectPEExpr(arena, reference, false, functions); err != nil {
					return err
				}
			}
			name := strings.TrimPrefix(expression.CallTarget, "builtin:")
			if !directKIRActorBuiltinSignature(name, expression.Type, argumentTypes) {
				return fmt.Errorf("direct PE %s has incompatible types", name)
			}
			return nil
		case "builtin:array_pop":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE array_pop requires one array")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE array_pop requires an array")
			}
			element, array := directPEArrayElementType(argument.Type)
			result, option := directPEOptionElementType(expression.Type)
			if !array || !option || element != result {
				return fmt.Errorf("direct PE array_pop requires a matching scalar Option")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:array_slice_range":
			if len(expression.Args) != 3 {
				return fmt.Errorf("direct PE array_slice_range requires an array and two Int indices")
			}
			array, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || array == nil || array.Type != expression.Type {
				return fmt.Errorf("direct PE array_slice_range requires a matching scalar array")
			}
			if _, ok := directPEArrayElementType(array.Type); !ok {
				return fmt.Errorf("direct PE array_slice_range requires a scalar array")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || index > 0 && argument.Type != "Int" {
					return fmt.Errorf("direct PE array_slice_range requires Int indices")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_zip":
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE array_zip requires two arrays")
			}
			left, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || left == nil {
				return fmt.Errorf("direct PE array_zip is missing its first array")
			}
			if _, ok := directPEArrayElementType(left.Type); !ok || expression.Type != "Array["+left.Type+"]" {
				return fmt.Errorf("direct PE array_zip requires matching arrays")
			}
			for _, ref := range expression.Args {
				arg, err := kirPEExpressionAt(arena, ref)
				if err != nil || arg == nil || arg.Type != left.Type {
					return fmt.Errorf("direct PE array_zip requires matching arrays")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:string_format":
			if len(expression.Args) != 2 || expression.Type != "String" {
				return fmt.Errorf("direct PE string_format requires a String and Array[String]")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != []string{"String", "Array[String]"}[index] {
					return fmt.Errorf("direct PE string_format requires a String and Array[String]")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:string_pad_start", "builtin:string_pad_end":
			if len(expression.Args) != 3 || expression.Type != "Result[String,String]" && expression.Type != "Result[String, String]" {
				return fmt.Errorf("direct PE string padding requires String, Int, String")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != []string{"String", "Int", "String"}[index] {
					return fmt.Errorf("direct PE string padding requires String, Int, String")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:string_to_upper", "builtin:string_to_lower":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("direct PE case conversion requires one String")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE case conversion requires one String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:replace":
			if len(expression.Args) != 3 || expression.Type != "String" {
				return fmt.Errorf("direct PE replace requires three Strings")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "String" {
					return fmt.Errorf("direct PE replace requires three Strings")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:split":
			if len(expression.Args) != 2 || expression.Type != "Array[String]" {
				return fmt.Errorf("direct PE split requires two Strings and returns Array[String]")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "String" {
					return fmt.Errorf("direct PE split requires two Strings")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:trim":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("direct PE trim requires String and returns String")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE trim requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:string_lines":
			if len(expression.Args) != 1 || expression.Type != "Array[String]" {
				return fmt.Errorf("direct PE string_lines requires String and returns Array[String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE string_lines requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:string_chars":
			if len(expression.Args) != 1 || expression.Type != "Array[String]" {
				return fmt.Errorf("direct PE string_chars requires String and returns Array[String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE string_chars requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:codepoints":
			if len(expression.Args) != 1 || expression.Type != "Array[Int]" {
				return fmt.Errorf("direct PE codepoints requires String and returns Array[Int]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE codepoints requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:byte_at":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 2 || !ok || success != "Int" || failure != "String" {
				return fmt.Errorf("direct PE byte_at requires String and Int and returns Result[Int,String]")
			}
			for index, expected := range []string{"String", "Int"} {
				argument, err := kirPEExpressionAt(arena, expression.Args[index])
				if err != nil || argument == nil || argument.Type != expected {
					return fmt.Errorf("direct PE byte_at requires String and Int")
				}
				if err := validateKIRDirectPEExpr(arena, expression.Args[index], false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:string_index_of":
			result, ok := directPEOptionElementType(expression.Type)
			if len(expression.Args) != 2 || !ok || result != "Int" {
				return fmt.Errorf("direct PE string_index_of requires two Strings and returns Option[Int]")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "String" {
					return fmt.Errorf("direct PE string_index_of requires two Strings")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:substring", "builtin:string_slice":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 3 || !ok || success != "String" || failure != "String" {
				return fmt.Errorf("direct PE string slicing requires String, Int, Int and returns Result[String,String]")
			}
			for index, expected := range []string{"String", "Int", "Int"} {
				argument, err := kirPEExpressionAt(arena, expression.Args[index])
				if err != nil || argument == nil || argument.Type != expected {
					return fmt.Errorf("direct PE string_slice requires String, Int, Int")
				}
				if err := validateKIRDirectPEExpr(arena, expression.Args[index], false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:string_repeat":
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE string_repeat requires String and Int")
			}
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if !ok || success != "String" || failure != "String" {
				return fmt.Errorf("direct PE string_repeat requires Result[String,String]")
			}
			for index, expected := range []string{"String", "Int"} {
				argument, err := kirPEExpressionAt(arena, expression.Args[index])
				if err != nil || argument == nil || argument.Type != expected {
					return fmt.Errorf("direct PE string_repeat requires String and Int")
				}
				if err := validateKIRDirectPEExpr(arena, expression.Args[index], false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:crypto_aes_gcm_encrypt", "builtin:crypto_aes_gcm_decrypt":
			if len(expression.Args) != 3 {
				return fmt.Errorf("direct PE AES-GCM requires three Bytes arguments")
			}
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if !ok || success != "Bytes" || failure != "String" {
				return fmt.Errorf("direct PE AES-GCM requires Result[Bytes,String]")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "Bytes" {
					return fmt.Errorf("direct PE AES-GCM requires three Bytes arguments")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:crypto_sha384", "builtin:crypto_sha512", "builtin:crypto_md5", "builtin:crypto_sha1", "builtin:crypto_sha256", "builtin:crypto_hmac_sha256", "builtin:crypto_hkdf_sha256", "builtin:crypto_pbkdf2_sha256":
			expected := []string{"Bytes"}
			if expression.CallTarget == "builtin:crypto_hmac_sha256" {
				expected = []string{"Bytes", "Bytes"}
			}
			if expression.CallTarget == "builtin:crypto_hkdf_sha256" {
				expected = []string{"Bytes", "Bytes", "Bytes", "Int"}
			}
			if expression.CallTarget == "builtin:crypto_pbkdf2_sha256" {
				expected = []string{"Bytes", "Bytes", "Int", "Int"}
			}
			if len(expression.Args) != len(expected) {
				return fmt.Errorf("direct PE crypto argument count mismatch")
			}
			if expression.CallTarget == "builtin:crypto_hkdf_sha256" || expression.CallTarget == "builtin:crypto_pbkdf2_sha256" {
				success, failure, ok := directPEResultElementTypes(expression.Type)
				if !ok || success != "Bytes" || failure != "String" {
					return fmt.Errorf("direct PE key derivation requires Result[Bytes,String]")
				}
			} else if expression.Type != "Bytes" {
				return fmt.Errorf("direct PE crypto requires Bytes result")
			}
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != expected[index] {
					return fmt.Errorf("direct PE crypto requires %s", expected[index])
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:crypto_xor", "builtin:crypto_constant_time_equal":
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE byte crypto requires two Bytes arguments")
			}
			if expression.CallTarget == "builtin:crypto_xor" {
				success, failure, ok := directPEResultElementTypes(expression.Type)
				if !ok || success != "Bytes" || failure != "String" {
					return fmt.Errorf("direct PE crypto_xor requires Result[Bytes,String]")
				}
			} else if expression.Type != "Bool" {
				return fmt.Errorf("direct PE byte comparison requires Bool")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "Bytes" {
					return fmt.Errorf("direct PE byte crypto requires Bytes")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_join":
			if len(expression.Args) != 2 || expression.Type != "String" {
				return fmt.Errorf("direct PE array_join requires Array[String] and String")
			}
			for index, expected := range []string{"Array[String]", "String"} {
				argument, err := kirPEExpressionAt(arena, expression.Args[index])
				if err != nil || argument == nil || argument.Type != expected {
					return fmt.Errorf("direct PE array_join requires Array[String] and String")
				}
				if err := validateKIRDirectPEExpr(arena, expression.Args[index], false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:hex_decode", "builtin:base64_decode", "builtin:base64url_decode":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if len(expression.Args) != 1 || !ok || success != "Bytes" || failure != "String" {
				return fmt.Errorf("direct PE hex_decode requires String and returns Result[Bytes,String]")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "String" {
				return fmt.Errorf("direct PE hex_decode requires String")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:hex_encode", "builtin:base64_encode", "builtin:base64url_encode":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("direct PE byte encoding requires Bytes and returns String")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Bytes" {
				return fmt.Errorf("direct PE byte encoding requires Bytes")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:string_to_bytes", "builtin:bytes_to_string", "builtin:bytes", "builtin:bytes_from_u8", "builtin:u8_array":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE byte conversion requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE byte conversion is missing its argument")
			}
			input, output := "", ""
			switch expression.CallTarget {
			case "builtin:string_to_bytes":
				input, output = "String", "Bytes"
			case "builtin:bytes_to_string":
				input, output = "Bytes", "String"
			case "builtin:bytes":
				input, output = "Array[Int]", "Bytes"
			case "builtin:bytes_from_u8":
				input, output = "Array[UInt8]", "Bytes"
			case "builtin:u8_array":
				input, output = "Bytes", "Array[UInt8]"
			}
			if argument.Type != input || expression.Type != output {
				return fmt.Errorf("direct PE byte conversion has mismatched types")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:array_sort":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE array_sort requires one array")
			}
			array, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || array == nil || array.Type != expression.Type {
				return fmt.Errorf("direct PE array_sort requires a matching array")
			}
			element, ok := directPEArrayElementType(array.Type)
			if !ok || !(element == "Int" || element == "Float" || element == "String" || directIntegerNumericType(element)) {
				return fmt.Errorf("direct PE array_sort requires an Int, UInt, Float, or String array")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:array_set":
			if len(expression.Args) != 3 {
				return fmt.Errorf("direct PE array_set requires an array, index, and value")
			}
			array, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || array == nil {
				return fmt.Errorf("direct PE array_set requires a scalar array")
			}
			element, arrayOK := directPEArrayElementType(array.Type)
			success, failure, resultOK := directPEResultElementTypes(expression.Type)
			if !arrayOK || !resultOK || success != array.Type || failure != "String" {
				return fmt.Errorf("direct PE array_set requires a matching Result")
			}
			for index, argument := range expression.Args {
				checked, err := kirPEExpressionAt(arena, argument)
				want := []string{array.Type, "Int", element}[index]
				if err != nil || checked == nil || checked.Type != want {
					return fmt.Errorf("direct PE array_set has mismatched arguments")
				}
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_contains", "builtin:array_index_of":
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE array search requires an array and a value")
			}
			array, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || array == nil {
				return fmt.Errorf("direct PE array search requires a scalar array")
			}
			element, ok := directPEArrayElementType(array.Type)
			value, err := kirPEExpressionAt(arena, expression.Args[1])
			if !ok || err != nil || value == nil || value.Type != element ||
				(expression.CallTarget == "builtin:array_contains" && expression.Type != "Bool") ||
				(expression.CallTarget == "builtin:array_index_of" && expression.Type != "Option[Int]") {
				return fmt.Errorf("direct PE array search requires matching scalar types")
			}
			for _, argument := range expression.Args {
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:ok", "builtin:err":
			success, failure, ok := directPEResultElementTypes(expression.Type)
			if !ok || len(expression.Args) != 1 {
				return fmt.Errorf("direct PE Result construction requires a scalar payload")
			}
			want := success
			if expression.CallTarget == "builtin:err" {
				want = failure
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != want {
				return fmt.Errorf("direct PE Result construction requires a matching payload")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:is_ok", "builtin:is_err", "builtin:result_error", "builtin:result_unwrap":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE Result inspection requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE Result inspection requires a Result")
			}
			success, failure, ok := directPEResultElementTypes(argument.Type)
			if !ok {
				return fmt.Errorf("direct PE Result inspection requires scalar payloads")
			}
			switch expression.CallTarget {
			case "builtin:is_ok", "builtin:is_err":
				ok = expression.Type == "Bool"
			case "builtin:result_unwrap":
				ok = expression.Type == success
			case "builtin:result_error":
				element, option := directPEOptionElementType(expression.Type)
				ok = option && element == failure
			}
			if !ok {
				return fmt.Errorf("direct PE Result inspection has mismatched types")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:some", "builtin:none":
			element, ok := directPEOptionElementType(expression.Type)
			want := 1
			if expression.CallTarget == "builtin:none" {
				want = 0
			}
			if !ok || len(expression.Args) != want {
				return fmt.Errorf("direct PE Option construction requires a scalar payload")
			}
			if want == 1 {
				argument, err := kirPEExpressionAt(arena, expression.Args[0])
				if err != nil || argument == nil || argument.Type != element {
					return fmt.Errorf("direct PE some requires a matching scalar payload")
				}
				return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
			}
			return nil
		case "builtin:is_some", "builtin:is_none", "builtin:unwrap_or":
			want := 1
			if expression.CallTarget == "builtin:unwrap_or" {
				want = 2
			}
			if len(expression.Args) != want {
				return fmt.Errorf("direct PE Option inspection has invalid argument count")
			}
			option, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || option == nil {
				return fmt.Errorf("direct PE Option inspection requires an Option")
			}
			element, ok := directPEOptionElementType(option.Type)
			if !ok || want == 1 && expression.Type != "Bool" || want == 2 && expression.Type != element {
				return fmt.Errorf("direct PE Option inspection has mismatched types")
			}
			if want == 2 {
				fallback, err := kirPEExpressionAt(arena, expression.Args[1])
				if err != nil || fallback == nil || fallback.Type != element {
					return fmt.Errorf("direct PE unwrap_or requires a matching fallback")
				}
			}
			for _, argument := range expression.Args {
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_get", "builtin:array_min", "builtin:array_max":
			want := 1
			if expression.CallTarget == "builtin:array_get" {
				want = 2
			}
			if len(expression.Args) != want {
				return fmt.Errorf("direct PE array lookup or extremum has invalid argument count")
			}
			array, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || array == nil {
				return fmt.Errorf("direct PE array lookup or extremum requires an array")
			}
			element, ok := directPEArrayElementType(array.Type)
			result, resultOK := directPEOptionElementType(expression.Type)
			if !ok || !resultOK || result != element || want == 1 && element != "Int" {
				return fmt.Errorf("direct PE array lookup or extremum requires matching scalar types")
			}
			if want == 2 {
				index, err := kirPEExpressionAt(arena, expression.Args[1])
				if err != nil || index == nil || index.Type != "Int" {
					return fmt.Errorf("direct PE array_get requires an Int index")
				}
			}
			for _, argument := range expression.Args {
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:set_contains", "builtin:set_insert", "builtin:set_remove", "builtin:set_len", "builtin:set_to_array":
			if len(expression.Args) == 0 {
				return fmt.Errorf("direct PE set operation is missing its set")
			}
			set, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || set == nil {
				return fmt.Errorf("direct PE set operation is missing its set")
			}
			element, ok := directPESetElementType(set.Type)
			wantArgs, result := 2, set.Type
			switch expression.CallTarget {
			case "builtin:set_contains":
				result = "Bool"
			case "builtin:set_len":
				wantArgs, result = 1, "Int"
			case "builtin:set_to_array":
				wantArgs, result = 1, "Array["+element+"]"
			}
			if !ok || len(expression.Args) != wantArgs || expression.Type != result {
				return fmt.Errorf("direct PE set operation has incompatible types")
			}
			for index, ref := range expression.Args {
				arg, err := kirPEExpressionAt(arena, ref)
				if err != nil || arg == nil || index == 1 && arg.Type != element {
					return fmt.Errorf("direct PE set operation has an incompatible argument")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:map_get", "builtin:map_contains_key", "builtin:map_insert", "builtin:map_remove":
			want := 2
			if expression.CallTarget == "builtin:map_insert" {
				want = 3
			}
			if len(expression.Args) != want {
				return fmt.Errorf("direct PE map operation has an invalid argument count")
			}
			mapExpr, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || mapExpr == nil {
				return fmt.Errorf("direct PE map operation is missing its map")
			}
			key, value, ok := directPEMapTypes(mapExpr.Type)
			if !ok {
				return fmt.Errorf("direct PE map operation requires scalar keys and values")
			}
			result := mapExpr.Type
			switch expression.CallTarget {
			case "builtin:map_get":
				result = "Option[" + value + "]"
			case "builtin:map_contains_key":
				result = "Bool"
			}
			if expression.Type != result {
				return fmt.Errorf("direct PE map operation has an incompatible result")
			}
			for index, ref := range expression.Args {
				arg, err := kirPEExpressionAt(arena, ref)
				expected := []string{mapExpr.Type, key, value}[index]
				if err != nil || arg == nil || arg.Type != expected {
					return fmt.Errorf("direct PE map operation has an incompatible argument")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:map_keys", "builtin:map_values":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE map projection requires one map")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE map projection is missing its map")
			}
			key, value, ok := directPEMapTypes(argument.Type)
			element, array := directPEArrayElementType(expression.Type)
			want := key
			if expression.CallTarget == "builtin:map_values" {
				want = value
			}
			if !ok || !array || element != want {
				return fmt.Errorf("direct PE map projection has incompatible types")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:bool":
			if len(expression.Args) != 1 || expression.Type != "Bool" {
				return fmt.Errorf("direct PE bool requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil {
				return fmt.Errorf("direct PE bool is missing its argument")
			}
			_, array := directPEArrayElementType(argument.Type)
			_, option := directPEOptionElementType(argument.Type)
			_, _, result := directPEResultElementTypes(argument.Type)
			_, _, mapping := directPEMapTypes(argument.Type)
			_, set := directPESetElementType(argument.Type)
			if !directIntegerNumericType(argument.Type) && argument.Type != "Float" && argument.Type != "Bool" && argument.Type != "String" && argument.Type != "Bytes" && !array && !option && !result && !mapping && !set {
				return fmt.Errorf("direct PE bool does not support %s", argument.Type)
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:int":
			if len(expression.Args) != 1 || expression.Type != "Int" {
				return fmt.Errorf("direct PE int requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || !(directIntegerNumericType(argument.Type) || argument.Type == "Float" || argument.Type == "Bool" || argument.Type == "String") {
				return fmt.Errorf("direct PE int requires a numeric, Bool, or String argument")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:float", "builtin:sqrt":
			if len(expression.Args) != 1 || expression.Type != "Float" {
				return fmt.Errorf("direct PE float/sqrt requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || (argument.Type != "Int" && argument.Type != "Float") {
				return fmt.Errorf("direct PE float/sqrt requires an Int or Float")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:log", "builtin:log10", "builtin:log2", "builtin:exp", "builtin:sin", "builtin:cos", "builtin:tan":
			if len(expression.Args) != 1 || expression.Type != "Float" {
				return fmt.Errorf("direct PE logarithm requires one Float")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || argument.Type != "Float" {
				return fmt.Errorf("direct PE logarithm requires Float")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:atan", "builtin:atan2", "builtin:pow":
			want := 1
			if expression.CallTarget == "builtin:atan2" || expression.CallTarget == "builtin:pow" {
				want = 2
			}
			if len(expression.Args) != want || expression.Type != "Float" {
				return fmt.Errorf("direct PE arctangent has invalid signature")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != "Float" {
					return fmt.Errorf("direct PE arctangent requires Float arguments")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:floor", "builtin:ceil", "builtin:round", "builtin:trunc", "builtin:is_nan", "builtin:is_finite":
			if len(expression.Args) != 1 {
				return fmt.Errorf("direct PE Float operation requires one argument")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			want := "Int"
			if expression.CallTarget == "builtin:is_nan" || expression.CallTarget == "builtin:is_finite" {
				want = "Bool"
			}
			if err != nil || argument == nil || argument.Type != "Float" || expression.Type != want {
				return fmt.Errorf("direct PE Float operation has incompatible types")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:assert", "builtin:assert_eq":
			want := 1
			if expression.CallTarget == "builtin:assert_eq" {
				want = 2
			}
			if len(expression.Args) != want || expression.Type != "Nil" {
				return fmt.Errorf("direct PE assertion has invalid signature")
			}
			var firstType string
			for index, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil {
					return fmt.Errorf("direct PE assertion has a missing argument")
				}
				if index == 0 {
					firstType = argument.Type
				}
				if argument.Type != firstType || (want == 1 && firstType != "Bool") ||
					(want == 2 && !(directIntegerNumericType(firstType) || firstType == "Bool" || firstType == "String")) {
					return fmt.Errorf("direct PE assertion requires matching scalar values")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:contains", "builtin:starts_with", "builtin:ends_with":
			if len(expression.Args) != 2 || expression.Type != "Bool" {
				return fmt.Errorf("direct PE string predicates require two Strings and return Bool")
			}
			for _, argument := range expression.Args {
				checked, err := kirPEExpressionAt(arena, argument)
				if err != nil || checked == nil || checked.Type != "String" {
					return fmt.Errorf("direct PE string predicates require two Strings")
				}
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:sign":
			if len(expression.Args) != 1 || expression.Type != "Int" {
				return fmt.Errorf("direct PE sign requires one Int result")
			}
			argument, err := kirPEExpressionAt(arena, expression.Args[0])
			if err != nil || argument == nil || (argument.Type != "Int" && argument.Type != "Float") {
				return fmt.Errorf("direct PE sign requires Int or Float")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:clamp":
			if len(expression.Args) != 3 || (expression.Type != "Int" && expression.Type != "Float") {
				return fmt.Errorf("direct PE clamp requires three matching Int or Float operands")
			}
			for _, ref := range expression.Args {
				argument, err := kirPEExpressionAt(arena, ref)
				if err != nil || argument == nil || argument.Type != expression.Type {
					return fmt.Errorf("direct PE clamp requires three matching Int or Float operands")
				}
				if err := validateKIRDirectPEExpr(arena, ref, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:abs", "builtin:min", "builtin:max":
			want := 2
			if expression.CallTarget == "builtin:abs" {
				want = 1
			}
			if len(expression.Args) != want || !(directIntegerNumericType(expression.Type) || expression.Type == "Float") {
				return fmt.Errorf("direct PE abs/min/max requires matching numeric operands")
			}
			for _, argument := range expression.Args {
				checked, err := kirPEExpressionAt(arena, argument)
				if err != nil || checked == nil || checked.Type != expression.Type {
					return fmt.Errorf("direct PE abs/min/max requires matching numeric operands")
				}
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:len":
			if len(expression.Args) != 1 || !expression.Args[0].Present || expression.Type != "Int" {
				return fmt.Errorf("direct PE len requires one String, Bytes, Array, Map or Set")
			}
			argumentType := arena.Expressions[expression.Args[0].Index].Value.Type
			if _, ok := directPELenKind(argumentType); !ok {
				return fmt.Errorf("direct PE len supports String, Bytes, arrays, maps and sets")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:array_sum":
			if len(expression.Args) != 1 || !expression.Args[0].Present || expression.Type != "Int" || arena.Expressions[expression.Args[0].Index].Value.Type != "Array[Int]" {
				return fmt.Errorf("direct PE array_sum requires Array[Int]")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:array_push", "builtin:array_concat", "builtin:array_indices":
			wantArgs := 2
			if expression.CallTarget == "builtin:array_indices" {
				wantArgs = 1
			}
			if len(expression.Args) != wantArgs || !expression.Args[0].Present {
				return fmt.Errorf("direct PE array composition requires a scalar array")
			}
			arrayType := arena.Expressions[expression.Args[0].Index].Value.Type
			elementType, ok := directPEArrayElementType(arrayType)
			if !ok {
				return fmt.Errorf("direct PE array composition requires a scalar array")
			}
			if expression.CallTarget == "builtin:array_indices" {
				if expression.Type != "Array[Int]" {
					return fmt.Errorf("direct PE array_indices must return Array[Int]")
				}
			} else {
				if !expression.Args[1].Present || expression.Type != arrayType {
					return fmt.Errorf("direct PE array composition requires matching types")
				}
				wantType := elementType
				if expression.CallTarget == "builtin:array_concat" {
					wantType = arrayType
				}
				if arena.Expressions[expression.Args[1].Index].Value.Type != wantType {
					return fmt.Errorf("direct PE array composition requires matching types")
				}
			}
			for _, argument := range expression.Args {
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_slice", "builtin:array_take", "builtin:array_drop":
			wantArgs := 2
			if expression.CallTarget == "builtin:array_slice" {
				wantArgs = 3
			}
			if len(expression.Args) != wantArgs || !expression.Args[0].Present {
				return fmt.Errorf("direct PE array slicing requires a scalar array and Int bounds")
			}
			arrayType := arena.Expressions[expression.Args[0].Index].Value.Type
			if _, ok := directPEArrayElementType(arrayType); !ok || expression.Type != arrayType {
				return fmt.Errorf("direct PE array slicing requires a matching scalar array")
			}
			for index, argument := range expression.Args {
				if !argument.Present || index > 0 && arena.Expressions[argument.Index].Value.Type != "Int" {
					return fmt.Errorf("direct PE array slicing requires Int bounds")
				}
				if err := validateKIRDirectPEExpr(arena, argument, false, functions); err != nil {
					return err
				}
			}
			return nil
		case "builtin:array_reverse":
			_, array := directPEArrayElementType(expression.Type)
			if len(expression.Args) != 1 || !expression.Args[0].Present || !array || arena.Expressions[expression.Args[0].Index].Value.Type != expression.Type {
				return fmt.Errorf("direct PE array_reverse requires a matching scalar array")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		case "builtin:u8", "builtin:u16", "builtin:u32", "builtin:u64":
			bits := uint8(0)
			switch expression.CallTarget {
			case "builtin:u8":
				bits = 8
			case "builtin:u16":
				bits = 16
			case "builtin:u32":
				bits = 32
			case "builtin:u64":
				bits = 64
			}
			if len(expression.Args) != 1 || expression.Type != fmt.Sprintf("UInt%d", bits) {
				return fmt.Errorf("conversion %s must have one argument and return UInt%d", expression.Name, bits)
			}
			argument := expression.Args[0]
			if !argument.Present || (arena.Expressions[argument.Index].Value.Type != "Int" && !strings.HasPrefix(arena.Expressions[argument.Index].Value.Type, "UInt")) {
				return fmt.Errorf("conversion %s requires an Int or UInt argument", expression.Name)
			}
			return validateKIRDirectPEExpr(arena, argument, false, functions)
		case "builtin:str":
			if len(expression.Args) != 1 || expression.Type != "String" {
				return fmt.Errorf("conversion str must have one argument and return String")
			}
			argument := expression.Args[0]
			if !argument.Present {
				return fmt.Errorf("direct PE str supports Int, UInt, Bool, and String values")
			}
			argumentType := arena.Expressions[argument.Index].Value.Type
			_, thread := directThreadElementType(argumentType)
			if argumentType != "Int" && argumentType != "Bool" && argumentType != "Nil" && argumentType != "String" && argumentType != "Bytes" && argumentType != "TaskGroup" && !thread && !strings.HasPrefix(argumentType, "UInt") && findKIREnum(kirMetadataFromArena(arena), argumentType) == nil {
				return fmt.Errorf("direct PE str supports Int, UInt, Bool, and String values")
			}
			return validateKIRDirectPEExpr(arena, argument, false, functions)
		case "builtin:print", "builtin:println":
			if !allowOutput || len(expression.Args) != 1 {
				return fmt.Errorf("only statement-form print(value) and println(value) are supported")
			}
			if !expression.Args[0].Present {
				return fmt.Errorf("direct PE print supports scalar and String values only")
			}
			argumentType := arena.Expressions[expression.Args[0].Index].Value.Type
			_, thread := directThreadElementType(argumentType)
			if !(directIntegerNumericType(argumentType) || argumentType == "Bool" || argumentType == "Nil" || argumentType == "String" || argumentType == "Bytes" || argumentType == "TaskGroup" || thread || findKIREnum(kirMetadataFromArena(arena), argumentType) != nil) {
				return fmt.Errorf("direct PE print supports scalar and String values only")
			}
			return validateKIRDirectPEExpr(arena, expression.Args[0], false, functions)
		default:
			return fmt.Errorf("builtin %q is not supported by the direct PE backend", expression.Name)
		}
	default:
		return fmt.Errorf("expression kind %s is not supported", expression.Kind)
	}
}

func collectKIRPEBindings(arena *KIRArena, statements MIRNodeRefList, params []MIRIndex, function string) (map[kirPEBindingID]machineSlot, int32, error) {
	slots := make(map[kirPEBindingID]machineSlot)
	var next int32
	for index, parameterIndex := range params {
		parameter, err := kirPEParameterAt(arena, parameterIndex)
		if err != nil {
			return nil, 0, err
		}
		binding, err := kirPEBindingAt(arena, parameter.Binding)
		if err != nil {
			return nil, 0, err
		}
		if binding == nil {
			return nil, 0, fmt.Errorf("parameter binding metadata is missing")
		}
		next += 8
		if _, duplicate := slots[kirPEBindingKey(binding)]; duplicate {
			return nil, 0, fmt.Errorf("function '%s' has duplicate parameter binding metadata", function)
		}
		slots[kirPEBindingKey(binding)] = machineSlot{offset: int32((index + 1) * 8), typ: kirPETypeInArena(parameter.Type, arena)}
	}
	if err := collectKIRPEBlock(arena, statements, []map[kirPEBindingID]bool{{}}, &next, slots); err != nil {
		return nil, 0, err
	}
	return slots, next, nil
}

func collectKIRPEBlock(arena *KIRArena, statements MIRNodeRefList, scopes []map[kirPEBindingID]bool, next *int32, slots map[kirPEBindingID]machineSlot) error {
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
			key := kirPEBindingKey(binding)
			current := scopes[len(scopes)-1]
			if _, duplicate := current[key]; duplicate {
				return fmt.Errorf("duplicate binding metadata for '%s'", statement.Name)
			}
			current[key] = true
			*next += 8
			slot := machineSlot{offset: *next, typ: kirPETypeInArena(binding.Type, arena)}
			slots[key] = slot
		case "if":
			if err := collectKIRPEBlock(arena, statement.Then, append(scopes, map[kirPEBindingID]bool{}), next, slots); err != nil {
				return err
			}
			if err := collectKIRPEBlock(arena, statement.Else, append(scopes, map[kirPEBindingID]bool{}), next, slots); err != nil {
				return err
			}
		case "while", "unsafe":
			if err := collectKIRPEBlock(arena, statement.Body, append(scopes, map[kirPEBindingID]bool{}), next, slots); err != nil {
				return err
			}
		case "for":
			if binding == nil {
				return fmt.Errorf("direct PE for loop has no binding")
			}
			key := kirPEBindingKey(binding)
			*next += 8
			slots[key] = machineSlot{offset: *next, typ: kirPETypeInArena(binding.Type, arena)}
			*next += 16 // iterator and index
			if err := collectKIRPEBlock(arena, statement.Body, append(scopes, map[kirPEBindingID]bool{key: true}), next, slots); err != nil {
				return err
			}
		case "match":
			arms, err := arena.indexList(arena.ArmRefs, statement.Arms)
			if err != nil {
				return err
			}
			for _, index := range arms {
				pattern, _, body, err := kirPEMatchArm(arena, index)
				if err != nil {
					return err
				}
				scope := map[kirPEBindingID]bool{}
				if pattern.ResolvedBinding != nil {
					key := kirPEBindingKey(pattern.ResolvedBinding)
					*next += 8
					slots[key] = machineSlot{offset: *next, typ: kirPETypeInArena(pattern.ResolvedBinding.Type, arena)}
					scope[key] = true
				}
				if err := collectKIRPEBlock(arena, body, append(scopes, scope), next, slots); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func collectKIRPEFunctions(arena *KIRArena, functions []*kirPEFunction) error {
	for _, entry := range functions {
		if entry == nil {
			return fmt.Errorf("function metadata is missing")
		}
		slots, next, err := collectKIRPEBindings(arena, entry.function.Body, entry.function.Params, entry.function.Name)
		if err != nil {
			return fmt.Errorf("function '%s': %w", entry.function.Name, err)
		}
		entry.slots, entry.nextSlot = slots, next
	}
	return nil
}

func kirPEBindingKey(binding *KIRBinding) kirPEBindingID {
	if binding == nil {
		return kirPEBindingID{}
	}
	return kirPEBindingID{name: binding.Name, source: binding.Source, line: binding.Line, column: binding.Column}
}

func kirPEType(name string) *Type {
	if typ, ok := machineScalarType(name); ok {
		return typ
	}
	return nil
}

func directPETypeNameInArena(name string, allowNil bool, arena *KIRArena) bool {
	metadata := kirMetadataFromArena(arena)
	if findKIREnum(metadata, name) != nil || directKIRStruct(metadata, name) != nil {
		return true
	}
	kind, arguments, composite := parseKIRContainerType(name)
	if composite {
		switch kind {
		case "Array", "Option", "Set", "Shared", "Actor", "Thread":
			return len(arguments) == 1 && directPETypeNameInArena(arguments[0], true, arena)
		case "Map", "Result":
			return len(arguments) == 2 && directPETypeNameInArena(arguments[0], true, arena) && directPETypeNameInArena(arguments[1], true, arena)
		}
	}
	return directPETypeName(name, allowNil)
}

func kirPETypeInArena(name string, arena *KIRArena) *Type {
	if findKIREnum(kirMetadataFromArena(arena), name) != nil {
		return TInt
	}
	if directKIRStruct(kirMetadataFromArena(arena), name) != nil {
		return &Type{Kind: TyStruct, Name: name}
	}
	return kirPEType(name)
}

func (lowerer *kirPEMachine) collectFunctionParameters(function *kirPEFunction) error {
	for _, parameterIndex := range function.function.Params {
		parameter, err := kirPEParameterAt(lowerer.arena, parameterIndex)
		if err != nil {
			return err
		}
		binding, err := kirPEBindingAt(lowerer.arena, parameter.Binding)
		if err != nil {
			return err
		}
		if binding == nil || function.slots[kirPEBindingKey(binding)].typ == nil {
			return fmt.Errorf("function '%s' has unsupported parameter binding metadata", function.function.Name)
		}
	}
	return nil
}

func (lowerer *kirPEMachine) emitEntry() error {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x55, 0x48, 0x89, 0xe5)
	frame := (int(lowerer.entry.nextSlot) + 160 + 15) &^ 15
	if frame > 0 {
		machine.code = append(machine.code, 0x48, 0x81, 0xec)
		var size [4]byte
		binary.LittleEndian.PutUint32(size[:], uint32(frame))
		machine.code = append(machine.code, size[:]...)
	}
	machine.bufferOffset = lowerer.entry.nextSlot + 1
	machine.emitOutputCounterInit(lowerer.entry.nextSlot + 32)
	machine.code = append(machine.code, 0x49, 0xc7, 0x47, 0x88, 0, 0, 0, 0)
	lowerer.current = lowerer.entry
	lowerer.scopes = []map[kirPEBindingID]machineSlot{{}}
	lowerer.loops = nil
	emitPEWallClockStart(machine, lowerer.maxWallTimeMS)
	if err := lowerer.emitWallClockCheck(); err != nil {
		return err
	}
	if err := lowerer.emitStatements(lowerer.program.entry, !lowerer.program.main.Present); err != nil {
		return err
	}
	if lowerer.program.main.Present {
		if err := lowerer.emitWallClockCheck(); err != nil {
			return err
		}
	}
	if err := machine.emitJump(machine.endLabel); err != nil {
		return err
	}
	machine.peFunctions = append(machine.peFunctions, peFunctionRange{begin: 0, end: len(machine.code), frame: uint32(frame)})
	return nil
}

func (lowerer *kirPEMachine) emitFunctions() error {
	machine := lowerer.machine
	for _, function := range lowerer.program.functions {
		if err := machine.bind(function.label); err != nil {
			return err
		}
		begin := len(machine.code)
		functionFrame := (int(function.nextSlot) + 72 + 15) &^ 15
		machine.code = append(machine.code, 0x55, 0x48, 0x89, 0xe5, 0x48, 0x81, 0xec)
		var size [4]byte
		binary.LittleEndian.PutUint32(size[:], uint32(functionFrame))
		machine.code = append(machine.code, size[:]...)
		lowerer.current = function
		lowerer.inFunction = true
		lowerer.loops = nil
		lowerer.scopes = []map[kirPEBindingID]machineSlot{{}}
		machine.bufferOffset = function.nextSlot + 9
		// R10 carries the explicit argument count for functions with defaults.
		countSlot := machineSlot{offset: function.nextSlot + 8}
		if function.defaultsFrom < len(function.function.Params) {
			machine.code = append(machine.code, 0x4c, 0x89, 0xd0) // mov rax, r10
			machine.emitStoreSlot(countSlot)
		}
		for index, parameterIndex := range function.function.Params {
			parameter, err := kirPEParameterAt(lowerer.arena, parameterIndex)
			if err != nil {
				return err
			}
			binding, err := kirPEBindingAt(lowerer.arena, parameter.Binding)
			if err != nil {
				return err
			}
			key := kirPEBindingKey(binding)
			slot, ok := function.slots[key]
			if !ok {
				return fmt.Errorf("function '%s' has no slot for parameter '%s'", function.function.Name, parameter.Name)
			}
			if index >= function.defaultsFrom {
				missing, done := machine.newLabel(), machine.newLabel()
				machine.emitLoadSlot(countSlot)
				machine.code = append(machine.code, 0x48, 0x83, 0xf8, byte(index)) // count <= index
				if err := machine.emitConditionalJump(0x86, missing); err != nil {
					return err
				}
				if err := machine.emitStoreArg(index, slot); err != nil {
					return err
				}
				if err := machine.emitJump(done); err != nil {
					return err
				}
				if err := machine.bind(missing); err != nil {
					return err
				}
				if err := lowerer.emitExpr(parameter.Default); err != nil {
					return fmt.Errorf("function '%s' default for '%s': %w", function.function.Name, parameter.Name, err)
				}
				machine.emitStoreSlot(slot)
				if err := machine.bind(done); err != nil {
					return err
				}
			} else if err := machine.emitStoreArg(index, slot); err != nil {
				return fmt.Errorf("function '%s': %w", function.function.Name, err)
			}
			lowerer.bindSlot(key, slot)
		}
		if err := lowerer.emitStatements(function.function.Body, false); err != nil {
			return fmt.Errorf("function '%s': %w", function.function.Name, err)
		}
		machine.emitFunctionEpilog()
		machine.peFunctions = append(machine.peFunctions, peFunctionRange{begin: begin, end: len(machine.code), frame: uint32(functionFrame)})
		lowerer.inFunction = false
	}
	return nil
}

func (lowerer *kirPEMachine) bindSlot(key kirPEBindingID, slot machineSlot) {
	if len(lowerer.scopes) == 0 {
		lowerer.scopes = append(lowerer.scopes, map[kirPEBindingID]machineSlot{})
	}
	lowerer.scopes[len(lowerer.scopes)-1][key] = slot
}

func (lowerer *kirPEMachine) lookupSlot(binding MIRRef) (machineSlot, bool) {
	metadata, err := kirPEBindingAt(lowerer.arena, binding)
	if err != nil || metadata == nil {
		return machineSlot{}, false
	}
	key := kirPEBindingKey(metadata)
	for scope := len(lowerer.scopes) - 1; scope >= 0; scope-- {
		if slot, ok := lowerer.scopes[scope][key]; ok {
			return slot, true
		}
	}
	return machineSlot{}, false
}

func (lowerer *kirPEMachine) emitScopedStatements(statements MIRNodeRefList) error {
	lowerer.scopes = append(lowerer.scopes, map[kirPEBindingID]machineSlot{})
	err := lowerer.emitStatements(statements, false)
	lowerer.scopes = lowerer.scopes[:len(lowerer.scopes)-1]
	return err
}

func (lowerer *kirPEMachine) emitStatements(statements MIRNodeRefList, topLevel bool) error {
	indexes, err := lowerer.arena.indexList(lowerer.arena.StatementRefs, statements)
	if err != nil {
		return err
	}
	for _, index := range indexes {
		statement, err := kirPEStatementAt(lowerer.arena, index)
		if err != nil {
			return err
		}
		if err := lowerer.emitWallClockCheck(); err != nil {
			return err
		}
		switch statement.Kind {
		case "let", "const":
			if err := lowerer.emitExpr(statement.Init); err != nil {
				return err
			}
			binding, err := kirPEBindingAt(lowerer.arena, statement.Binding)
			if err != nil {
				return err
			}
			slot, ok := lowerer.current.slots[kirPEBindingKey(binding)]
			if !ok {
				return fmt.Errorf("direct PE has no slot for binding '%s'", statement.Name)
			}
			lowerer.machine.emitStoreSlot(slot)
			lowerer.bindSlot(kirPEBindingKey(binding), slot)
		case "assign":
			if err := lowerer.emitExpr(statement.Value); err != nil {
				return err
			}
			target, err := kirPEExpressionAt(lowerer.arena, statement.Target)
			if err != nil {
				return err
			}
			slot, ok := lowerer.lookupSlot(target.Binding)
			if !ok {
				return fmt.Errorf("direct PE has no storage for binding '%s'", target.Name)
			}
			lowerer.machine.emitStoreSlot(slot)
		case "expr":
			expression, err := kirPEExpressionAt(lowerer.arena, statement.Expr)
			if err != nil {
				return err
			}
			if expression.CallTarget == "builtin:print" || expression.CallTarget == "builtin:println" {
				if err := lowerer.emitOutput(statement.Expr); err != nil {
					return err
				}
			} else if err := lowerer.emitExpr(statement.Expr); err != nil {
				return err
			}
		case "if":
			if err := lowerer.emitExpr(statement.Cond); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
			elseLabel, joinLabel := lowerer.machine.newLabel(), lowerer.machine.newLabel()
			if err := lowerer.machine.emitConditionalJump(0x84, elseLabel); err != nil {
				return err
			}
			if err := lowerer.emitScopedStatements(statement.Then); err != nil {
				return err
			}
			if statement.Else.Count != 0 {
				if err := lowerer.machine.emitJump(joinLabel); err != nil {
					return err
				}
				if err := lowerer.machine.bind(elseLabel); err != nil {
					return err
				}
				if err := lowerer.emitScopedStatements(statement.Else); err != nil {
					return err
				}
				if err := lowerer.machine.bind(joinLabel); err != nil {
					return err
				}
			} else if err := lowerer.machine.bind(elseLabel); err != nil {
				return err
			}
		case "match":
			if err := lowerer.emitMatch(statement); err != nil {
				return err
			}
		case "unsafe":
			if err := lowerer.emitScopedStatements(statement.Body); err != nil {
				return err
			}
		case "for":
			if err := lowerer.emitFor(statement); err != nil {
				return err
			}
		case "while":
			conditionLabel, endLabel := lowerer.machine.newLabel(), lowerer.machine.newLabel()
			if err := lowerer.machine.bind(conditionLabel); err != nil {
				return err
			}
			if err := lowerer.emitExpr(statement.Cond); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
			if err := lowerer.machine.emitConditionalJump(0x84, endLabel); err != nil {
				return err
			}
			lowerer.loops = append(lowerer.loops, machineLoop{breakLabel: endLabel, continueLabel: conditionLabel})
			if err := lowerer.emitScopedStatements(statement.Body); err != nil {
				return err
			}
			lowerer.loops = lowerer.loops[:len(lowerer.loops)-1]
			if err := lowerer.machine.emitJump(conditionLabel); err != nil {
				return err
			}
			if err := lowerer.machine.bind(endLabel); err != nil {
				return err
			}
		case "break":
			if len(lowerer.loops) == 0 {
				return fmt.Errorf("direct PE break is outside a loop")
			}
			if err := lowerer.machine.emitJump(lowerer.loops[len(lowerer.loops)-1].breakLabel); err != nil {
				return err
			}
		case "continue":
			if len(lowerer.loops) == 0 {
				return fmt.Errorf("direct PE continue is outside a loop")
			}
			if err := lowerer.machine.emitJump(lowerer.loops[len(lowerer.loops)-1].continueLabel); err != nil {
				return err
			}
		case "return":
			result, err := kirPEExpressionAt(lowerer.arena, statement.Return)
			if err != nil {
				return err
			}
			if result != nil && result.Kind != "nil" {
				returnValue := statement.Return
				if result.Kind == "propagate" {
					returnValue = result.Operand
				}
				if err := lowerer.emitExpr(returnValue); err != nil {
					return err
				}
			}
			if lowerer.inFunction {
				lowerer.machine.emitFunctionEpilog()
			} else if err := lowerer.machine.emitJump(lowerer.machine.endLabel); err != nil {
				return err
			}
		default:
			return fmt.Errorf("direct PE lowering does not support statement kind %s", statement.Kind)
		}
		if topLevel && statement.Kind != "return" {
			if err := lowerer.emitWallClockCheck(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (lowerer *kirPEMachine) emitOutput(ref MIRRef) error {
	expression, err := kirPEExpressionAt(lowerer.arena, ref)
	if err != nil {
		return err
	}
	if expression == nil {
		return fmt.Errorf("direct PE output is missing its call expression")
	}
	if len(expression.Args) != 1 {
		return fmt.Errorf("direct PE %s expects one argument", expression.Name)
	}
	argument := expression.Args[0]
	newline := expression.CallTarget == "builtin:println"
	argumentView, err := kirPEExpressionAt(lowerer.arena, argument)
	if err != nil {
		return err
	}
	if argumentView.Type == "Bytes" {
		if err := lowerer.emitStringConversion(argument); err != nil {
			return err
		}
		return lowerer.machine.emitStringOutput(newline)
	}
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	switch argumentView.Type {
	case "Nil":
		lowerer.machine.emitStringAddress("nil")
		return lowerer.machine.emitStringOutput(newline)
	case "String":
		return lowerer.machine.emitStringOutput(newline)
	case "Bool":
		return lowerer.emitBooleanOutput(newline)
	case "TaskGroup":
		lowerer.machine.emitStringAddress("<TaskGroup>")
		return lowerer.machine.emitStringOutput(newline)
	default:
		if _, thread := directThreadElementType(argumentView.Type); thread {
			lowerer.machine.emitStringAddress("<Thread>")
			return lowerer.machine.emitStringOutput(newline)
		}
		if declaration := findKIREnum(kirMetadataFromArena(lowerer.arena), argumentView.Type); declaration != nil {
			if err := lowerer.machine.emitEnumDisplay(declaration); err != nil {
				return err
			}
			return lowerer.machine.emitStringOutput(newline)
		}
		return lowerer.machine.emitInteger(strings.HasPrefix(argumentView.Type, "UInt"), newline)
	}
}

func (lowerer *kirPEMachine) emitBooleanOutput(newline bool) error {
	falseLabel, doneLabel := lowerer.machine.newLabel(), lowerer.machine.newLabel()
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
	if err := lowerer.machine.emitConditionalJump(0x84, falseLabel); err != nil {
		return err
	}
	lowerer.machine.emitStringAddress("true")
	if err := lowerer.machine.emitStringOutput(newline); err != nil {
		return err
	}
	if err := lowerer.machine.emitJump(doneLabel); err != nil {
		return err
	}
	if err := lowerer.machine.bind(falseLabel); err != nil {
		return err
	}
	lowerer.machine.emitStringAddress("false")
	if err := lowerer.machine.emitStringOutput(newline); err != nil {
		return err
	}
	return lowerer.machine.bind(doneLabel)
}

func (lowerer *kirPEMachine) emitStringConversion(ref MIRRef) error {
	argument, err := kirPEExpressionAt(lowerer.arena, ref)
	if err != nil {
		return err
	}
	if argument == nil {
		return fmt.Errorf("direct PE str is missing its value")
	}
	if err := lowerer.emitExpr(ref); err != nil {
		return err
	}
	switch argument.Type {
	case "Bytes":
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x00) // RAX = byte length
		if err := lowerer.machine.emitPEStringFromInteger(true); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xc1) // RCX = decimal length
		lowerer.machine.emitStringAddress("<Bytes:")
		if err := lowerer.machine.emitPEStringConcat(); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xc1) // preserve left string
		lowerer.machine.emitStringAddress(">")
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xc2, 0x48, 0x89, 0xc8, 0x48, 0x89, 0xd1)
		return lowerer.machine.emitPEStringConcat()
	case "Nil":
		lowerer.machine.emitStringAddress("nil")
		return nil
	case "String":
		return nil
	case "TaskGroup":
		lowerer.machine.emitStringAddress("<TaskGroup>")
		return nil
	case "Bool":
		falseLabel, doneLabel := lowerer.machine.newLabel(), lowerer.machine.newLabel()
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0)
		if err := lowerer.machine.emitConditionalJump(0x84, falseLabel); err != nil {
			return err
		}
		lowerer.machine.emitStringAddress("true")
		if err := lowerer.machine.emitJump(doneLabel); err != nil {
			return err
		}
		if err := lowerer.machine.bind(falseLabel); err != nil {
			return err
		}
		lowerer.machine.emitStringAddress("false")
		return lowerer.machine.bind(doneLabel)
	case "Int":
		return lowerer.machine.emitPEStringFromInteger(false)
	default:
		if _, thread := directThreadElementType(argument.Type); thread {
			lowerer.machine.emitStringAddress("<Thread>")
			return nil
		}
		if declaration := findKIREnum(kirMetadataFromArena(lowerer.arena), argument.Type); declaration != nil {
			return lowerer.machine.emitEnumDisplay(declaration)
		}
		if strings.HasPrefix(argument.Type, "UInt") {
			return lowerer.machine.emitPEStringFromInteger(true)
		}
		return fmt.Errorf("direct PE str does not support %s", argument.Type)
	}
}

func (lowerer *kirPEMachine) emitArrayAlloc(count int) error {
	machine := lowerer.machine
	frame := 32 + (16-machine.windowsStackDepth%16)%16
	machine.code = append(machine.code, 0x48, 0x83, 0xec, byte(frame))
	machine.windowsStackDepth += frame
	defer func() { machine.windowsStackDepth -= frame }()
	machine.emitPEImportedCall(peImportGetProcessHeap)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x31, 0xd2, 0x49, 0xb8)
	var size [8]byte
	binary.LittleEndian.PutUint64(size[:], 8+uint64(count)*8)
	machine.code = append(machine.code, size[:]...)
	machine.emitPEImportedCall(peImportHeapAlloc)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xb9)
	binary.LittleEndian.PutUint64(size[:], uint64(count))
	machine.code = append(machine.code, size[:]...)
	machine.code = append(machine.code, 0x48, 0x89, 0x08, 0x48, 0x83, 0xc4, byte(frame))
	return nil
}

func (lowerer *kirPEMachine) emitArrayStore(index int) {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0xba)
	var offset [8]byte
	binary.LittleEndian.PutUint64(offset[:], 8+uint64(index)*8)
	machine.code = append(machine.code, offset[:]...)
	machine.code = append(machine.code, 0x48, 0x01, 0xd1, 0x48, 0x89, 0x01)
}

// The source pointer is on the stack while the Windows heap calls run.
func (lowerer *kirPEMachine) emitArrayAllocFromSource() error {
	machine := lowerer.machine
	frame := 32 + (16-machine.windowsStackDepth%16)%16
	machine.code = append(machine.code, 0x48, 0x83, 0xec, byte(frame))
	machine.windowsStackDepth += frame
	defer func() { machine.windowsStackDepth -= frame }()
	machine.emitPEImportedCall(peImportGetProcessHeap)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	// RCX = heap, RDX = flags, R8 = 8 + source length * 8.
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x31, 0xd2, 0x4c, 0x8b, 0x44, 0x24, byte(frame), 0x4d, 0x8b, 0x00, 0x4e, 0x8d, 0x04, 0xc5, 0x08, 0, 0, 0)
	machine.emitPEImportedCall(peImportHeapAlloc)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	// Copy the length into the new allocation and restore the stack.
	machine.code = append(machine.code, 0x48, 0x8b, 0x54, 0x24, byte(frame), 0x48, 0x8b, 0x12, 0x48, 0x89, 0x10, 0x48, 0x83, 0xc4, byte(frame))
	return nil
}

// Allocate an array whose length is in RAX. Preserve the length across heap calls.
func (lowerer *kirPEMachine) emitArrayAllocFromLength() error {
	machine := lowerer.machine
	// Reject lengths whose header and elements cannot fit in an address.
	machine.code = append(machine.code, 0x48, 0xba, 0xfe, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x1f, 0x48, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x87, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	frame := 32 + (16-machine.windowsStackDepth%16)%16
	machine.code = append(machine.code, 0x48, 0x83, 0xec, byte(frame))
	machine.windowsStackDepth += frame
	defer func() { machine.windowsStackDepth -= frame }()
	machine.emitPEImportedCall(peImportGetProcessHeap)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x31, 0xd2, 0x4c, 0x8b, 0x44, 0x24, byte(frame), 0x4e, 0x8d, 0x04, 0xc5, 0x08, 0, 0, 0)
	machine.emitPEImportedCall(peImportHeapAlloc)
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x4c, 0x24, byte(frame), 0x48, 0x89, 0x08, 0x48, 0x83, 0xc4, byte(frame+8))
	return nil
}

// Copy R8's array into RAX's array, starting at destination index R10.
// Advance R10 by the number of copied elements.
func (lowerer *kirPEMachine) emitArrayCopy() error {
	lowerer.machine.code = append(lowerer.machine.code, 0x49, 0x8b, 0x08)
	return lowerer.emitArrayCopyCount()
}

// Copy RCX elements from R8 to RAX at destination index R10.
func (lowerer *kirPEMachine) emitArrayCopyCount() error {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x31, 0xd2, 0x48, 0x85, 0xc9)
	loop, done := machine.newLabel(), machine.newLabel()
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x8b, 0x4c, 0xd0, 0x08, // R9 = source[RDX]
		0x4e, 0x89, 0x4c, 0xd0, 0x08, // destination[R10] = R9
		0x48, 0xff, 0xc2, 0x49, 0xff, 0xc2, 0x48, 0xff, 0xc9)
	if err := machine.emitConditionalJump(0x85, loop); err != nil {
		return err
	}
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitArrayComposition(expression *kirPEExpression) error {
	machine := lowerer.machine
	if err := lowerer.emitExpr(expression.Args[0]); err != nil {
		return err
	}
	if expression.CallTarget == "builtin:array_indices" {
		machine.code = append(machine.code, 0x48, 0x8b, 0x00)
		if err := lowerer.emitArrayAllocFromLength(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x31, 0xc9, 0x48, 0x83, 0x38, 0x00)
		loop, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x84, done); err != nil {
			return err
		}
		if err := machine.bind(loop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0x4c, 0xc8, 0x08, 0x48, 0xff, 0xc1, 0x48, 0x3b, 0x08)
		if err := machine.emitConditionalJump(0x82, loop); err != nil {
			return err
		}
		return machine.bind(done)
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if err := lowerer.emitExpr(expression.Args[1]); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x54, 0x24, 0x08, 0x48, 0x8b, 0x02)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	if expression.CallTarget == "builtin:array_push" {
		machine.code = append(machine.code, 0x48, 0x83, 0xc0, 0x01)
	} else {
		machine.code = append(machine.code, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0x03, 0x01)
	}
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if lowerer.maxArrayElements < 0 {
		return machine.emitJump(lowerer.runtimeFailureLabel("array size limit exceeded"))
	}
	// RAX contains the resulting length after push or concatenation.
	machine.code = append(machine.code, 0x48, 0xba)
	var limit [8]byte
	binary.LittleEndian.PutUint64(limit[:], uint64(lowerer.maxArrayElements))
	machine.code = append(machine.code, limit[:]...)
	machine.code = append(machine.code, 0x48, 0x39, 0xd0)
	if err := machine.emitConditionalJump(0x87, lowerer.runtimeFailureLabel("array size limit exceeded")); err != nil {
		return err
	}
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x45, 0x31, 0xd2)
	if err := lowerer.emitArrayCopy(); err != nil {
		return err
	}
	if expression.CallTarget == "builtin:array_push" {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x0c, 0x24, 0x4e, 0x89, 0x4c, 0xd0, 0x08)
	} else {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x04, 0x24)
		if err := lowerer.emitArrayCopy(); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

func (lowerer *kirPEMachine) emitArraySlice(expression *kirPEExpression) error {
	machine := lowerer.machine
	initialDepth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = initialDepth }()
	for _, argument := range expression.Args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	slice := expression.CallTarget == "builtin:array_slice"
	message := "array_take/array_drop count out of range"
	if slice {
		message = "array slice range is out of bounds"
		machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x48, 0x8b, 0x54, 0x24, 0x08, 0x48, 0x8b, 0x0c, 0x24)
	} else {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x48, 0x8b, 0x14, 0x24)
	}
	failure := lowerer.runtimeFailureLabel(message)
	machine.code = append(machine.code, 0x48, 0x85, 0xd2)
	if err := machine.emitConditionalJump(0x88, failure); err != nil {
		return err
	}
	if slice {
		machine.code = append(machine.code, 0x48, 0x85, 0xc9)
		if err := machine.emitConditionalJump(0x88, failure); err != nil {
			return err
		}
		// Check start <= length and count <= length - start without overflow.
		machine.code = append(machine.code, 0x4d, 0x8b, 0x08, 0x4c, 0x39, 0xca)
		if err := machine.emitConditionalJump(0x87, failure); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x29, 0xd1, 0x4c, 0x39, 0xc9)
		if err := machine.emitConditionalJump(0x87, failure); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x49, 0x3b, 0x10)
		if err := machine.emitConditionalJump(0x87, failure); err != nil {
			return err
		}
		if expression.CallTarget == "builtin:array_take" {
			machine.code = append(machine.code, 0x48, 0x89, 0xd1, 0x31, 0xd2)
		} else {
			machine.code = append(machine.code, 0x49, 0x8b, 0x08, 0x48, 0x29, 0xd1)
		}
	}
	// Save the normalized start and count across the Windows heap calls.
	machine.code = append(machine.code, 0x52, 0x51, 0x48, 0x89, 0xc8)
	machine.windowsStackDepth += 16
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	sourceOffset, cleanup := byte(24), byte(32)
	if slice {
		sourceOffset, cleanup = 32, 40
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, sourceOffset,
		0x48, 0x8b, 0x54, 0x24, 0x08, 0x4d, 0x8d, 0x04, 0xd0,
		0x48, 0x8b, 0x0c, 0x24, 0x45, 0x31, 0xd2)
	if err := lowerer.emitArrayCopyCount(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, cleanup)
	return nil
}

func (lowerer *kirPEMachine) emitScalarConstant(value KIRValue) error {
	switch value.Kind {
	case "int":
		lowerer.machine.emitMoveImmediate(uint64(value.Int))
	case "float":
		lowerer.machine.emitMoveImmediate(math.Float64bits(value.Float))
	case "uint":
		lowerer.machine.emitMoveImmediate(value.UInt)
		lowerer.machine.emitUIntMask(value.UIntBits)
	case "bool":
		if value.Bool {
			lowerer.machine.emitMoveImmediate(1)
		} else {
			lowerer.machine.emitMoveImmediate(0)
		}
	case "string":
		lowerer.machine.emitStringAddress(value.String)
	case "json":
		// Json constants enter KIR as raw text. Canonicalize valid constants at
		// the native boundary so object-key limits can count distinct members
		// before allocating; invalid text remains available for runtime errors.
		text := value.String
		if raw, err := decodeJSONNode(text); err == nil {
			if canonical, err := json.Marshal(normalizeJSON(raw)); err == nil {
				text = string(canonical)
			}
		}
		lowerer.machine.emitStringAddress(text)
	default:
		return fmt.Errorf("direct PE does not support constant kind %s", value.Kind)
	}
	return nil
}

func (lowerer *kirPEMachine) emitExpr(ref MIRRef) error {
	expression, err := kirPEExpressionAt(lowerer.arena, ref)
	if err != nil {
		return err
	}
	if expression == nil {
		return fmt.Errorf("direct PE cannot lower a missing KIR expression")
	}
	if expression.Const.Present {
		if uint64(expression.Const.Index) >= uint64(len(lowerer.arena.Values)) {
			return fmt.Errorf("direct PE constant reference %d is out of bounds", expression.Const.Index)
		}
		constant := lowerer.arena.Values[expression.Const.Index].Value
		switch constant.Kind {
		case "int", "uint", "float", "bool", "string", "json":
			return lowerer.emitScalarConstant(constant)
		case "array":
			items, err := lowerer.arena.indexList(lowerer.arena.ValueRefs, lowerer.arena.Values[expression.Const.Index].Array)
			if err != nil {
				return err
			}
			if err := lowerer.emitArrayAlloc(len(items)); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x50)
			for index, item := range items {
				value := lowerer.arena.Values[item].Value
				if err := lowerer.emitScalarConstant(value); err != nil {
					return err
				}
				lowerer.emitArrayStore(index)
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x58)
			return nil
		}
	}
	switch expression.Kind {
	case "nil":
		lowerer.machine.emitMoveImmediate(0)
		return nil
	case "enum":
		ordinal, ok := directKIREnumOrdinal(findKIREnum(kirMetadataFromArena(lowerer.arena), expression.EnumType), expression.EnumVariant)
		if !ok {
			return fmt.Errorf("invalid direct PE enum variant %q", expression.EnumVariant)
		}
		lowerer.machine.emitMoveImmediate(ordinal)
		return nil
	case "struct":
		return lowerer.emitStructLiteral(expression)
	case "field":
		return lowerer.emitStructField(expression)
	case "int":
		lowerer.machine.emitMoveImmediate(uint64(expression.Int))
		return nil
	case "float":
		lowerer.machine.emitMoveImmediate(math.Float64bits(expression.Float))
		return nil
	case "bool":
		if expression.Bool {
			lowerer.machine.emitMoveImmediate(1)
		} else {
			lowerer.machine.emitMoveImmediate(0)
		}
		return nil
	case "string":
		lowerer.machine.emitStringAddress(expression.String)
		return nil
	case "array":
		if err := lowerer.emitArrayAlloc(len(expression.Items)); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x50)
		lowerer.machine.windowsStackDepth += 8
		defer func() { lowerer.machine.windowsStackDepth -= 8 }()
		for index, item := range expression.Items {
			if err := lowerer.emitExpr(item); err != nil {
				return err
			}
			lowerer.emitArrayStore(index)
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x58)
		return nil
	case "map":
		return lowerer.emitMapLiteral(expression)
	case "set":
		return lowerer.emitSetLiteral(expression)
	case "index":
		if err := lowerer.emitExpr(expression.Base); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x50)
		lowerer.machine.windowsStackDepth += 8
		err := lowerer.emitExpr(expression.Left)
		lowerer.machine.windowsStackDepth -= 8
		if err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x89, 0xc1, 0x58, 0x48, 0x85, 0xc9)
		if err := lowerer.machine.emitConditionalJump(0x88, lowerer.runtimeFailureLabel("index must be a non-negative Int")); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x3b, 0x08)
		if err := lowerer.machine.emitConditionalJump(0x83, lowerer.runtimeFailureLabel("array index out of range")); err != nil {
			return err
		}
		lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x44, 0xc8, 0x08)
		return nil
	case "propagate":
		if !lowerer.inFunction || lowerer.current == nil {
			return fmt.Errorf("direct PE propagation is only valid inside a function")
		}
		operand, err := kirPEExpressionAt(lowerer.arena, expression.Operand)
		if err != nil || operand == nil || !kirPropagateTypesCompatible(lowerer.current.function.Return, expression.Type, operand.Type) {
			return fmt.Errorf("direct PE propagation requires a matching enclosing Option or Result function")
		}
		kind, arguments, composite := parseKIRContainerType(operand.Type)
		validContainer := composite && (kind == "Option" && len(arguments) == 1 || kind == "Result" && len(arguments) == 2)
		if !validContainer {
			return fmt.Errorf("direct PE propagation requires a well-formed Option or Result operand")
		}
		if err := lowerer.emitExpr(expression.Operand); err != nil {
			return err
		}
		machine := lowerer.machine
		failure, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0) // test rax, rax
		if kind == "Option" {
			if err := machine.emitConditionalJump(0x84, failure); err != nil {
				return err
			}
		} else {
			if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x83, 0x38, 0x00) // cmp qword [rax], 0; tag 0 is ok
			if err := machine.emitConditionalJump(0x85, failure); err != nil {
				return err
			}
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08) // unwrap success payload
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(failure); err != nil {
			return err
		}
		machine.emitFunctionEpilog() // preserve the original none/err box in rax
		return machine.bind(done)
	case "var":
		slot, ok := lowerer.lookupSlot(expression.Binding)
		if !ok {
			return fmt.Errorf("direct PE has no storage for binding '%s'", expression.Name)
		}
		lowerer.machine.emitLoadSlot(slot)
		return nil
	case "unary":
		if err := lowerer.emitExpr(expression.Operand); err != nil {
			return err
		}
		switch expression.Operator {
		case "+":
			return nil
		case "-":
			if expression.Type == "Float" {
				lowerer.machine.emitFloatNegate()
				return nil
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xf7, 0xd8)
			if expression.Type == "Int" {
				if err := lowerer.machine.emitConditionalJump(0x80, lowerer.runtimeFailureLabel("negation overflow")); err != nil {
					return err
				}
			}
			return nil
		case "!":
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x94, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
			return nil
		case "~":
			lowerer.machine.code = append(lowerer.machine.code, 0x48, 0xf7, 0xd0)
			lowerer.machine.emitUIntMask(kirPEBits(expression.Type))
			return nil
		default:
			return fmt.Errorf("direct PE does not support unary operator %s", expression.Operator)
		}
	case "binary":
		return lowerer.emitBinary(expression)
	case "call":
		if strings.HasPrefix(expression.CallTarget, "function:") {
			return lowerer.emitFunctionCall(expression)
		}
		switch expression.CallTarget {
		case "builtin:json_kind":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONKind()
		case "builtin:json_is_null":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONIsNull()
		case "builtin:json_array_get":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x50) // push rax
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x49, 0x89, 0xc3, 0x41, 0x58) // r11=rax; pop r8
			return lowerer.machine.emitJSONArrayGet(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_object_get":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x50) // push rax
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x49, 0x89, 0xc1, 0x41, 0x58) // r9=rax; pop r8
			return lowerer.machine.emitJSONObjectGet(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_object_keys":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONObjectKeys(
				func(tag uint64) error { return lowerer.emitBox(byte(tag)) },
				func() error { return lowerer.emitArrayAllocFromLength() },
				lowerer.maxArrayElements,
			)
		case "builtin:json_object_keys_allowed":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x50) // push rax
			if err := lowerer.emitExpr(expression.Args[1]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x49, 0x89, 0xc1, 0x41, 0x58) // r9=rax; pop r8
			return lowerer.machine.emitJSONObjectKeysAllowed()
		case "builtin:json_object_fields_empty_except":
			for _, argument := range expression.Args[:3] {
				if err := lowerer.emitExpr(argument); err != nil {
					return err
				}
				lowerer.machine.code = append(lowerer.machine.code, 0x50) // push rax
				lowerer.machine.windowsStackDepth += 8
			}
			if err := lowerer.emitExpr(expression.Args[3]); err != nil {
				return err
			}
			lowerer.machine.code = append(lowerer.machine.code, 0x49, 0x89, 0xc3, 0x41, 0x5a, 0x41, 0x59, 0x41, 0x58) // r11=empty arrays; pop r10/r9/r8
			lowerer.machine.windowsStackDepth -= 24
			return lowerer.machine.emitJSONObjectFieldsEmptyExcept()
		case "builtin:json_stringify":
			return lowerer.emitExpr(expression.Args[0])
		case "builtin:json_bool":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONBool(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_string":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONString(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_array_len":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONArrayLen(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_int":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
				return err
			}
			return lowerer.machine.emitJSONInt(func(tag uint64) error { return lowerer.emitBox(byte(tag)) })
		case "builtin:json_uint":
			if err := lowerer.emitExpr(expression.Args[0]); err != nil {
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
