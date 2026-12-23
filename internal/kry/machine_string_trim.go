package kry

// Find the byte bounds of strings.TrimSpace. RAX receives the trimmed length
// and RDX the start offset. Valid UTF-8 strings are guaranteed by construction.
func (machine *directMachine) emitStringTrimBounds() error {
	loop, nonspace, ascii, done := machine.newLabel(), machine.newLabel(), machine.newLabel(), machine.newLabel()
	groups := []struct {
		first byte
		width byte
		ends  [][]byte
	}{
		{0xc2, 2, [][]byte{{0x85}, {0xa0}}},
		{0xe1, 3, [][]byte{{0x9a, 0x80}}},
		{0xe2, 3, [][]byte{{0x80, 0x80}, {0x80, 0x81}, {0x80, 0x82}, {0x80, 0x83}, {0x80, 0x84}, {0x80, 0x85}, {0x80, 0x86}, {0x80, 0x87}, {0x80, 0x88}, {0x80, 0x89}, {0x80, 0x8a}, {0x80, 0xa8}, {0x80, 0xa9}, {0x80, 0xaf}, {0x81, 0x9f}}},
		{0xe3, 3, [][]byte{{0x80, 0x80}}},
	}
	groupLabels := make([]int, len(groups))
	for index := range groups {
		groupLabels[index] = machine.newLabel()
	}
	machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x4d, 0x8b, 0x08, 0x31, 0xc9, 0x48, 0xc7, 0xc2, 0xff, 0xff, 0xff, 0xff, 0x45, 0x31, 0xd2)
	if err := machine.bind(loop); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc9)
	if err := machine.emitConditionalJump(0x83, done); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x0f, 0xb6, 0x5c, 0x08, 0x08, 0x41, 0x80, 0xfb, 0x20)
	if err := machine.emitConditionalJump(0x84, ascii); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfb, 0x09)
	if err := machine.emitConditionalJump(0x82, nonspace); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0x80, 0xfb, 0x0d)
	if err := machine.emitConditionalJump(0x86, ascii); err != nil {
		return err
	}
	for index, group := range groups {
		machine.code = append(machine.code, 0x41, 0x80, 0xfb, group.first)
		if err := machine.emitConditionalJump(0x84, groupLabels[index]); err != nil {
			return err
		}
	}
	if err := machine.emitJump(nonspace); err != nil {
		return err
	}
	for index, group := range groups {
		if err := machine.bind(groupLabels[index]); err != nil {
			return err
		}
		// Check the remaining length before reading continuation bytes.
		machine.code = append(machine.code, 0x4c, 0x89, 0xc8, 0x48, 0x29, 0xc8, 0x48, 0x83, 0xf8, group.width)
		if err := machine.emitConditionalJump(0x82, nonspace); err != nil {
			return err
		}
		matched := machine.newLabel()
		for _, ending := range group.ends {
			next := machine.newLabel()
			for offset, value := range ending {
				machine.code = append(machine.code, 0x41, 0x80, 0x7c, 0x08, byte(9+offset), value)
				if err := machine.emitConditionalJump(0x85, next); err != nil {
					return err
				}
			}
			if err := machine.emitJump(matched); err != nil {
				return err
			}
			if err := machine.bind(next); err != nil {
				return err
			}
		}
		if err := machine.emitJump(nonspace); err != nil {
			return err
		}
		if err := machine.bind(matched); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc1, group.width)
		if err := machine.emitJump(loop); err != nil {
			return err
		}
	}
	if err := machine.bind(ascii); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0xc1)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(nonspace); err != nil {
		return err
	}
	// Set the first nonspace once, and update the end after every byte.
	machine.code = append(machine.code, 0x48, 0x83, 0xfa, 0xff, 0x48, 0x0f, 0x44, 0xd1, 0x48, 0xff, 0xc1, 0x49, 0x89, 0xca)
	if err := machine.emitJump(loop); err != nil {
		return err
	}
	if err := machine.bind(done); err != nil {
		return err
	}
	// All-whitespace input keeps end zero and gets start zero as well.
	ready := machine.newLabel()
	machine.code = append(machine.code, 0x48, 0x83, 0xfa, 0xff)
	if err := machine.emitConditionalJump(0x85, ready); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x31, 0xd2)
	if err := machine.bind(ready); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x89, 0xd0, 0x48, 0x29, 0xd0)
	return nil
}

// Avoid copying an unchanged String and use the shared empty literal for an
// entirely whitespace input. R8 still holds the source pointer.
func (machine *directMachine) emitStringTrimShortcut(empty, reuse int) error {
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x39, 0xc8)
	return machine.emitConditionalJump(0x84, reuse)
}

func (machine *directMachine) emitStringTrimShortcuts(empty, reuse, done int) error {
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(empty); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08)
	machine.emitStringAddress("")
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x08, 0x4c, 0x89, 0xc0)
	return machine.bind(done)
}

func (builder *kirDirectBuilder) emitStringTrim(argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x50)
	if err := machine.emitStringTrimBounds(); err != nil {
		return err
	}
	empty, reuse, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.emitStringTrimShortcut(empty, reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52, 0x50, 0x48, 0x83, 0xc0, 0x08)
	if err := machine.emitConditionalJump(0x82, machine.trapLabel); err != nil {
		return err
	}
	if err := machine.emitELFHeapAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0x89, 0x08, 0x48, 0x8b, 0x54, 0x24, 0x08)
	if err := machine.emitStringSliceCopy(); err != nil {
		return err
	}
	return machine.emitStringTrimShortcuts(empty, reuse, done)
}

func (lowerer *kirPEMachine) emitStringTrim(argument MIRRef) error {
	if err := lowerer.emitExpr(argument); err != nil {
		return err
	}
	machine := lowerer.machine
	machine.code = append(machine.code, 0x50)
	machine.windowsStackDepth += 8
	if err := machine.emitStringTrimBounds(); err != nil {
		return err
	}
	empty, reuse, done := machine.newLabel(), machine.newLabel(), machine.newLabel()
	if err := machine.emitStringTrimShortcut(empty, reuse); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x52, 0x50)
	machine.windowsStackDepth += 16
	defer func() { machine.windowsStackDepth -= 24 }()
	if err := lowerer.emitByteBufferFromLength(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x54, 0x24, 0x08)
	if err := machine.emitStringSliceCopy(); err != nil {
		return err
	}
	return machine.emitStringTrimShortcuts(empty, reuse, done)
}
