package kry

import (
	"encoding/binary"
	"fmt"
)

// emitJSONObjectKeys returns the decoded, bytewise-sorted unique keys in a
// root JSON object. The array allocation callback accepts its element count in
// RAX and returns the private array in RAX. Native Json values are canonical:
// runtime json_parse normalizes object maps before marshaling, PE Json
// constants are canonicalized at lowering, and json_object_get preserves
// canonical subtrees. Therefore the source member count is already unique and
// can be bounded before allocation. A future direct json_parse implementation
// must preserve this invariant. Sorting and compaction still make the returned
// array explicitly unique and deterministic.
func (machine *directMachine) emitJSONObjectKeys(box func(uint64) error, allocateArray func() error, maxArrayElements int) error {
	if box == nil || allocateArray == nil {
		return fmt.Errorf("direct JSON object keys requires result and array allocators")
	}

	const frameSize = 128
	rootLeading := machine.newLabel()
	rootLeadingAdvance := machine.newLabel()
	firstPassDone := machine.newLabel()
	secondPassDone := machine.newLabel()
	rootTrailing := machine.newLabel()
	rootTrailingAdvance := machine.newLabel()
	rootTrailingDone := machine.newLabel()
	firstPass := machine.newLabel()
	parseError := machine.newLabel()
	typeError := machine.newLabel()
	limitError := machine.newLabel()
	dedupeLoop := machine.newLabel()
	dedupeUnique := machine.newLabel()
	dedupeBytes := machine.newLabel()
	dedupeDuplicate := machine.newLabel()
	dedupeDone := machine.newLabel()
	done := machine.newLabel()

	// Keep the source and all pass state out of registers used by the string
	// decoder, allocator, and String sorter.
	machine.code = append(machine.code,
		0x48, 0x81, 0xec, frameSize, 0x00, 0x00, 0x00, // sub rsp, 128
		0x48, 0x89, 0x44, 0x24, 0x20, // [rsp+32] = Json
		0x49, 0x89, 0xc0, // r8 = Json
		0x4d, 0x8b, 0x08, // r9 = Json byte length
		0x4c, 0x89, 0x4c, 0x24, 0x28, // [rsp+40] = Json byte length
		0x45, 0x31, 0xd2, // xor r10d, r10d
	)
	if err := machine.emitJump(rootLeading); err != nil {
		return err
	}
	if err := machine.bind(rootLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, parseError); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '{') // cmp al, '{'
	if err := machine.emitConditionalJump(0x85, typeError); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4c, 0x89, 0x54, 0x24, 0x30, // [rsp+48] = root object cursor
		0x49, 0xff, 0xc2, // inc r10, past '{'
		0x48, 0xc7, 0x44, 0x24, 0x38, 0x00, 0x00, 0x00, 0x00, // member count = 0
		0xc6, 0x44, 0x24, 0x64, 0x00, // after-comma flag = 0
	)
	if err := machine.emitJump(firstPass); err != nil {
		return err
	}
	if err := machine.bind(rootLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(rootLeading); err != nil {
		return err
	}
	if err := machine.bind(firstPass); err != nil {
		return err
	}

	if err := machine.emitJSONObjectKeysPass(false, firstPassDone, parseError); err != nil {
		return err
	}
	if err := machine.bind(firstPassDone); err != nil {
		return err
	}
	// Validate that the root object is followed only by JSON whitespace.
	machine.code = append(machine.code,
		0x49, 0xff, 0xc2, // inc r10, past root '}'
	)
	if err := machine.emitJump(rootTrailing); err != nil {
		return err
	}
	if err := machine.bind(rootTrailing); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xca, // cmp r10, r9
	)
	if err := machine.emitConditionalJump(0x87, parseError); err != nil {
		return err
	}
	if err := machine.emitConditionalJump(0x84, rootTrailingDone); err != nil {
		return err
	}
	// The previous conditional jump cannot identify whitespace. Reload the
	// current byte and use the shared JSON whitespace classifier instead.
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(rootTrailingAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(parseError); err != nil {
		return err
	}
	if err := machine.bind(rootTrailingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(rootTrailing); err != nil {
		return err
	}
	if err := machine.bind(rootTrailingDone); err != nil {
		return err
	}

	// Canonical Json guarantees that the raw count is the distinct-key count.
	// Check it before allocation so a large object cannot allocate a raw-member
	// array that is already known to exceed the result limit.
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x38, // rax = member count
	)
	if maxArrayElements < 0 {
		if err := machine.emitJump(limitError); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x48, 0xb9) // mov rcx, configured maximum
		var limit [8]byte
		binary.LittleEndian.PutUint64(limit[:], uint64(maxArrayElements))
		machine.code = append(machine.code, limit[:]...)
		machine.code = append(machine.code, 0x48, 0x39, 0xc8) // cmp rax, rcx
		if err := machine.emitConditionalJump(0x87, limitError); err != nil {
			return err
		}
	}
	if err := allocateArray(); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x44, 0x24, 0x40, // [rsp+64] = array
		0x48, 0xc7, 0x44, 0x24, 0x48, 0x00, 0x00, 0x00, 0x00, // decode index = 0
		0xc6, 0x44, 0x24, 0x64, 0x00, // after-comma flag = 0
		0x4c, 0x8b, 0x44, 0x24, 0x20, // r8 = source Json
		0x4c, 0x8b, 0x4c, 0x24, 0x28, // r9 = source length
		0x4c, 0x8b, 0x54, 0x24, 0x30, // r10 = root object cursor
		0x49, 0xff, 0xc2, // inc r10, past '{'
	)
	if err := machine.emitJSONObjectKeysPass(true, secondPassDone, parseError); err != nil {
		return err
	}
	if err := machine.bind(secondPassDone); err != nil {
		return err
	}

	// Sort the private raw-member array by UTF-8 bytes.
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0x24, 0x40) // rax = array
	if err := machine.emitArraySort("String"); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x89, 0x44, 0x24, 0x40, // [rsp+64] = sorted array
		0x48, 0xc7, 0x44, 0x24, 0x50, 0x00, 0x00, 0x00, 0x00, // read index = 0
		0x48, 0xc7, 0x44, 0x24, 0x58, 0x00, 0x00, 0x00, 0x00, // write index = 0
	)
	if err := machine.emitJump(dedupeLoop); err != nil {
		return err
	}
	if err := machine.bind(dedupeLoop); err != nil {
		return err
	}
	// rdx=array, rcx=read. Stop once read reaches the original array length.
	machine.code = append(machine.code,
		0x48, 0x8b, 0x54, 0x24, 0x40, // rdx = array
		0x48, 0x8b, 0x4c, 0x24, 0x50, // rcx = read index
		0x48, 0x3b, 0x0a, // cmp rcx, [rdx]
	)
	if err := machine.emitConditionalJump(0x83, dedupeDone); err != nil {
		return err
	}
	// r15 = candidate key.
	machine.code = append(machine.code, 0x4c, 0x8b, 0x7c, 0xca, 0x08)
	machine.code = append(machine.code,
		0x48, 0x8b, 0x4c, 0x24, 0x58, // rcx = write index
		0x48, 0x85, 0xc9, // test rcx, rcx
	)
	if err := machine.emitConditionalJump(0x84, dedupeUnique); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0xff, 0xc9, // dec rcx, previous index
		0x48, 0x8b, 0x7c, 0xca, 0x08, // rdi = previous key
		0x4c, 0x8b, 0x17, // r10 = previous byte length
		0x4d, 0x3b, 0x17, // cmp r10, [r15]
	)
	if err := machine.emitConditionalJump(0x85, dedupeUnique); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xdb) // xor r11d, r11d (byte index)
	if err := machine.emitJump(dedupeBytes); err != nil {
		return err
	}
	if err := machine.bind(dedupeBytes); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x4d, 0x39, 0xd3, // cmp r11, r10
	)
	if err := machine.emitConditionalJump(0x83, dedupeDuplicate); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x42, 0x0f, 0xb6, 0x44, 0x1f, 0x08, // movzx eax, byte [rdi+r11+8]
		0x43, 0x3a, 0x44, 0x1f, 0x08, // cmp al, byte [r15+r11+8]
	)
	if err := machine.emitConditionalJump(0x85, dedupeUnique); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc3) // inc r11
	if err := machine.emitJump(dedupeBytes); err != nil {
		return err
	}
	if err := machine.bind(dedupeDuplicate); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0xff, 0x44, 0x24, 0x50) // inc read index
	if err := machine.emitJump(dedupeLoop); err != nil {
		return err
	}
	if err := machine.bind(dedupeUnique); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x54, 0x24, 0x40, // rdx = array
		0x48, 0x8b, 0x4c, 0x24, 0x58, // rcx = write index
		0x4c, 0x89, 0x7c, 0xca, 0x08, // array[write] = candidate
		0x48, 0xff, 0x44, 0x24, 0x58, // inc write index
		0x48, 0xff, 0x44, 0x24, 0x50, // inc read index
	)
	if err := machine.emitJump(dedupeLoop); err != nil {
		return err
	}
	if err := machine.bind(dedupeDone); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x48, 0x8b, 0x44, 0x24, 0x58, // rax = unique count
		0x48, 0x8b, 0x54, 0x24, 0x40, // rdx = array
		0x48, 0x89, 0x02, // array length = unique count
	)
	if maxArrayElements < 0 {
		if err := machine.emitJump(limitError); err != nil {
			return err
		}
	} else {
		machine.code = append(machine.code, 0x48, 0xb9) // mov rcx, configured maximum
		var limit [8]byte
		binary.LittleEndian.PutUint64(limit[:], uint64(maxArrayElements))
		machine.code = append(machine.code, limit[:]...)
		machine.code = append(machine.code, 0x48, 0x39, 0xc8) // cmp rax, rcx
		if err := machine.emitConditionalJump(0x87, limitError); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xd0) // rax = array
	machine.code = append(machine.code, 0x48, 0x81, 0xc4, frameSize, 0x00, 0x00, 0x00)
	if err := box(0); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}

	for _, failure := range []struct {
		label   int
		message string
	}{{typeError, "JSON value is not an object"}, {limitError, "JSON object key count exceeds configured limit"}, {parseError, "invalid JSON object"}} {
		if err := machine.bind(failure.label); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x81, 0xc4, frameSize, 0x00, 0x00, 0x00)
		machine.emitStringAddress(failure.message)
		if err := box(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
	}
	return machine.bind(done)
}

