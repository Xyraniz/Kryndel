package kry

import (
	"fmt"
	"strings"
)

func validateKIRDirectPEConcurrencyBuiltin(arena *KIRArena, expression *kirPEExpression, functions map[string]*kirPEFunction) error {
	argument := func(index int) (*kirPEExpression, error) {
		if index < 0 || index >= len(expression.Args) {
			return nil, fmt.Errorf("direct PE %s has an invalid argument count", strings.TrimPrefix(expression.CallTarget, "builtin:"))
		}
		return kirPEExpressionAt(arena, expression.Args[index])
	}
	validateArgument := func(index int) error {
		return validateKIRDirectPEExpr(arena, expression.Args[index], false, functions)
	}
	switch expression.CallTarget {
	case "builtin:task_group":
		if len(expression.Args) != 0 || expression.Type != "TaskGroup" {
			return fmt.Errorf("direct PE task_group requires no arguments and returns TaskGroup")
		}
		return nil
	case "builtin:thread_spawn", "builtin:task_spawn":
		workerIndex := 0
		if expression.CallTarget == "builtin:task_spawn" {
			workerIndex = 1
			if len(expression.Args) != 2 {
				return fmt.Errorf("direct PE task_spawn requires TaskGroup and a literal worker name")
			}
			group, err := argument(0)
			if err != nil || group == nil || group.Type != "TaskGroup" {
				return fmt.Errorf("direct PE task_spawn requires TaskGroup")
			}
			if err := validateArgument(0); err != nil {
				return err
			}
		} else if len(expression.Args) != 1 {
			return fmt.Errorf("direct PE thread_spawn requires a literal worker name")
		}
		name, err := argument(workerIndex)
		if err != nil || name == nil || name.Kind != "string" {
			return fmt.Errorf("direct PE %s requires a literal worker name", strings.TrimPrefix(expression.CallTarget, "builtin:"))
		}
		worker, err := directPEWorkerForCall(name.String, functions)
		if err != nil {
			return err
		}
		if !directThreadResultMatches(expression.Type, worker.function.Return) {
			return fmt.Errorf("direct PE %s has incompatible worker types", strings.TrimPrefix(expression.CallTarget, "builtin:"))
		}
		return nil
	case "builtin:task_group_cancel":
		if len(expression.Args) != 1 || expression.Type != "Nil" {
			return fmt.Errorf("direct PE task_group_cancel requires TaskGroup and returns Nil")
		}
		group, err := argument(0)
		if err != nil || group == nil || group.Type != "TaskGroup" {
			return fmt.Errorf("direct PE task_group_cancel requires TaskGroup")
		}
		return validateArgument(0)
	case "builtin:task_group_wait":
		if len(expression.Args) != 1 {
			return fmt.Errorf("direct PE task_group_wait requires one TaskGroup")
		}
		group, err := argument(0)
		if err != nil || group == nil || group.Type != "TaskGroup" {
			return fmt.Errorf("direct PE task_group_wait requires TaskGroup")
		}
		ok, failure, result := directPEResultElementTypes(expression.Type)
		if !result || ok != "Nil" || failure != "String" {
			return fmt.Errorf("direct PE task_group_wait returns Result[Nil,String]")
		}
		return validateArgument(0)
	case "builtin:await":
		if len(expression.Args) != 1 {
			return fmt.Errorf("direct PE await requires one Thread[T]")
		}
		thread, err := argument(0)
		if err != nil || thread == nil {
			return fmt.Errorf("direct PE await requires Thread[T]")
		}
		element, ok := directThreadElementType(thread.Type)
		if !ok || !equivalentKIRTypes(element, expression.Type) {
			return fmt.Errorf("direct PE await requires a matching Thread[T]")
		}
		return validateArgument(0)
	case "builtin:await_timeout":
		if len(expression.Args) != 2 {
			return fmt.Errorf("direct PE await_timeout requires Thread[T] and Int")
		}
		thread, err := argument(0)
		if err != nil || thread == nil {
			return fmt.Errorf("direct PE await_timeout requires Thread[T]")
		}
		duration, err := argument(1)
		if err != nil || duration == nil || duration.Type != "Int" {
			return fmt.Errorf("direct PE await_timeout requires Int milliseconds")
		}
		threadElement, threadOK := directThreadElementType(thread.Type)
		resultElement, failure, resultOK := directPEResultElementTypes(expression.Type)
		if !threadOK || !resultOK || failure != "String" || !equivalentKIRTypes(threadElement, resultElement) {
			return fmt.Errorf("direct PE await_timeout returns Result[T,String] matching its Thread[T]")
		}
		if err := validateArgument(0); err != nil {
			return err
		}
		return validateArgument(1)
	default:
		return fmt.Errorf("direct PE does not validate concurrency builtin %q", expression.CallTarget)
	}
}

