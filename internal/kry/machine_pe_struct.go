package kry

import (
	"encoding/binary"
	"fmt"
)

func (lowerer *kirPEMachine) emitStructLiteral(expression *kirPEExpression) error {
	metadata := kirMetadataFromArena(lowerer.arena)
	structure := directKIRStruct(metadata, expression.StructName)
	if structure == nil || len(expression.Fields) != len(expression.Values) {
		return fmt.Errorf("direct PE struct %q has invalid metadata", expression.StructName)
	}
	if err := lowerer.emitArrayAlloc(len(structure.Fields)); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	for index, name := range expression.Fields {
		_, fieldIndex, ok := directKIRStructField(metadata, expression.StructName, name)
		if !ok || index >= len(expression.Values) {
			return fmt.Errorf("direct PE struct %q has an invalid field %q", expression.StructName, name)
		}
		if err := lowerer.emitExpr(expression.Values[index]); err != nil {
			return err
		}
		lowerer.emitArrayStore(fieldIndex)
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

func (lowerer *kirPEMachine) emitStructField(expression *kirPEExpression) error {
	base, err := kirPEExpressionAt(lowerer.arena, expression.Base)
	if err != nil || base == nil {
		return fmt.Errorf("direct PE struct field has no base")
	}
	_, index, ok := directKIRStructField(kirMetadataFromArena(lowerer.arena), base.Type, expression.Field)
	if !ok {
		return fmt.Errorf("direct PE struct field %q is missing", expression.Field)
	}
	if err := lowerer.emitExpr(expression.Base); err != nil {
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8b, 0x80)
	var offset [4]byte
	binary.LittleEndian.PutUint32(offset[:], uint32((index+1)*8))
	lowerer.machine.code = append(lowerer.machine.code, offset[:]...)
	return nil
}
