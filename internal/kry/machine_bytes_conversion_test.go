package kry

import (
	"fmt"
	"testing"
)

func bytesConversionPrograms() []struct{ name, source string } {
	programs := []struct{ name, source string }{
		{"round trip", `let data: Bytes = string_to_bytes("café\x00中👩")
println(len(data))
println(bytes_to_string(data))
let values: Array[UInt8] = u8_array(data)
println(len(values))
println(values[0])
println(values[5])
println(bytes_to_string(bytes_from_u8(values)))`},
		{"integer bytes", `let data: Bytes = bytes([0, 65, 127, 194, 128])
println(len(data))
println(len(bytes_to_string(data)))
let empty: Array[Int] = []
println(bytes_to_string(bytes(empty)))`},
		{"UTF-8 boundaries", `println(len(bytes_to_string(bytes([0, 127, 194, 128, 223, 191, 224, 160, 128, 237, 159, 191, 238, 128, 128, 240, 144, 128, 128, 244, 143, 191, 191]))))`},
		{"byte equality", `let a = bytes([0, 128, 255])
let b = bytes([0, 128, 255])
let c = bytes([0, 128, 254])
println(a == b)
println(a != c)
println(a == bytes([0]))`},
		{"invalid byte range", `let data: Bytes = bytes([1, 256])
println(len(data))`},
		{"negative byte", `let data: Bytes = bytes([-1])
println(len(data))`},
	}
	for _, sequence := range []string{
		"128", "192, 128", "193, 191", "194", "194, 65", "224, 159, 128",
		"237, 160, 128", "240, 143, 128, 128", "244, 144, 128, 128",
		"245, 128, 128, 128", "255", "226, 130", "240, 159, 145",
	} {
		programs = append(programs, struct{ name, source string }{
			"invalid " + sequence, fmt.Sprintf("println(bytes_to_string(bytes([%s])))", sequence),
		})
	}
	return programs
}

func TestDirectELFBytesConversionsMatchInterpreter(t *testing.T) {
	for _, test := range bytesConversionPrograms() {
		t.Run(test.name, func(t *testing.T) {
			assertDirectKIRMatchesInterpreter(t, test.source, "bytes-conversion")
		})
	}
}

func TestDirectPEBytesConversionsMatchInterpreter(t *testing.T) {
	for _, test := range bytesConversionPrograms() {
		t.Run(test.name, func(t *testing.T) {
			out, diagnostic, nativeOut, nativeErr, status := runDirectPEBuiltinOutcome(t, test.source, DefaultLimits())
			wantStatus, wantErr := 0, ""
			if diagnostic != nil {
				wantStatus, wantErr = 1, "kryndel: "+diagnostic.Message+"\n"
			}
			if nativeOut != out || nativeErr != wantErr || status != wantStatus {
				t.Fatalf("PE output/stderr/status = %q/%q/%d, want %q/%q/%d", nativeOut, nativeErr, status, out, wantErr, wantStatus)
			}
		})
	}
}