func directPEWorkerForCall(name string, functions map[string]*kirPEFunction) (*kirPEFunction, error) {
	var worker *kirPEFunction
	for _, candidate := range functions {
		if candidate == nil || candidate.function.Name != name {
			continue
		}
		if worker != nil {
			return nil, fmt.Errorf("direct PE worker %q is overloaded", name)
		}
		worker = candidate
	}
	if worker == nil || !worker.function.Worker || len(worker.function.Params) != 0 {
		return nil, fmt.Errorf("direct PE thread spawn references unknown or invalid worker %q", name)
	}
	return worker, nil
}

func (lowerer *kirPEMachine) emitPEConcurrencyBuiltin(expression *kirPEExpression) error {
	if expression == nil {
		return fmt.Errorf("direct PE received a missing concurrency builtin")
	}
	machine := lowerer.machine
	args := expression.Args
	switch expression.CallTarget {
	case "builtin:thread_spawn":
		worker, err := lowerer.peWorkerForCall(expression, 0)
		if err != nil {
			return err
		}
		return lowerer.emitPEThreadAlloc(worker)
	case "builtin:task_group":
		if err := lowerer.emitArrayAlloc(3); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0xc7, 0x40, directTaskGroupCancelledOff, 0, 0, 0, 0,
			0x48, 0xc7, 0x40, directTaskGroupHeadOffset, 0, 0, 0, 0,
			0x48, 0xc7, 0x40, directTaskGroupTailOffset, 0, 0, 0, 0,
		)
		return nil
	case "builtin:task_spawn":
		worker, err := lowerer.peWorkerForCall(expression, 1)
		if err != nil {
			return err
		}
		if err := lowerer.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("invalid task group")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0x78, directTaskGroupCancelledOff, 0)
		if err := machine.emitConditionalJump(0x85, lowerer.runtimeFailureLabel("task group is cancelled")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xec, 16)
		machine.windowsStackDepth += 16
		machine.code = append(machine.code, 0x48, 0x89, 0x04, 0x24)
		if err := lowerer.emitPEThreadAlloc(worker); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x89, 0x44, 0x24, 0x08,
			0x48, 0x8b, 0x44, 0x24, 0x08,
			0x48, 0x8b, 0x54, 0x24, 0x00,
			0x48, 0x8b, 0x4a, directTaskGroupTailOffset,
			0x48, 0x85, 0xc9,
		)
		empty, linked := machine.newLabel(), machine.newLabel()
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
			0x48, 0x89, 0x42, directTaskGroupTailOffset,
			0x48, 0x8b, 0x44, 0x24, 0x08,
			0x48, 0x83, 0xc4, 16,
		)
		machine.windowsStackDepth -= 16
		return nil
	case "builtin:task_group_cancel":
		if err := lowerer.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("invalid task group")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xc7, 0x40, directTaskGroupCancelledOff, 1, 0, 0, 0)
		machine.emitMoveImmediate(0)
		return nil
	case "builtin:task_group_wait":
		return lowerer.emitPETaskGroupWait(expression, args[0])
	case "builtin:await":
		if err := lowerer.emitExpr(args[0]); err != nil {
			return err
		}
		return lowerer.emitPEWorkerAwait()
	case "builtin:await_timeout":
		if err := lowerer.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xec, 16)
		machine.windowsStackDepth += 16
		machine.code = append(machine.code, 0x48, 0x89, 0x04, 0x24)
		if err := lowerer.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, lowerer.runtimeFailureLabel("timeout duration cannot be negative")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24)
		if err := lowerer.emitPEWorkerAwait(); err != nil {
			return err
		}
		if err := machine.emitBoxCall(0); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 16)
		machine.windowsStackDepth -= 16
		return nil
	default:
		return fmt.Errorf("direct PE does not lower concurrency builtin %q", expression.CallTarget)
	}
}

