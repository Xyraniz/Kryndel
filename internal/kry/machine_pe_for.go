package kry

import "fmt"

func (lowerer *kirPEMachine) emitFor(statement *kirPEStatement) error {
	binding, err := kirPEBindingAt(lowerer.arena, statement.Binding)
	if err != nil || binding == nil {
		return fmt.Errorf("direct PE for loop has no binding")
	}
	key := kirPEBindingKey(binding)
	item, ok := lowerer.current.slots[key]
	if !ok {
		return fmt.Errorf("direct PE for loop %q has no slot", statement.Name)
	}
	iterator := machineSlot{offset: item.offset + 8}
	index := machineSlot{offset: item.offset + 16}
	machine := lowerer.machine
	if err := lowerer.emitExpr(statement.Iter); err != nil {
		return err
	}
	machine.emitStoreSlot(iterator)
	machine.emitMoveImmediate(0)
	machine.emitStoreSlot(index)
	condition, increment, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.bind(condition); err != nil {
		return err
	}
	if err := lowerer.emitWallClockCheck(); err != nil {
		return err
	}
	machine.emitLoadSlot(iterator)
	machine.code = append(machine.code, 0x50)
	machine.emitLoadSlot(index)
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58) // rcx = index, rax = array
	machine.code = append(machine.code, 0x48, 0x3b, 0x08)       // cmp rcx, [rax]
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0xc8, 0x08)
	machine.emitStoreSlot(item)
	lowerer.scopes = append(lowerer.scopes, map[kirPEBindingID]machineSlot{key: item})
	lowerer.loops = append(lowerer.loops, machineLoop{breakLabel: done, continueLabel: increment})
	err = lowerer.emitStatements(statement.Body, false)
	lowerer.loops = lowerer.loops[:len(lowerer.loops)-1]
	lowerer.scopes = lowerer.scopes[:len(lowerer.scopes)-1]
	if err != nil {
		return err
	}
	if err := machine.bind(increment); err != nil {
		return err
	}
	machine.emitLoadSlot(index)
	machine.code = append(machine.code, 0x48, 0xff, 0xc0)
	machine.emitStoreSlot(index)
	if err := machine.emitJump(condition); err != nil {
		return err
	}
	return machine.bind(done)
}
