package kry

import (
	"encoding/binary"
	"fmt"
)

const (
	directThreadFunctionOffset  = 8
	directThreadDoneOffset      = 16
	directThreadResultOffset    = 24
	directThreadNextOffset      = 32
	directThreadCallSiteOffset  = 40
	directTaskGroupCancelledOff = 8
	directTaskGroupHeadOffset   = 16
	directTaskGroupTailOffset   = 24
)

func (builder *kirDirectBuilder) emitConcurrencyBuiltin(expression *KIRExpr) error {
	if expression == nil {
		return fmt.Errorf("direct KIR ELF received a missing concurrency builtin")
	}
	args := builder.exprArgs(expression)
	machine := builder.machine
	switch expression.Name {
	case "thread_spawn":
		worker, err := builder.directWorkerCall(expression, 0)
		if err != nil {
			return err
		}
		if len(args) != 1 || !directThreadResultMatches(expression.Type, worker.function.Return) {
			return fmt.Errorf("direct KIR ELF thread_spawn has incompatible worker types")
		}
		if err := builder.emitDirectThreadAlloc(worker, expression); err != nil {
			return err
		}
		return nil
	case "task_group":
		if len(args) != 0 || expression.Type != "TaskGroup" {
			return fmt.Errorf("direct KIR ELF task_group requires no arguments and returns TaskGroup")
		}
		machine.emitMoveImmediate(3)
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0xc7, 0x40, directTaskGroupCancelledOff, 0, 0, 0, 0,
			0x48, 0xc7, 0x40, directTaskGroupHeadOffset, 0, 0, 0, 0,
			0x48, 0xc7, 0x40, directTaskGroupTailOffset, 0, 0, 0, 0,
		)
		return nil
	case "task_spawn":
		worker, err := builder.directWorkerCall(expression, 1)
		if err != nil {
			return err
		}
		if len(args) != 2 || args[0] == nil || args[0].Type != "TaskGroup" || !directThreadResultMatches(expression.Type, worker.function.Return) {
			return fmt.Errorf("direct KIR ELF task_spawn has incompatible types")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "invalid task group")); err != nil {
			return err
		}
		cancelled := builder.diag(expression, CatRuntime, "task group is cancelled")
		machine.code = append(machine.code, 0x48, 0x83, 0x78, directTaskGroupCancelledOff, 0)
		if err := machine.emitConditionalJump(0x85, cancelled); err != nil {
			return err
		}
		// Keep group and thread in a 16-byte aligned scratch area across allocation.
		machine.code = append(machine.code, 0x48, 0x83, 0xec, 16, 0x48, 0x89, 0x04, 0x24)
		if err := builder.emitDirectThreadAlloc(worker, expression); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x89, 0x44, 0x24, 0x08, // save thread
			0x48, 0x8b, 0x44, 0x24, 0x08, // load thread
			0x48, 0x8b, 0x54, 0x24, 0x00, // load group
			0x48, 0x8b, 0x4a, directTaskGroupTailOffset, // old group tail
			0x48, 0x85, 0xc9, // test old tail
		)
		empty := machine.newLabel()
		linked := machine.newLabel()
		if err := machine.emitConditionalJump(0x84, empty); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0x41, directThreadNextOffset)
		if err := machine.emitJump(linked); err != nil {
			return err
		}
		if err := machine.bind(empty); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0x42, directTaskGroupHeadOffset)
		if err := machine.bind(linked); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x89, 0x42, directTaskGroupTailOffset, // group.tail = thread
			0x48, 0x8b, 0x44, 0x24, 0x08, // return thread
			0x48, 0x83, 0xc4, 16,
		)
		return nil
	case "task_group_cancel":
		if len(args) != 1 || args[0] == nil || args[0].Type != "TaskGroup" || expression.Type != "Nil" {
			return fmt.Errorf("direct KIR ELF task_group_cancel requires TaskGroup and returns Nil")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "invalid task group")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xc7, 0x40, directTaskGroupCancelledOff, 1, 0, 0, 0)
		machine.emitMoveImmediate(0)
		return nil
	case "task_group_wait":
		if len(args) != 1 || args[0] == nil || args[0].Type != "TaskGroup" || expression.Type != "Result[Nil,String]" {
			return fmt.Errorf("direct KIR ELF task_group_wait requires TaskGroup and returns Result[Nil,String]")
		}
		return builder.emitDirectTaskGroupWait(expression, args[0])
	case "await":
		if len(args) != 1 || args[0] == nil {
			return fmt.Errorf("direct KIR ELF await requires a matching Thread[T]")
		}
		threadType, ok := directThreadElementType(args[0].Type)
		if !ok || !equivalentKIRTypes(threadType, expression.Type) {
			return fmt.Errorf("direct KIR ELF await requires a matching Thread[T]")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if err := builder.saveELFThreadHandle(expression); err != nil {
			return err
		}
		if err := builder.emitELFWorkerAtScratch(expression); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 16)
		return nil
	case "await_timeout":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[1].Type != "Int" {
			return fmt.Errorf("direct KIR ELF await_timeout requires Thread[T], Int, and Result[T,String]")
		}
		resultType, resultOK := directThreadElementTypeFromResult(expression.Type)
		threadType, threadOK := directThreadElementType(args[0].Type)
		if !resultOK || !threadOK || !equivalentKIRTypes(threadType, resultType) {
			return fmt.Errorf("direct KIR ELF await_timeout requires Thread[T], Int, and Result[T,String]")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xec, 16, 0x48, 0x89, 0x04, 0x24)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, builder.diag(expression, CatRuntime, "timeout duration cannot be negative")); err != nil {
			return err
		}
		if err := builder.emitELFWorkerAtScratch(expression); err != nil {
			return err
		}
		if err := machine.emitBoxCall(0); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 16)
		return nil
	default:
		return fmt.Errorf("direct KIR ELF does not lower concurrency builtin %q", expression.Name)
	}
}

