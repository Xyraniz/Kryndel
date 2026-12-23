package kry

import "fmt"

// Find a key in the map at R8. R10 holds the key. Return the word index
// in RAX, or -1 when absent. R8 and R10 are preserved.
func (machine *directMachine) emitPEMapFind(stringKey bool) error {
	return machine.emitWordFind(stringKey, 2)
}

// Find a word in an array-like object. Stride is the number of words per item.
func (machine *directMachine) emitWordFind(stringKey bool, stride byte) error {
	loop, next, found, missing, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	machine.code = append(machine.code, 0x4d, 0x8b, 0x08, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, missing); err != nil {
		return err
	}
	if stringKey {
		bytesLoop := machine.newLabel()
		machine.code = append(machine.code, 0x49, 0x8b, 0x74, 0xc8, 0x08, 0x48, 0x8b, 0x06, 0x49, 0x3b, 0x02)
		if err := machine.emitConditionalJump(0x85, next); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x31, 0xff)
		if err := machine.bind(bytesLoop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x39, 0xc7)
		if err := machine.emitConditionalJump(0x84, found); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x8a, 0x54, 0x3e, 0x08, 0x41, 0x3a, 0x54, 0x3a, 0x08)
		if err := machine.emitConditionalJump(0x85, next); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0xff, 0xc7)
		if err := machine.emitJump(bytesLoop); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x49, 0x8b, 0x44, 0xc8, 0x08, 0x4c, 0x39, 0xd0)
		if err := machine.emitConditionalJump(0x84, found); err != nil {
			return err
		}
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc1, stride)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(found); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc8)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(missing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	return machine.bind(done)
}

func (lowerer *kirPEMachine) emitMapLiteral(expression *kirPEExpression) error {
	keyType, _, ok := directPEMapTypes(expression.Type)
	if !ok || len(expression.MapKeys) != len(expression.Values) {
		return fmt.Errorf("direct PE map literal has invalid entries")
	}
	machine := lowerer.machine
	if err := lowerer.emitArrayAlloc(2 * len(expression.MapKeys)); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xc7, 0x00, 0, 0, 0, 0, 0x50)
	machine.windowsStackDepth += 8
	defer func() { machine.windowsStackDepth -= 8 }()
	for index, key := range expression.MapKeys {
		if err := lowerer.emitExpr(key); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
		if err := lowerer.emitExpr(expression.Values[index]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x54, 0x24, 0x08)
		machine.windowsStackDepth += 8
		if err := machine.emitPEMapFind(keyType == "String"); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x89, lowerer.runtimeFailureLabel("duplicate map key")); err != nil {
			return err
		}
		// Retain the value in R10 while the array store uses RDX.
		machine.code = append(machine.code, 0x41, 0x5a, 0x58)
		machine.windowsStackDepth -= 16
		lowerer.emitArrayStore(index * 2)
		machine.code = append(machine.code, 0x4c, 0x89, 0xd0)
		lowerer.emitArrayStore(index*2 + 1)
		machine.code = append(machine.code, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0xc7, 0x01,
			byte((index+1)*2), byte((index+1)*2>>8), byte((index+1)*2>>16), byte((index+1)*2>>24))
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

func (lowerer *kirPEMachine) emitMapBuiltin(expression *kirPEExpression) error {
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	mapExpr, err := kirPEExpressionAt(lowerer.arena, expression.Args[0])
	if err != nil || mapExpr == nil {
		return fmt.Errorf("direct PE map operation is missing its map")
	}
	keyType, _, ok := directPEMapTypes(mapExpr.Type)
	if !ok {
		return fmt.Errorf("direct PE map operation has an unsupported type")
	}
	for _, argument := range expression.Args {
		if err := lowerer.emitExpr(argument); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		machine.windowsStackDepth += 8
	}
	if len(expression.Args) == 3 {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x10, 0x4c, 0x8b, 0x54, 0x24, 0x08)
	} else {
		machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, 0x08, 0x4c, 0x8b, 0x14, 0x24)
	}
	if err := machine.emitPEMapFind(keyType == "String"); err != nil {
		return err
	}
	switch expression.CallTarget {
	case "builtin:map_contains_key":
		machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x99, 0xc0, 0x48, 0x0f, 0xb6, 0xc0, 0x48, 0x83, 0xc4, 0x10)
		return nil
	case "builtin:map_get":
		missing, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, missing); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x8b, 0x44, 0xc0, 0x10, 0x48, 0x83, 0xc4, 0x10)
		machine.windowsStackDepth -= 16
		if err := lowerer.emitSome(); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(missing); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10, 0x31, 0xc0)
		return machine.bind(done)
	case "builtin:map_insert", "builtin:map_remove":
		return lowerer.emitMapChange(expression.CallTarget == "builtin:map_insert")
	}
	return fmt.Errorf("unknown direct PE map operation")
}

// The input stack contains the index returned by map_find followed by the
// evaluated arguments. Allocate a new map and copy the pairs in their order.
func (lowerer *kirPEMachine) emitMapChange(insert bool) error {
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	mapOffset, cleanup := byte(0x10), byte(0x18)
	if insert {
		mapOffset, cleanup = 0x18, 0x20
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, mapOffset, 0x48, 0x8b, 0x00, 0x48, 0x83, 0x3c, 0x24, 0x00)
	allocated, existing, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if insert {
		if err := machine.emitConditionalJump(0x89, allocated); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc0, 0x02)
	} else {
		if err := machine.emitConditionalJump(0x88, existing); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xe8, 0x02)
	}
	if err := machine.bind(allocated); err != nil {
		return err
	}
	if err := lowerer.emitArrayAllocFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, mapOffset, 0x4c, 0x8b, 0x0c, 0x24, 0x31, 0xc9, 0x31, 0xd2)
	loop, skip, copied := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0x3b, 0x08)
	if err := machine.emitConditionalJump(0x83, copied); err != nil {
		return err
	}
	if !insert {
		machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
		if err := machine.emitConditionalJump(0x84, skip); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x4d, 0x8b, 0x54, 0xc8, 0x08, 0x4d, 0x8b, 0x5c, 0xc8, 0x10,
		0x4c, 0x89, 0x54, 0xd0, 0x08, 0x4c, 0x89, 0x5c, 0xd0, 0x10, 0x48, 0x83, 0xc2, 0x02)
	if err := machine.bind(skip); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc1, 0x02)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(copied); err != nil {
		return err
	}
	if insert {
		replace, finished := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x4d, 0x85, 0xc9)
		if err := machine.emitConditionalJump(0x89, replace); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x4c, 0x8b, 0x54, 0x24, 0x10, 0x4c, 0x8b, 0x5c, 0x24, 0x08,
			0x4c, 0x89, 0x54, 0xd0, 0x08, 0x4c, 0x89, 0x5c, 0xd0, 0x10)
		if err := machine.emitJump(finished); err != nil {
			return err
		}
		if err := machine.bind(replace); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x4c, 0x8b, 0x5c, 0x24, 0x08, 0x4e, 0x89, 0x5c, 0xc8, 0x10)
		if err := machine.bind(finished); err != nil {
			return err
		}
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(existing); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, mapOffset)
	if err := machine.bind(done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, cleanup)
	return nil
}
