package kry

import "fmt"

func directKIREnumOrdinal(declaration *KIREnum, variant string) (uint64, bool) {
	if declaration == nil || variant == "" {
		return 0, false
	}
	for index, name := range declaration.Variants {
		if name == variant {
			return uint64(index), true
		}
	}
	return 0, false
}

func directKIREnumPatternOrdinal(pattern *KIRPattern, typ string, metadata kirExecMetadataProvider) (uint64, bool) {
	if pattern == nil || pattern.Kind != "enum" || pattern.Type != typ || pattern.Binding != "" || pattern.ResolvedBinding != nil {
		return 0, false
	}
	return directKIREnumOrdinal(findKIREnum(metadata, typ), pattern.Variant)
}

// The enum ordinal is in RAX. Produce the same UTF-8 display as the interpreter.
func (machine *directMachine) emitEnumDisplay(declaration *KIREnum) error {
	if declaration == nil || len(declaration.Variants) == 0 {
		return fmt.Errorf("direct enum display requires a declaration with variants")
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1) // rcx = ordinal
	labels := make([]int, len(declaration.Variants))
	done := machine.newLabel()
	for index := range declaration.Variants {
		labels[index] = machine.newLabel()
		machine.emitMoveImmediate(uint64(index))
		machine.code = append(machine.code, 0x48, 0x39, 0xc1)
		if err := machine.emitConditionalJump(0x84, labels[index]); err != nil {
			return err
		}
	}
	if err := machine.emitJump(machine.trapLabel); err != nil {
		return err
	}
	for index, variant := range declaration.Variants {
		if err := machine.bind(labels[index]); err != nil {
			return err
		}
		machine.emitStringAddress(declaration.Name + "::" + variant)
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}