func (lowerer *kirPEMachine) peWorkerForCall(expression *kirPEExpression, nameIndex int) (*kirPEFunction, error) {
	if expression == nil || nameIndex < 0 || nameIndex >= len(expression.Args) {
		return nil, fmt.Errorf("direct PE worker call has no literal name")
	}
	name, err := kirPEExpressionAt(lowerer.arena, expression.Args[nameIndex])
	if err != nil || name == nil || name.Kind != "string" {
		return nil, fmt.Errorf("direct PE worker call requires a literal name")
	}
	return directPEWorkerForCall(name.String, lowerer.program.byTarget)
}

func (lowerer *kirPEMachine) emitPEThreadAlloc(worker *kirPEFunction) error {
	if worker == nil {
		return fmt.Errorf("direct PE thread has no worker target")
	}
	if err := lowerer.emitArrayAlloc(5); err != nil {
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code, 0x48, 0x8d, 0x0d)
	if err := lowerer.machine.emitLabelDisplacement(worker.label); err != nil {
		return err
	}
	lowerer.machine.code = append(lowerer.machine.code,
		0x48, 0x89, 0x48, directThreadFunctionOffset,
		0x48, 0xc7, 0x40, directThreadDoneOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadResultOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadNextOffset, 0, 0, 0, 0,
		0x48, 0xc7, 0x40, directThreadCallSiteOffset, 0, 0, 0, 0,
	)
	return nil
}

func (lowerer *kirPEMachine) emitPEWorkerAwait() error {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("invalid thread")); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xec, 16)
	machine.windowsStackDepth += 16
	machine.code = append(machine.code,
		0x48, 0x89, 0x04, 0x24,
		0x48, 0x8b, 0x04, 0x24,
		0x48, 0x83, 0x78, directThreadDoneOffset, 0,
	)
	done := machine.newLabel()
	if err := machine.emitConditionalJump(0x85, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x40, directThreadFunctionOffset)
	if err := lowerer.emitPEIndirectCallRAX(); err != nil {
		return err
	}
	machine.code = append(machine.code,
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
		0x48, 0x83, 0xc4, 16,
	)
	machine.windowsStackDepth -= 16
	return nil
}

func (lowerer *kirPEMachine) emitPEIndirectCallRAX() error {
	machine := lowerer.machine
	adjust := byte(32 + ((16 - machine.windowsStackDepth%16) % 16))
	machine.code = append(machine.code, 0x48, 0x83, 0xec, adjust)
	machine.windowsStackDepth += int(adjust)
	machine.code = append(machine.code, 0xff, 0xd0)
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, adjust)
	machine.windowsStackDepth -= int(adjust)
	return nil
}

func (lowerer *kirPEMachine) emitPETaskGroupWait(expression *kirPEExpression, groupRef MIRRef) error {
	machine := lowerer.machine
	if err := lowerer.emitExpr(groupRef); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, lowerer.runtimeFailureLabel("invalid task group")); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xec, 16)
	machine.windowsStackDepth += 16
	machine.code = append(machine.code,
		0x48, 0x89, 0x44, 0x24, 0x08,
		0x48, 0x8b, 0x40, directTaskGroupHeadOffset,
		0x48, 0x89, 0x04, 0x24,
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
	machine.code = append(machine.code, 0x48, 0x8b, 0x04, 0x24)
	if err := lowerer.emitPEWorkerAwait(); err != nil {
		return err
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x04, 0x24,
		0x48, 0x8b, 0x40, directThreadNextOffset,
		0x48, 0x89, 0x04, 0x24,
	)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x08,
		0x48, 0x83, 0x78, directTaskGroupCancelledOff, 0,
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
	machine.windowsStackDepth -= 16
	return nil
}