// emitJSONObjectKeysPass emits one root-object member scan. The first pass
// counts source members and skips key spellings without allocating. The second
// pass decodes each key with emitJSONStringAtCursor and stores it into the
// already-sized private array.
func (machine *directMachine) emitJSONObjectKeysPass(decode bool, done, malformed int) error {
	member := machine.newLabel()
	memberAdvance := machine.newLabel()
	keyScan := machine.newLabel()
	keyEscape := machine.newLabel()
	keyClose := machine.newLabel()
	colon := machine.newLabel()
	colonAdvance := machine.newLabel()
	valueLeading := machine.newLabel()
	valueLeadingAdvance := machine.newLabel()
	valueScan := machine.newLabel()
	valueString := machine.newLabel()
	valueEscaped := machine.newLabel()
	valueEscapeStart := machine.newLabel()
	valueQuoteClose := machine.newLabel()
	valueOpenString := machine.newLabel()
	valueOpenNested := machine.newLabel()
	valueCloseNested := machine.newLabel()
	valueCloseNestedInner := machine.newLabel()
	valueComma := machine.newLabel()
	valueAdvance := machine.newLabel()
	afterValue := machine.newLabel()
	comma := machine.newLabel()
	memberNotClose := machine.newLabel()

	if err := machine.emitJump(member); err != nil {
		return err
	}
	if err := machine.bind(member); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(memberAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x85, memberNotClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x80, 0x7c, 0x24, 0x64, 0x00) // cmp byte [rsp+100], 0
	if err := machine.emitConditionalJump(0x85, malformed); err != nil {
		return err
	}
	if err := machine.emitJump(done); err != nil {
		return err
	}
	if err := machine.bind(memberNotClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x85, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0xc6, 0x44, 0x24, 0x64, 0x00) // after-comma flag = 0
	if decode {
		// The helper consumes the source from R8/R9 and returns a decoded String
		// in RAX while advancing R10 past the closing quote.
		machine.code = append(machine.code,
			0x4c, 0x8b, 0x44, 0x24, 0x20, // r8 = source Json
			0x4c, 0x8b, 0x4c, 0x24, 0x28, // r9 = source length
		)
		if err := machine.emitJSONStringAtCursor(func() error { return machine.emitJump(malformed) }); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x8b, 0x54, 0x24, 0x40, // rdx = array
			0x48, 0x8b, 0x4c, 0x24, 0x48, // rcx = decode index
			0x48, 0x89, 0x44, 0xca, 0x08, // array[index] = decoded String
			0x48, 0xff, 0x44, 0x24, 0x48, // inc decode index
			0x4c, 0x8b, 0x44, 0x24, 0x20, // restore r8 = source Json
			0x4c, 0x8b, 0x4c, 0x24, 0x28, // restore r9 = source length
		)
	} else {
		machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10, past opening quote
		if err := machine.emitJump(keyScan); err != nil {
			return err
		}
		if err := machine.bind(keyScan); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
		if err := machine.emitConditionalJump(0x83, malformed); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
		machine.code = append(machine.code, 0x3c, '\\')                         // cmp al, '\\'
		if err := machine.emitConditionalJump(0x84, keyEscape); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
		if err := machine.emitConditionalJump(0x84, keyClose); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
		if err := machine.emitJump(keyScan); err != nil {
			return err
		}
		if err := machine.bind(keyEscape); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x49, 0xff, 0xc2, // inc r10, past backslash
			0x4d, 0x39, 0xca, // cmp r10, r9
		)
		if err := machine.emitConditionalJump(0x83, malformed); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10, past escaped byte
		if err := machine.emitJump(keyScan); err != nil {
			return err
		}
		if err := machine.bind(keyClose); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x49, 0xff, 0xc2, // inc r10, past closing quote
			0x48, 0xff, 0x44, 0x24, 0x38, // inc member count
		)
	}

	if err := machine.emitJump(colon); err != nil {
		return err
	}
	if err := machine.bind(colon); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(colonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ':') // cmp al, ':'
	if err := machine.emitConditionalJump(0x85, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueLeading); err != nil {
		return err
	}
	if err := machine.bind(colonAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(colon); err != nil {
		return err
	}

	if err := machine.bind(valueLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(valueLeadingAdvance); err != nil {
		return err
	}
	for _, empty := range []byte{',', '}', ']'} {
		machine.code = append(machine.code, 0x3c, empty) // cmp al, empty value delimiter
		if err := machine.emitConditionalJump(0x84, malformed); err != nil {
			return err
		}
	}
	machine.code = append(machine.code,
		0x45, 0x31, 0xe4, // xor r12d, r12d (nested depth)
		0x45, 0x31, 0xed, // xor r13d, r13d (in string)
		0x45, 0x31, 0xf6, // xor r14d, r14d (escape)
	)
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(valueLeadingAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueLeading); err != nil {
		return err
	}

	if err := machine.bind(valueScan); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	machine.code = append(machine.code, 0x45, 0x85, 0xed)                   // test r13d, r13d
	if err := machine.emitConditionalJump(0x85, valueString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, valueOpenString); err != nil {
		return err
	}
	for _, delimiter := range []byte{'[', '{'} {
		machine.code = append(machine.code, 0x3c, delimiter)
		if err := machine.emitConditionalJump(0x84, valueOpenNested); err != nil {
			return err
		}
	}
	for _, delimiter := range []byte{']', '}'} {
		machine.code = append(machine.code, 0x3c, delimiter)
		if err := machine.emitConditionalJump(0x84, valueCloseNested); err != nil {
			return err
		}
	}
	machine.code = append(machine.code, 0x3c, ',') // cmp al, ','
	if err := machine.emitConditionalJump(0x84, valueComma); err != nil {
		return err
	}
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x85, 0xf6) // test r14d, r14d
	if err := machine.emitConditionalJump(0x85, valueEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '\\') // cmp al, '\\'
	if err := machine.emitConditionalJump(0x84, valueEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '"') // cmp al, '"'
	if err := machine.emitConditionalJump(0x84, valueQuoteClose); err != nil {
		return err
	}
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueEscaped); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xf6) // xor r14d, r14d
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueEscapeStart); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbe, 0x01, 0x00, 0x00, 0x00) // mov r14d, 1
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueQuoteClose); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x45, 0x31, 0xed) // xor r13d, r13d
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueOpenString); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x41, 0xbd, 0x01, 0x00, 0x00, 0x00) // mov r13d, 1
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueOpenNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc4) // inc r12
	if err := machine.emitJump(valueAdvance); err != nil {
		return err
	}
	if err := machine.bind(valueCloseNested); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, valueCloseNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, ']') // a root-level ']' cannot end an object member value
	if err := machine.emitConditionalJump(0x84, malformed); err != nil {
		return err
	}
	if err := machine.emitJump(afterValue); err != nil {
		return err
	}
	if err := machine.bind(valueCloseNestedInner); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x49, 0xff, 0xcc, // dec r12
		0x49, 0xff, 0xc2, // inc r10, past nested close
		0x4d, 0x85, 0xe4, // test r12, r12
	)
	if err := machine.emitConditionalJump(0x84, afterValue); err != nil {
		return err
	}
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(valueComma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x85, 0xe4) // test r12, r12
	if err := machine.emitConditionalJump(0x85, valueAdvance); err != nil {
		return err
	}
	if err := machine.emitJump(afterValue); err != nil {
		return err
	}
	if err := machine.bind(valueAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(valueScan); err != nil {
		return err
	}
	if err := machine.bind(afterValue); err != nil {
		return err
	}
	// After a value, only a comma or the root object close is valid. Whitespace
	// is skipped here before the next member loop checks the delimiter.
	afterValueLeading := machine.newLabel()
	afterValueAdvance := machine.newLabel()
	if err := machine.bind(afterValueLeading); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4d, 0x39, 0xca) // cmp r10, r9
	if err := machine.emitConditionalJump(0x83, malformed); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x43, 0x0f, 0xb6, 0x44, 0x10, 0x08) // movzx eax, byte [r8+r10+8]
	if err := machine.emitJSONWhitespaceBranch(afterValueAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0x3c, ',', // cmp al, ','
	)
	if err := machine.emitConditionalJump(0x84, comma); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x3c, '}') // cmp al, '}'
	if err := machine.emitConditionalJump(0x84, done); err != nil {
		return err
	}
	if err := machine.emitJump(malformed); err != nil {
		return err
	}
	if err := machine.bind(afterValueAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	if err := machine.emitJump(afterValueLeading); err != nil {
		return err
	}
	if err := machine.bind(comma); err != nil {
		return err
	}
	machine.code = append(machine.code,
		0xc6, 0x44, 0x24, 0x64, 0x01, // after-comma flag = 1
		0x49, 0xff, 0xc2, // inc r10, past comma
	)
	if err := machine.emitJump(member); err != nil {
		return err
	}
	if err := machine.bind(memberAdvance); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x49, 0xff, 0xc2) // inc r10
	return machine.emitJump(member)
}
