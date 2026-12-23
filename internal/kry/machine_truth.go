package kry

// emitTruthValue converts the value in RAX to a normalized Bool. Strings,
// Bytes and arrays store their length in the first word of the object.
func (machine *directMachine) emitTruthValue(typeName string) {
	if typeName == "Float" {
		machine.code = append(machine.code, 0x48, 0xd1, 0xe0) // discard the sign of zero
	}
	if typeName == "String" || typeName == "Bytes" {
		machine.code = append(machine.code, 0x48, 0x8b, 0x00) // mov rax, [rax]
	} else {
		name, _, container := parseKIRContainerType(typeName)
		if container {
			switch name {
			case "Array":
				machine.code = append(machine.code, 0x48, 0x8b, 0x00)
			case "Result":
				// A successful result has tag zero.
				machine.code = append(machine.code, 0x48, 0x83, 0x38, 0, 0x0f, 0x94, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
				return
			case "Map", "Set":
				// Maps and sets are always truthy, including empty ones.
				machine.emitMoveImmediate(1)
				return
			}
		}
	}
	machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x95, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
}
