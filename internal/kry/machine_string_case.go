package kry

import (
	"encoding/binary"
	"sync"
	"unicode"
)

var caseTableOnce sync.Once
var caseTables [2]string

// The table contains sorted pairs of Unicode scalar values. Keeping it in
// read-only data lets both native targets use the same Unicode version as Go.
func nativeCaseTable(upper bool) string {
	caseTableOnce.Do(func() {
		var tables [2][]byte
		for r := rune(0); r <= unicode.MaxRune; r++ {
			for index, mapped := range [2]rune{unicode.ToLower(r), unicode.ToUpper(r)} {
				if mapped != r {
					tables[index] = binary.LittleEndian.AppendUint32(tables[index], uint32(r))
					tables[index] = binary.LittleEndian.AppendUint32(tables[index], uint32(mapped))
				}
			}
		}
		for index := range tables {
			caseTables[index] = string(tables[index])
		}
	})
	if upper {
		return caseTables[1]
	}
	return caseTables[0]
}

// Decode one UTF-8 scalar at RCX in the String at R8, advance RCX, and
// translate it through the table at R10. R11D receives the mapped scalar.
// R8, R9 (source length), R10, RCX and R12 remain live across this operation.
func (machine *directMachine) emitCaseStep(upper bool) error {
	branches := [4]int{machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()}
	decoded, search, less, greater, found, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	ascii := machine.newLabel()
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x5c, 0x08, 0x08)
	for index, threshold := range []byte{0x80, 0xe0, 0xf0} {
		machine.code = append(machine.code, 0x41, 0x80, 0xfb, threshold)
		if err := machine.emitConditionalJump(0x82, branches[index]); err != nil {
			return err
		}
	}
	if err := machine.emitJump(branches[3]); err != nil {
		return err
	}
	for index, mask := range []byte{0x7f, 0x1f, 0x0f, 0x07} {
		if err := machine.bind(branches[index]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x83, 0xe3, mask)
		for offset := 1; offset <= index; offset++ {
			machine.code = append(machine.code, 0x41, 0xc1, 0xe3, 0x06, 0x41, 0x0f, 0xb6, 0x54, 0x08, byte(8+offset),
				0x83, 0xe2, 0x3f, 0x41, 0x09, 0xd3)
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc1, byte(index+1))
		if err := machine.emitJump(decoded); err != nil {
			return err
		}
	}
	if err := machine.bind(decoded); err != nil {
		return err
	}
	// ASCII case conversion needs no table lookup.
	machine.code = append(machine.code, 0x41, 0x81, 0xfb, 0x80, 0, 0, 0)
	if err := machine.emitConditionalJump(0x82, ascii); err != nil {
		return err
	}
	// Binary search [RDI, RSI) in the packed table.
	machine.code = append(machine.code, 0x31, 0xff, 0x49, 0x8b, 0x32, 0x48, 0xc1, 0xee, 0x03)
	if err := machine.bind(search); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x39, 0xf7)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x14, 0x37, 0x48, 0xd1, 0xea, 0x45, 0x3b, 0x5c, 0xd2, 0x08)
	if err := machine.emitConditionalJump(0x82, less); err != nil {
		return err
	}
	if err := machine.emitConditionalJump(0x87, greater); err != nil {
		return err
	}
	if err := machine.emitJump(found); err != nil {
		return err
	}
	if err := machine.bind(less); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xd6)
	if err := machine.emitJump(search); err != nil {
		return err
	}
	if err := machine.bind(greater); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8d, 0x7a, 0x01)
	if err := machine.emitJump(search); err != nil {
		return err
	}
	if err := machine.bind(found); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x8b, 0x5c, 0xd2, 0x0c)
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(ascii); err != nil {
		return err
	}
	low, high := byte('A'), byte('Z')
	if upper {
		low, high = 'a', 'z'
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfb, low)
	if err := machine.emitConditionalJump(0x82, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfb, high)
	if err := machine.emitConditionalJump(0x87, done); err != nil {
		return err
	}
	if upper {
		machine.code = append(machine.code, 0x41, 0x83, 0xeb, 0x20)
	} else {
		machine.code = append(machine.code, 0x41, 0x83, 0xc3, 0x20)
	}
	return machine.bind(done)
}

