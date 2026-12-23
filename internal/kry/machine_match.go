package kry

import "fmt"

// nativeMatchBindingType checks the supported patterns and their payloads.
func nativeMatchBindingType(pattern *KIRPattern, typ string) (string, error) {
	if pattern == nil {
		return "", fmt.Errorf("missing match pattern")
	}
	payload := ""
	switch pattern.Kind {
	case "wildcard":
	case "nil":
		kind, _, ok := parseKIRContainerType(typ)
		if typ != "Nil" && !(ok && kind == "Option") {
			return "", fmt.Errorf("nil pattern cannot match %s", typ)
		}
	case "bool", "int", "string":
		want := map[string]string{"bool": "Bool", "int": "Int", "string": "String"}[pattern.Kind]
		if typ != want {
			return "", fmt.Errorf("%s pattern cannot match %s", pattern.Kind, typ)
		}
	case "option", "result":
		kind, args, ok := parseKIRContainerType(typ)
		if !ok || pattern.Kind == "option" && (kind != "Option" || len(args) != 1) || pattern.Kind == "result" && (kind != "Result" || len(args) != 2) {
			return "", fmt.Errorf("%s pattern cannot match %s", pattern.Kind, typ)
		}
		if pattern.Binding != "" {
			if kind == "Option" && pattern.Present || kind == "Result" && pattern.OK {
				payload = args[0]
			} else if kind == "Result" {
				payload = args[1]
			} else {
				return "", fmt.Errorf("empty Option cannot bind a payload")
			}
		}
	default:
		return "", fmt.Errorf("direct backend does not support match pattern %q", pattern.Kind)
	}
	if pattern.Binding != "" && payload == "" {
		return "", fmt.Errorf("match pattern cannot bind a payload")
	}
	return payload, nil
}

func validateNativeMatchBinding(pattern *KIRPattern, typ string) error {
	payload, err := nativeMatchBindingType(pattern, typ)
	if err != nil {
		return err
	}
	if pattern.Binding == "" {
		if pattern.ResolvedBinding != nil {
			return fmt.Errorf("match pattern has unexpected binding metadata")
		}
		return nil
	}
	if pattern.ResolvedBinding == nil || !validKIRBinding(pattern.ResolvedBinding) || pattern.ResolvedBinding.Name != pattern.Binding || pattern.ResolvedBinding.Type != payload {
		return fmt.Errorf("match binding %q has inconsistent metadata", pattern.Binding)
	}
	return nil
}

// The scrutinee is in RAX. Branch to mismatch when the pattern does not match.
func (machine *directMachine) emitMatchMismatch(pattern *KIRPattern, typ string, mismatch int) error {
	switch pattern.Kind {
	case "wildcard":
		return nil
	case "nil":
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		return machine.emitConditionalJump(0x85, mismatch)
	case "option":
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		condition := byte(0x85)
		if pattern.Present {
			condition = 0x84
		}
		return machine.emitConditionalJump(condition, mismatch)
	case "result":
		machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
		condition := byte(0x84)
		if pattern.OK {
			condition = 0x85
		}
		return machine.emitConditionalJump(condition, mismatch)
	case "bool", "int":
		value := uint64(pattern.Int)
		if pattern.Kind == "bool" {
			value = 0
			if pattern.Bool {
				value = 1
			}
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1)
		machine.emitMoveImmediate(value)
		machine.code = append(machine.code, 0x48, 0x39, 0xc1)
		return machine.emitConditionalJump(0x85, mismatch)
	case "string":
		machine.code = append(machine.code, 0x48, 0x89, 0xc1)
		machine.emitStringAddress(pattern.String)
		if err := machine.emitStringEqualInline(false); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		return machine.emitConditionalJump(0x84, mismatch)
	default:
		return fmt.Errorf("unsupported direct match pattern %q for %s", pattern.Kind, typ)
	}
}