func directThreadElementType(encoded string) (string, bool) {
	name, arguments, composite := parseKIRContainerType(encoded)
	if !composite || name != "Thread" || len(arguments) != 1 {
		return "", false
	}
	return arguments[0], true
}

func directThreadElementTypeFromResult(encoded string) (string, bool) {
	name, arguments, composite := parseKIRContainerType(encoded)
	if !composite || name != "Result" || len(arguments) != 2 || arguments[1] != "String" {
		return "", false
	}
	return arguments[0], true
}

func directThreadResultMatches(encoded, workerResult string) bool {
	element, ok := directThreadElementType(encoded)
	return ok && equivalentKIRTypes(element, workerResult)
}

func (builder *kirDirectBuilder) directWorkerCall(expression *KIRExpr, workerIndex int) (*kirDirectFunction, error) {
	if expression == nil || workerIndex < 0 || workerIndex >= len(builder.exprArgs(expression)) {
		return nil, fmt.Errorf("direct KIR ELF %s has no worker name", expression.Name)
	}
	worker := builder.workerCallTarget[expression]
	if worker == nil || worker.function == nil || !worker.function.Worker || len(worker.function.Params) != 0 {
		return nil, fmt.Errorf("invalid KIR executable: direct KIR ELF %s worker target is not lowered", expression.Name)
	}
	return worker, nil
}

func (builder *kirDirectBuilder) emitDirectThreadAlloc(worker *kirDirectFunction, expression *KIRExpr) error {
	if worker == nil {
		return fmt.Errorf("direct KIR ELF thread has no worker target")
	}
	callSiteID := builder.callSiteIDs[expression]
	if callSiteID == 0 {
		return fmt.Errorf("invalid KIR executable: direct KIR ELF worker has no diagnostic callsite")
	}
	machine := builder.machine
	machine.emitMoveImmediate(5)
	if err := machine.emitArrayAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x0d) // lea rcx, [rip+worker]
	if err := machine.emitLabelDisplacement(worker.label); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x48, directThreadFunctionOffset,
		0x48, 0xc7, 0x40, directThreadDoneOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadResultOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadNextOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadCallSiteOffset,
	)
	var id [4]byte
	binary.LittleEndian.PutUint32(id[:], callSiteID)
	machine.code = append(machine.code, id[:]...)
	return nil
}

func (builder *kirDirectBuilder) saveELFThreadHandle(expression *KIRExpr) error {
	machine := builder.machine
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "invalid thread")); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xec, 16, 0x48, 0x89, 0x04, 0x24)
	return nil
}

func (builder *kirDirectBuilder) emitELFWorkerAtScratch(expression *KIRExpr) error {
	machine := builder.machine
	done := machine.newLabel()
	machine.code = append(machine.code,
		0x48, 0x8b, 0x04, 0x24, // load thread from scratch
		0x48, 0x83, 0x78, directThreadDoneOffset, 0x00,
	)
	if err := machine.emitConditionalJump(0x85, done); err != nil {
		return err
	}
	if err := builder.emitCallDepthGuard(expression); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x04, 0x24,
		0x44, 0x8b, 0x58, directThreadCallSiteOffset, // mov r11d, [rax+callsite]
		0x48, 0x8b, 0x40, directThreadFunctionOffset, // mov rax, [rax+worker]
		0x49, 0xff, 0x47, 0xb8, // inc qword [r15-72]
		0xff, 0xd0, // call rax
		0x48, 0x8b, 0x14, 0x24,
		0x48, 0x89, 0x42, directThreadResultOffset,
		0x48, 0xc7, 0x42, directThreadDoneOffset, 1, 0, 0, 0,
	)
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x04, 0x24,
		0x48, 0x8b, 0x40, directThreadResultOffset,
	)
	return nil
}

func (builder *kirDirectBuilder) emitDirectTaskGroupWait(expression, group *KIRExpr) error {
	machine := builder.machine
	if err := builder.emitExpr(group); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "invalid task group")); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x83, 0xec, 16,
		0x48, 0x89, 0x44, 0x24, 0x08, // group
		0x48, 0x8b, 0x40, directTaskGroupHeadOffset,
		0x48, 0x89, 0x04, 0x24, // current child
	)
	loop, done, cancelled := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x40, directThreadDoneOffset, 0x48, 0x85, 0xc0)
	next := machine.newLabel()
	if err := machine.emitConditionalJump(0x85, next); err != nil {
		return err
	}
	if err := builder.emitELFWorkerAtScratch(expression); err != nil {
		return err
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x40, directThreadNextOffset, 0x48, 0x89, 0x04, 0x24)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x08,
		0x48, 0x83, 0x78, directTaskGroupCancelledOff, 0x00,
	)
	if err := machine.emitConditionalJump(0x85, cancelled); err != nil {
		return err
	}
	machine.emitMoveImmediate(0)
	if err := machine.emitBoxCall(0); err != nil {
		return err
	}
	resultDone := machine.newLabel()
	if err := machine.emitJump(resultDone); err != nil {
		return err
	}
	if err := machine.bind(cancelled); err != nil {
		return err
	}
	machine.emitStringAddress("task group cancelled")
	if err := machine.emitBoxCall(1); err != nil {
		return err
	}
	if err := machine.bind(resultDone); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 16)
	return nil
}