// Visit the source twice, first to determine the exact byte length and then
// to write the UTF-8 output. R12 holds the length or the destination cursor.
func (machine *directMachine) emitCaseWalk(write, upper bool) error {
	loop, done := machine.newLabel(), machine.newLabel()
	widths := [4]int{machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()}
	next := machine.newLabel()
	sourceOffset, tableOffset := byte(16), byte(8)
	if write {
		sourceOffset, tableOffset = 24, 16
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x44, 0x24, sourceOffset,
		0x4c, 0x8b, 0x54, 0x24, tableOffset, 0x4d, 0x8b, 0x08, 0x31, 0xc9)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	if err := machine.emitCaseStep(upper); err != nil {
		return err
	}
	for index, threshold := range []uint32{0x80, 0x800, 0x10000} {
		machine.code = append(machine.code, 0x41, 0x81, 0xfb)
		machine.code = binary.LittleEndian.AppendUint32(machine.code, threshold)
		if err := machine.emitConditionalJump(0x82, widths[index]); err != nil {
			return err
		}
	}
	if err := machine.emitJump(widths[3]); err != nil {
		return err
	}
	for index, label := range widths {
		if err := machine.bind(label); err != nil {
			return err
		}
		width := index + 1
		if write {
			for position := width - 1; position >= 0; position-- {
				machine.code = append(machine.code, 0x44, 0x89, 0xda) // edx = scalar
				if position > 0 {
					machine.code = append(machine.code, 0xc1, 0xea, byte(position*6))
				}
				if position < width-1 {
					machine.code = append(machine.code, 0x83, 0xe2, 0x3f, 0x83, 0xca, 0x80)
				} else if width > 1 {
					prefix := []byte{0, 0xc0, 0xe0, 0xf0}[width-1]
					machine.code = append(machine.code, 0x83, 0xca, prefix)
				}
				machine.code = append(machine.code, 0x41, 0x88, 0x14, 0x24, 0x49, 0xff, 0xc4)
			}
		} else {
			machine.code = append(machine.code, 0x49, 0x83, 0xc4, byte(width))
			if err := machine.emitConditionalJump(0x80, machine.trapLabel); err != nil {
				return err
			}
		}
		if err := machine.emitJump(next); err != nil {
			return err
		}
	}
	if err := machine.bind(next); err != nil {
		return err
	}
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	return machine.bind(done)
}

func (machine *directMachine) emitCasePrepare(upper bool) error {
	machine.code = append(machine.code, 0x50) // source
	machine.emitStringAddress(nativeCaseTable(upper))
	machine.code = append(machine.code, 0x50, 0x41, 0x54, 0x45, 0x31, 0xe4) // table, saved R12, length = 0
	if err := machine.emitCaseWalk(false, upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xe0) // RAX = output length
	return nil
}

func (machine *directMachine) emitCaseFinish(upper bool) error {
	machine.code = append(machine.code, 0x50, 0x4c, 0x8d, 0x60, 0x08) // save result, R12 = data
	if err := machine.emitCaseWalk(true, upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x58, 0x41, 0x5c, 0x48, 0x83, 0xc4, 0x10)
	return nil
}

func (builder *kirDirectBuilder) emitStringCase(argument *KIRExpr, upper bool) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	if err := machine.emitCasePrepare(upper); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x59, 0x48, 0x89, 0x08)
	return machine.emitCaseFinish(upper)
}

func (lowerer *kirPEMachine) emitStringCase(argument MIRRef, upper bool) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	depth := machine.windowsStackDepth
	defer func() { machine.windowsStackDepth = depth }()
	if err := machine.emitCasePrepare(upper); err != nil {
		return err
	}
	machine.windowsStackDepth += 24
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	return machine.emitCaseFinish(upper)
}