func (builder *kirDirectBuilder) emitMatch(statement *KIRStmt) error {
	machine := builder.machine
	scrutinee := builder.stmtScrutinee(statement)
	if err := builder.emitExpr(scrutinee); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50) // evaluate once
	done := machine.newLabel()
	for _, arm := range builder.stmtArms(statement) {
		next := machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24)
		if arm.Pattern.Kind == "enum" {
			ordinal, ok := directKIREnumOrdinal(builder.enums[scrutinee.Type], arm.Pattern.Variant)
			if !ok {
				return fmt.Errorf("invalid direct ELF enum match variant %q", arm.Pattern.Variant)
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc1)
			machine.emitMoveImmediate(ordinal)
			machine.code = append(machine.code, 0x48, 0x39, 0xc1)
			if err := machine.emitConditionalJump(0x85, next); err != nil {
				return err
			}
		} else if err := machine.emitMatchMismatch(arm.Pattern, scrutinee.Type, next); err != nil {
			return err
		}
		if arm.Pattern.Binding != "" {
			slot, ok := builder.bindingSlots[kirBindingIdentity(arm.Pattern.ResolvedBinding)]
			if !ok {
				return fmt.Errorf("direct ELF match binding %q has no slot", arm.Pattern.Binding)
			}
			machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x40, 0x08)
			machine.emitStoreSlot(slot)
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
		if err := builder.emitBlock(builder.armBody(arm), false); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(next); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	if err := machine.emitJump(builder.diag(scrutinee, CatRuntime, "no match arm matched")); err != nil {
		return err
	}
	return machine.bind(done)
}

func kirPEMatchArm(arena *KIRArena, index MIRIndex) (*KIRPattern, MIRRef, MIRNodeRefList, error) {
	if uint64(index) >= uint64(len(arena.Arms)) {
		return nil, MIRRef{}, MIRNodeRefList{}, fmt.Errorf("match arm reference is out of bounds")
	}
	arm := arena.Arms[index]
	if !arm.Pattern.Present || uint64(arm.Pattern.Index) >= uint64(len(arena.Patterns)) {
		return nil, MIRRef{}, MIRNodeRefList{}, fmt.Errorf("match pattern reference is out of bounds")
	}
	row := arena.Patterns[arm.Pattern.Index]
	pattern := row.Value
	binding, err := kirPEBindingAt(arena, row.Binding)
	if err != nil {
		return nil, MIRRef{}, MIRNodeRefList{}, err
	}
	pattern.ResolvedBinding = binding
	return &pattern, row.Binding, arm.Body, nil
}

func (lowerer *kirPEMachine) emitMatch(statement *kirPEStatement) error {
	machine := lowerer.machine
	scrutinee, err := kirPEExpressionAt(lowerer.arena, statement.Scrutinee)
	if err != nil || scrutinee == nil {
		return fmt.Errorf("direct PE match has no scrutinee")
	}
	if err := lowerer.emitExpr(statement.Scrutinee); err != nil {
		return err
	}
	indexes, err := lowerer.arena.indexList(lowerer.arena.ArmRefs, statement.Arms)
	if err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth - 8 }()
	done := machine.newLabel()
	for _, index := range indexes {
		pattern, bindingRef, body, err := kirPEMatchArm(lowerer.arena, index)
		if err != nil {
			return err
		}
		next := machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24)
		if pattern.Kind == "enum" {
			ordinal, ok := directKIREnumPatternOrdinal(pattern, scrutinee.Type, kirMetadataFromArena(lowerer.arena))
			if !ok {
				return fmt.Errorf("invalid direct PE enum match variant %q", pattern.Variant)
			}
			machine.code = append(machine.code, 0x48, 0x89, 0xc1)
			machine.emitMoveImmediate(ordinal)
			machine.code = append(machine.code, 0x48, 0x39, 0xc1)
			if err := machine.emitConditionalJump(0x85, next); err != nil {
				return err
			}
		} else if err := machine.emitMatchMismatch(pattern, scrutinee.Type, next); err != nil {
			return err
		}
		lowerer.scopes = append(lowerer.scopes, map[kirPEBindingID]machineSlot{})
		if pattern.Binding != "" {
			binding, err := kirPEBindingAt(lowerer.arena, bindingRef)
			if err != nil || binding == nil {
				return fmt.Errorf("direct PE match binding is missing")
			}
			key := kirPEBindingKey(binding)
			slot, ok := lowerer.current.slots[key]
			if !ok {
				return fmt.Errorf("direct PE match binding %q has no slot", pattern.Binding)
			}
			machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x40, 0x08)
			machine.emitStoreSlot(slot)
			lowerer.bindSlot(key, slot)
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
		machine.windowsStackDepth = depth - 8
		if err := lowerer.emitStatements(body, false); err != nil {
			return err
		}
		lowerer.scopes = lowerer.scopes[:len(lowerer.scopes)-1]
		machine.windowsStackDepth = depth
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(next); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	if err := machine.emitJump(lowerer.runtimeFailureLabel("no match arm matched")); err != nil {
		return err
	}
	return machine.bind(done)
}
