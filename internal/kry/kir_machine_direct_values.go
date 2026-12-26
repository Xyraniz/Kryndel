package kry

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

type directELFUnsupportedResultErrorPayload struct {
	typeName string
}

func (err *directELFUnsupportedResultErrorPayload) Error() string {
	return fmt.Sprintf("direct ELF backend cannot report result_unwrap error payload type %s; supported error payload types are String, Int, UInt, and Bool", err.typeName)
}

func isDirectELFUnsupportedResultErrorPayload(err error) bool {
	var payloadError *directELFUnsupportedResultErrorPayload
	return errors.As(err, &payloadError)
}

func validateDirectKIRBuiltinCall(expression *KIRExpr, args []*KIRExpr, document kirExecMetadataProvider) error {
	if expression == nil {
		return fmt.Errorf("invalid KIR executable: nil direct builtin")
	}
	unsupported := func() error {
		return fmt.Errorf("%w: direct KIR ELF does not lower builtin %q with this signature", errKIRSubsetUnsupported, expression.Name)
	}
	container := func(encoded, expected string, count int) ([]string, bool) {
		name, arguments, composite := parseKIRContainerType(encoded)
		return arguments, composite && name == expected && len(arguments) == count
	}
	integer := func(encoded string) bool {
		return encoded == "Int" || strings.HasPrefix(encoded, "UInt")
	}
	supportedPrint := func(encoded string) bool {
		return encoded == "Int" || encoded == "Bool" || encoded == "Nil" || encoded == "String" || encoded == "Bytes" || encoded == "UInt8" || encoded == "UInt16" || encoded == "UInt32" || encoded == "UInt64" || findKIREnum(document, encoded) != nil
	}
	supportedEqual := func(encoded string) bool {
		return supportedPrint(encoded) || encoded == "Nil"
	}
	singleArg := func() bool { return len(args) == 1 && args[0] != nil }
	if len(args) > 0 {
		for _, argument := range args {
			if argument == nil || !directKIRTypeSupported(argument.Type, document) {
				return unsupported()
			}
		}
	}
	switch expression.Name {
	case "json_kind":
		if !singleArg() || args[0].Type != "Json" || expression.Type != "String" {
			return unsupported()
		}
	case "json_is_null":
		if !singleArg() || args[0].Type != "Json" || expression.Type != "Bool" {
			return unsupported()
		}
	case "json_array_get":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0].Type != "Json" || args[1].Type != "Int" || !ok || result[0] != "Json" || result[1] != "String" {
			return unsupported()
		}
	case "json_object_get":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0].Type != "Json" || args[1].Type != "String" || !ok || result[0] != "Json" || result[1] != "String" {
			return unsupported()
		}
	case "json_object_keys":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "Array[String]" || result[1] != "String" {
			return unsupported()
		}
	case "json_object_keys_allowed":
		if len(args) != 2 || args[0].Type != "Json" || args[1].Type != "String" || expression.Type != "Bool" {
			return unsupported()
		}
	case "json_object_fields_empty_except":
		if len(args) != 4 || args[0].Type != "Json" || args[1].Type != "String" || args[2].Type != "String" || args[3].Type != "String" || expression.Type != "Bool" {
			return unsupported()
		}
	case "json_stringify":
		if !singleArg() || args[0].Type != "Json" || expression.Type != "String" {
			return unsupported()
		}
	case "json_bool":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "Bool" || result[1] != "String" {
			return unsupported()
		}
	case "json_string":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "json_array_len":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "Int" || result[1] != "String" {
			return unsupported()
		}
	case "json_int":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "Int" || result[1] != "String" {
			return unsupported()
		}
	case "json_uint":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Json" || !ok || result[0] != "UInt64" || result[1] != "String" {
			return unsupported()
		}
	case "poly_register", "poly_reorder", "poly_dispatch":
		want := []string{"String", "String"}
		if expression.Name == "poly_register" {
			want = append(want, "Int")
		}
		if expression.Name == "poly_reorder" {
			want = append(want, "String")
		}
		result, ok := container(expression.Type, "Result", 2)
		value := "Nil"
		if expression.Name == "poly_dispatch" {
			value = "String"
		}
		if len(args) != len(want) || !ok || result[0] != value || result[1] != "String" {
			return unsupported()
		}
		for i, typ := range want {
			if args[i].Type != typ {
				return unsupported()
			}
		}
	case "datetime_now":
		if len(args) != 0 || expression.Type != "String" {
			return unsupported()
		}
	case "datetime_unix_ms":
		if len(args) != 0 || expression.Type != "Int" {
			return unsupported()
		}
	case "sleep_ms":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Int" || !ok || result[0] != "Nil" || result[1] != "String" {
			return unsupported()
		}
	case "yield_now":
		if len(args) != 0 || expression.Type != "Nil" {
			return unsupported()
		}
	case "print", "println":
		if !singleArg() || !supportedPrint(args[0].Type) || expression.Type != "Nil" {
			return unsupported()
		}
	case "str":
		if !singleArg() || !(supportedPrint(args[0].Type) || args[0].Type == "Nil") || expression.Type != "String" {
			return unsupported()
		}
	case "int":
		if !singleArg() || !(integer(args[0].Type) || args[0].Type == "Float" || args[0].Type == "Bool" || args[0].Type == "String") || expression.Type != "Int" {
			return unsupported()
		}
	case "float":
		if !singleArg() || (args[0].Type != "Int" && args[0].Type != "Float") || expression.Type != "Float" {
			return unsupported()
		}
	case "sqrt":
		if !singleArg() || (args[0].Type != "Int" && args[0].Type != "Float") || expression.Type != "Float" {
			return unsupported()
		}
	case "log", "log10", "log2", "exp", "sin", "cos", "tan":
		if !singleArg() || args[0].Type != "Float" || expression.Type != "Float" {
			return unsupported()
		}
	case "atan", "atan2", "pow":
		want := 1
		if expression.Name == "atan2" || expression.Name == "pow" {
			want = 2
		}
		if len(args) != want || expression.Type != "Float" {
			return unsupported()
		}
		for _, argument := range args {
			if argument.Type != "Float" {
				return unsupported()
			}
		}
	case "floor", "ceil", "round", "trunc":
		if !singleArg() || args[0].Type != "Float" || expression.Type != "Int" {
			return unsupported()
		}
	case "is_nan", "is_finite":
		if !singleArg() || args[0].Type != "Float" || expression.Type != "Bool" {
			return unsupported()
		}
	case "bool":
		if !singleArg() || expression.Type != "Bool" {
			return unsupported()
		}
		_, array := container(args[0].Type, "Array", 1)
		_, option := container(args[0].Type, "Option", 1)
		_, result := container(args[0].Type, "Result", 2)
		_, mapping := container(args[0].Type, "Map", 2)
		_, set := container(args[0].Type, "Set", 1)
		if !integer(args[0].Type) && args[0].Type != "Float" && args[0].Type != "Bool" && args[0].Type != "String" && args[0].Type != "Bytes" && !array && !option && !result && !mapping && !set {
			return unsupported()
		}
	case "u8", "u16", "u32", "u64":
		expectedType := map[string]string{"u8": "UInt8", "u16": "UInt16", "u32": "UInt32", "u64": "UInt64"}[expression.Name]
		if !singleArg() || !integer(args[0].Type) || expression.Type != expectedType {
			return unsupported()
		}
	case "sign":
		if !singleArg() || expression.Type != "Int" || (args[0].Type != "Int" && args[0].Type != "Float") {
			return unsupported()
		}
	case "clamp":
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil ||
			(args[0].Type != "Int" && args[0].Type != "Float") || expression.Type != args[0].Type ||
			args[1].Type != args[0].Type || args[2].Type != args[0].Type {
			return unsupported()
		}
	case "abs", "min", "max":
		want := 2
		if expression.Name == "abs" {
			want = 1
		}
		if len(args) != want || !(directIntegerNumericType(args[0].Type) || args[0].Type == "Float") || expression.Type != args[0].Type {
			return unsupported()
		}
		for _, argument := range args {
			if argument.Type != expression.Type {
				return unsupported()
			}
		}
	case "assert":
		if !singleArg() || args[0].Type != "Bool" || expression.Type != "Nil" {
			return unsupported()
		}
	case "assert_eq":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != args[1].Type || !supportedEqual(args[0].Type) || expression.Type != "Nil" {
			return unsupported()
		}
	case "contains", "starts_with", "ends_with":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "String" || args[1].Type != "String" || expression.Type != "Bool" {
			return unsupported()
		}
	case "len":
		if !singleArg() {
			return unsupported()
		}
		_, arrayOK := container(args[0].Type, "Array", 1)
		_, mapOK := container(args[0].Type, "Map", 2)
		_, setOK := container(args[0].Type, "Set", 1)
		if (!arrayOK && !mapOK && !setOK && args[0].Type != "Bytes" && args[0].Type != "String") || expression.Type != "Int" {
			return unsupported()
		}
	case "process_args":
		if len(args) != 0 || expression.Type != "Array[String]" {
			return unsupported()
		}
	case "process_run":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0].Type != "String" || args[1].Type != "Array[String]" ||
			!ok || result[0] != "Int" || result[1] != "String" {
			return unsupported()
		}
	case "string_chars":
		if !singleArg() || args[0].Type != "String" || expression.Type != "Array[String]" {
			return unsupported()
		}
	case "substring":
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil || args[0].Type != "String" || args[1].Type != "Int" || args[2].Type != "Int" {
			return unsupported()
		}
		resultTypes, ok := container(expression.Type, "Result", 2)
		if !ok || resultTypes[0] != "String" || resultTypes[1] != "String" {
			return unsupported()
		}
	case "fs_read_text", "fs_read_bytes":
		if !singleArg() || args[0].Type != "String" {
			return unsupported()
		}
		resultTypes, ok := container(expression.Type, "Result", 2)
		valueType := "String"
		if expression.Name == "fs_read_bytes" {
			valueType = "Bytes"
		}
		if !ok || resultTypes[0] != valueType || resultTypes[1] != "String" {
			return unsupported()
		}
	case "fs_is_file", "fs_is_dir", "fs_file_size", "fs_file_modified_time", "fs_exists":
		if !singleArg() || args[0].Type != "String" {
			return unsupported()
		}
		if expression.Name == "fs_is_file" || expression.Name == "fs_is_dir" || expression.Name == "fs_exists" {
			if expression.Type != "Bool" {
				return unsupported()
			}
		} else {
			result, ok := container(expression.Type, "Result", 2)
			if !ok || result[0] != "Int" || result[1] != "String" {
				return unsupported()
			}
		}
	case "bytes", "bytes_from_u8":
		if !singleArg() {
			return unsupported()
		}
		itemType := "Int"
		if expression.Name == "bytes_from_u8" {
			itemType = "UInt8"
		}
		arrayTypes, ok := container(args[0].Type, "Array", 1)
		if !ok || arrayTypes[0] != itemType || expression.Type != "Bytes" {
			return unsupported()
		}
	case "u8_array":
		if !singleArg() || args[0].Type != "Bytes" || expression.Type != "Array[UInt8]" {
			return unsupported()
		}
	case "string_to_bytes":
		if !singleArg() || args[0].Type != "String" || expression.Type != "Bytes" {
			return unsupported()
		}
	case "bytes_to_string":
		if !singleArg() || args[0].Type != "Bytes" || expression.Type != "String" {
			return unsupported()
		}
	case "hex_encode", "base64_encode", "base64url_encode":
		if !singleArg() || args[0].Type != "Bytes" || expression.Type != "String" {
			return unsupported()
		}
	case "hex_decode", "base64_decode", "base64url_decode":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "Bytes" || result[1] != "String" {
			return unsupported()
		}
	case "array_join":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "Array[String]" || args[1].Type != "String" || expression.Type != "String" {
			return unsupported()
		}
	case "string_repeat":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "String" || args[1].Type != "Int" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "string_slice":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil || args[0].Type != "String" || args[1].Type != "Int" || args[2].Type != "Int" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "string_format":
		if len(args) != 2 || args[0].Type != "String" || args[1].Type != "Array[String]" || expression.Type != "String" {
			return unsupported()
		}
	case "string_pad_start", "string_pad_end":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 3 || args[0].Type != "String" || args[1].Type != "Int" || args[2].Type != "String" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "string_to_upper", "string_to_lower":
		if !singleArg() || args[0].Type != "String" || expression.Type != "String" {
			return unsupported()
		}
	case "replace":
		if len(args) != 3 || args[0].Type != "String" || args[1].Type != "String" || args[2].Type != "String" || expression.Type != "String" {
			return unsupported()
		}
	case "split":
		if len(args) != 2 || args[0].Type != "String" || args[1].Type != "String" || expression.Type != "Array[String]" {
			return unsupported()
		}
	case "trim":
		if !singleArg() || args[0].Type != "String" || expression.Type != "String" {
			return unsupported()
		}
	case "string_lines":
		if !singleArg() || args[0].Type != "String" || expression.Type != "Array[String]" {
			return unsupported()
		}
	case "codepoints":
		if !singleArg() || args[0].Type != "String" || expression.Type != "Array[Int]" {
			return unsupported()
		}
	case "fs_remove_dir_all":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "Nil" || result[1] != "String" {
			return unsupported()
		}
	case "fs_copy_file", "fs_move_file":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0].Type != "String" || args[1].Type != "String" || !ok || result[0] != "Nil" || result[1] != "String" {
			return unsupported()
		}
	case "fs_read_dir":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "Array[String]" || result[1] != "String" {
			return unsupported()
		}
	case "fs_temp_file":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "fs_temp_dir":
		if len(args) != 0 || expression.Type != "String" {
			return unsupported()
		}
	case "fs_create_dir", "fs_create_dir_all", "fs_remove_file":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "Nil" || result[1] != "String" {
			return unsupported()
		}
	case "fs_absolute_path":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "String" || result[1] != "String" {
			return unsupported()
		}
	case "fs_join_path":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "String" || args[1].Type != "Array[String]" || expression.Type != "String" {
			return unsupported()
		}
	case "crypto_sha384", "crypto_sha512", "crypto_md5", "crypto_sha1", "crypto_sha256":
		if !singleArg() || args[0].Type != "Bytes" || expression.Type != "Bytes" {
			return unsupported()
		}
	case "crypto_hmac_sha256":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "Bytes" || args[1].Type != "Bytes" || expression.Type != "Bytes" {
			return unsupported()
		}
	case "crypto_random_bytes":
		result, ok := container(expression.Type, "Result", 2)
		if !singleArg() || args[0].Type != "Int" || !ok || result[0] != "Bytes" || result[1] != "String" {
			return unsupported()
		}
	case "env_get":
		result, ok := container(expression.Type, "Option", 1)
		if !singleArg() || args[0].Type != "String" || !ok || result[0] != "String" {
			return unsupported()
		}
	case "crypto_hkdf_sha256":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 4 || args[0] == nil || args[1] == nil || args[2] == nil || args[3] == nil ||
			args[0].Type != "Bytes" || args[1].Type != "Bytes" || args[2].Type != "Bytes" || args[3].Type != "Int" ||
			!ok || result[0] != "Bytes" || result[1] != "String" {
			return unsupported()
		}
	case "crypto_pbkdf2_sha256":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 4 || args[0] == nil || args[1] == nil || args[2] == nil || args[3] == nil ||
			args[0].Type != "Bytes" || args[1].Type != "Bytes" || args[2].Type != "Int" || args[3].Type != "Int" ||
			!ok || result[0] != "Bytes" || result[1] != "String" {
			return unsupported()
		}
	case "crypto_aes_gcm_encrypt", "crypto_aes_gcm_decrypt":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil ||
			args[0].Type != "Bytes" || args[1].Type != "Bytes" || args[2].Type != "Bytes" ||
			!ok || result[0] != "Bytes" || result[1] != "String" {
			return unsupported()
		}
	case "byte_at":
		result, ok := container(expression.Type, "Result", 2)
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "String" || args[1].Type != "Int" || !ok || result[0] != "Int" || result[1] != "String" {
			return unsupported()
		}
	case "string_index_of":
		result, ok := container(expression.Type, "Option", 1)
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "String" || args[1].Type != "String" || !ok || result[0] != "Int" {
			return unsupported()
		}
	case "array_slice_range":
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil || !strings.HasPrefix(args[0].Type, "Array[") || args[1].Type != "Int" || args[2].Type != "Int" || expression.Type != args[0].Type {
			return unsupported()
		}
	case "array_pop":
		if !singleArg() {
			return unsupported()
		}
		array, arrayOK := container(args[0].Type, "Array", 1)
		option, optionOK := container(expression.Type, "Option", 1)
		if !arrayOK || !optionOK || array[0] != option[0] {
			return unsupported()
		}
	case "crypto_xor", "crypto_constant_time_equal":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != "Bytes" || args[1].Type != "Bytes" {
			return unsupported()
		}
		if expression.Name == "crypto_xor" {
			result, ok := container(expression.Type, "Result", 2)
			if !ok || result[0] != "Bytes" || result[1] != "String" {
				return unsupported()
			}
		} else if expression.Type != "Bool" {
			return unsupported()
		}
	case "fs_write_bytes", "fs_write_text":
		valueType := "Bytes"
		if expression.Name == "fs_write_text" {
			valueType = "String"
		}
		if len(args) != 2 || args[0] == nil || args[0].Type != "String" || args[1] == nil || args[1].Type != valueType {
			return unsupported()
		}
		resultTypes, ok := container(expression.Type, "Result", 2)
		if !ok || resultTypes[0] != "Nil" || resultTypes[1] != "String" {
			return unsupported()
		}
	case "shared_new", "shared_read", "shared_write", "shared_swap":
		argumentTypes := make([]string, len(args))
		for index, argument := range args {
			argumentTypes[index] = argument.Type
		}
		if !directKIRSharedBuiltinSignature(expression.Name, expression.Type, argumentTypes) {
			return unsupported()
		}
	case "actor_channel", "actor_channel_with_capacity", "actor_send", "actor_try_receive", "actor_receive_timeout", "actor_close":
		argumentTypes := make([]string, len(args))
		for index, argument := range args {
			argumentTypes[index] = argument.Type
		}
		if !directKIRActorBuiltinSignature(expression.Name, expression.Type, argumentTypes) {
			return unsupported()
		}
	case "array_push":
		if len(args) != 2 || args[0] == nil || args[1] == nil {
			return unsupported()
		}
		types, ok := container(args[0].Type, "Array", 1)
		if !ok || types[0] != args[1].Type || expression.Type != args[0].Type {
			return unsupported()
		}
	case "array_sum":
		if !singleArg() || args[0].Type != "Array[Int]" || expression.Type != "Int" {
			return unsupported()
		}
	case "array_min", "array_max":
		if !singleArg() || args[0].Type != "Array[Int]" || expression.Type != "Option[Int]" {
			return unsupported()
		}
	case "array_contains", "array_index_of":
		if len(args) != 2 {
			return unsupported()
		}
		items, ok := container(args[0].Type, "Array", 1)
		if !ok || !(supportedPrint(items[0]) || items[0] == "Float") || args[1].Type != items[0] ||
			(expression.Name == "array_contains" && expression.Type != "Bool") ||
			(expression.Name == "array_index_of" && expression.Type != "Option[Int]") {
			return unsupported()
		}
	case "array_sort":
		if !singleArg() || expression.Type != args[0].Type {
			return unsupported()
		}
		items, ok := container(args[0].Type, "Array", 1)
		if !ok || !(items[0] == "Int" || items[0] == "Float" || items[0] == "String" || strings.HasPrefix(items[0], "UInt")) {
			return unsupported()
		}
	case "array_zip":
		if len(args) != 2 || args[0].Type != args[1].Type || expression.Type != "Array["+args[0].Type+"]" {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok {
			return unsupported()
		}
	case "array_concat":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[0].Type != args[1].Type || expression.Type != args[0].Type {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok {
			return unsupported()
		}
	case "array_get":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[1].Type != "Int" {
			return unsupported()
		}
		types, ok := container(args[0].Type, "Array", 1)
		result, resultOK := container(expression.Type, "Option", 1)
		if !ok || !resultOK || types[0] != result[0] {
			return unsupported()
		}
	case "array_indices":
		if !singleArg() {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok || expression.Type != "Array[Int]" {
			return unsupported()
		}
	case "array_slice":
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil || args[1].Type != "Int" || args[2].Type != "Int" || expression.Type != args[0].Type {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok {
			return unsupported()
		}
	case "array_take", "array_drop":
		if len(args) != 2 || args[0] == nil || args[1] == nil || args[1].Type != "Int" || expression.Type != args[0].Type {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok {
			return unsupported()
		}
	case "array_reverse":
		if !singleArg() || expression.Type != args[0].Type {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Array", 1); !ok {
			return unsupported()
		}
	case "array_set":
		if len(args) != 3 || args[0] == nil || args[1] == nil || args[2] == nil || args[1].Type != "Int" {
			return unsupported()
		}
		arrayTypes, arrayOK := container(args[0].Type, "Array", 1)
		resultTypes, resultOK := container(expression.Type, "Result", 2)
		if !arrayOK || args[2].Type != arrayTypes[0] || !resultOK || resultTypes[0] != args[0].Type || resultTypes[1] != "String" {
			return unsupported()
		}
	case "set_contains", "set_insert", "set_remove", "set_len", "set_to_array":
		if len(args) == 0 {
			return unsupported()
		}
		elements, ok := container(args[0].Type, "Set", 1)
		if !ok {
			return unsupported()
		}
		if _, ok := directKIRMapKeyKind(elements[0]); !ok {
			return unsupported()
		}
		wantArgs, result := 2, args[0].Type
		switch expression.Name {
		case "set_contains":
			result = "Bool"
		case "set_len":
			wantArgs, result = 1, "Int"
		case "set_to_array":
			wantArgs, result = 1, "Array["+elements[0]+"]"
		}
		if len(args) != wantArgs || expression.Type != result || wantArgs == 2 && args[1].Type != elements[0] {
			return unsupported()
		}
	case "map_keys", "map_values":
		if !singleArg() {
			return unsupported()
		}
		mapTypes, ok := container(args[0].Type, "Map", 2)
		arrayTypes, arrayOK := container(expression.Type, "Array", 1)
		if !ok || !arrayOK {
			return unsupported()
		}
		index := 0
		if expression.Name == "map_values" {
			index = 1
		}
		if arrayTypes[0] != mapTypes[index] {
			return unsupported()
		}
	case "map_get", "map_contains_key", "map_insert", "map_remove":
		if len(args) < 2 || args[0] == nil {
			return unsupported()
		}
		mapTypes, ok := directKIRMapType(args[0].Type)
		if !ok || args[1] == nil || args[1].Type != mapTypes[0] {
			return unsupported()
		}
		if _, ok := directKIRMapKeyKind(mapTypes[0]); !ok {
			return unsupported()
		}
		switch expression.Name {
		case "map_get":
			resultTypes, resultOK := container(expression.Type, "Option", 1)
			if len(args) != 2 || !resultOK || resultTypes[0] != mapTypes[1] {
				return unsupported()
			}
		case "map_contains_key":
			if len(args) != 2 || expression.Type != "Bool" {
				return unsupported()
			}
		case "map_insert":
			if len(args) != 3 || args[2] == nil || args[2].Type != mapTypes[1] || expression.Type != args[0].Type {
				return unsupported()
			}
		case "map_remove":
			if len(args) != 2 || expression.Type != args[0].Type {
				return unsupported()
			}
		}
	case "some":
		if !singleArg() {
			return unsupported()
		}
		types, ok := container(expression.Type, "Option", 1)
		if !ok || types[0] != args[0].Type {
			return unsupported()
		}
	case "none":
		if len(args) != 0 {
			return unsupported()
		}
		if _, ok := container(expression.Type, "Option", 1); !ok {
			return unsupported()
		}
	case "ok", "err":
		if !singleArg() {
			return unsupported()
		}
		types, ok := container(expression.Type, "Result", 2)
		if !ok || (expression.Name == "ok" && types[0] != args[0].Type) || (expression.Name == "err" && types[1] != args[0].Type) {
			return unsupported()
		}
	case "is_some", "is_none":
		if !singleArg() || expression.Type != "Bool" {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Option", 1); !ok {
			return unsupported()
		}
	case "is_ok", "is_err":
		if !singleArg() || expression.Type != "Bool" {
			return unsupported()
		}
		if _, ok := container(args[0].Type, "Result", 2); !ok {
			return unsupported()
		}
	case "unwrap_or":
		if len(args) != 2 || args[0] == nil || args[1] == nil || expression.Type != args[1].Type {
			return unsupported()
		}
		types, ok := container(args[0].Type, "Option", 1)
		if !ok || types[0] != args[1].Type {
			return unsupported()
		}
	case "result_unwrap":
		if !singleArg() {
			return unsupported()
		}
		types, ok := container(args[0].Type, "Result", 2)
		if !ok || expression.Type != types[0] {
			return unsupported()
		}
		if !supportedPrint(types[1]) {
			return &directELFUnsupportedResultErrorPayload{typeName: types[1]}
		}
	case "result_error":
		if !singleArg() {
			return unsupported()
		}
		types, ok := container(args[0].Type, "Result", 2)
		result, resultOK := container(expression.Type, "Option", 1)
		if !ok || !resultOK || types[1] != result[0] {
			return unsupported()
		}
	default:
		return unsupported()
	}
	return nil
}

func directKIRUnarySupportedWithOperand(expression *KIRExpr, operandNode *KIRExpr) bool {
	if expression == nil || operandNode == nil {
		return false
	}
	operand := operandNode.Type
	switch expression.Operator {
	case "!":
		return operand == "Bool" && expression.Type == "Bool"
	case "+":
		return (operand == "Int" || operand == "Float" || strings.HasPrefix(operand, "UInt")) && expression.Type == operand
	case "-":
		return (operand == "Int" || operand == "Float") && expression.Type == operand
	case "~":
		return strings.HasPrefix(operand, "UInt") && expression.Type == operand
	default:
		return false
	}
}

func directKIRBinarySupportedWithOperands(expression, leftNode, rightNode *KIRExpr, metadata kirExecMetadataProvider) bool {
	if expression == nil || leftNode == nil || rightNode == nil {
		return false
	}
	left, right := leftNode.Type, rightNode.Type
	if expression.Operator == "<<" || expression.Operator == ">>" {
		return strings.HasPrefix(left, "UInt") && right == "Int" && expression.Type == left
	}
	if left != right {
		return false
	}
	if expression.Operator == "+" {
		name, arguments, composite := parseKIRContainerType(left)
		if composite && name == "Array" && len(arguments) == 1 && expression.Type == left {
			return true
		}
	}
	switch expression.Operator {
	case "&&", "||":
		return left == "Bool" && expression.Type == "Bool"
	case "+":
		if left == "String" {
			return expression.Type == "String"
		}
		return left == "Int" && expression.Type == "Int" || left == "Float" && expression.Type == "Float" || strings.HasPrefix(left, "UInt") && expression.Type == left
	case "-", "*", "/":
		return left == "Int" && expression.Type == "Int" || left == "Float" && expression.Type == "Float" || strings.HasPrefix(left, "UInt") && expression.Type == left
	case "%":
		return left == "Int" && expression.Type == "Int" || strings.HasPrefix(left, "UInt") && expression.Type == left
	case "&", "|", "^":
		return strings.HasPrefix(left, "UInt") && expression.Type == left
	case "==", "!=":
		if expression.Type != "Bool" {
			return false
		}
		if findKIREnum(metadata, left) != nil {
			return true
		}
		switch left {
		case "Int", "Float", "Bool", "Nil", "String", "Bytes", "UInt8", "UInt16", "UInt32", "UInt64":
			return true
		default:
			return false
		}
	case "<", "<=", ">", ">=":
		return (left == "Int" || left == "Float" || strings.HasPrefix(left, "UInt")) && expression.Type == "Bool"
	default:
		return false
	}
}

func (builder *kirDirectBuilder) emitMapLiteral(expression *KIRExpr) error {
	mapTypes, ok := directKIRMapType(expression.Type)
	if !ok || len(builder.exprMapKeys(expression)) != len(builder.exprValues(expression)) {
		return fmt.Errorf("invalid KIR executable: map literal has invalid type or entry counts")
	}
	keyKind, ok := directKIRMapKeyKind(mapTypes[0])
	if !ok {
		return fmt.Errorf("direct KIR ELF does not lower map keys of type %q", mapTypes[0])
	}
	machine := builder.machine
	machine.emitMoveImmediate(uint64(len(builder.exprMapKeys(expression)) * 2))
	machine.arrayRuntimeUsed = true
	machine.mapRuntimeUsed = true
	if err := machine.emitArrayAllocCall(); err != nil {
		return err
	}
	// Only the initialized prefix participates in duplicate-key lookup.
	machine.code = append(machine.code, 0x48, 0xc7, 0x00, 0, 0, 0, 0, 0x50)
	for index, key := range builder.exprMapKeys(expression) {
		value := builder.exprValues(expression)[index]
		if key == nil || value == nil || key.Type != mapTypes[0] || value.Type != mapTypes[1] {
			return fmt.Errorf("invalid KIR executable: map literal entry does not match %q", expression.Type)
		}
		if err := builder.emitExpr(key); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // key
		if err := builder.emitExpr(value); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x7c, 0x24, 0x10, 0x48, 0x8b, 0x74, 0x24, 0x08)
		builder.emitMapKeyKind(keyKind)
		if err := machine.emitLabelCall(machine.mapFindLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x85, builder.diag(expression, CatRuntime, "duplicate map key")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x41, 0x58, 0x58, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0xba)
		var offset [8]byte
		binary.LittleEndian.PutUint64(offset[:], uint64(8+index*16))
		machine.code = append(machine.code, offset[:]...)
		machine.code = append(machine.code,
			0x48, 0x01, 0xca, // rdx += map
			0x48, 0x89, 0x02, // map[key]
			0x48, 0x83, 0xc2, 0x08,
			0x4c, 0x89, 0x02, // map[value]
		)
		machine.code = append(machine.code, 0x48, 0xc7, 0x01)
		var count [4]byte
		binary.LittleEndian.PutUint32(count[:], uint32((index+1)*2))
		machine.code = append(machine.code, count[:]...)
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

func (builder *kirDirectBuilder) emitMapBuiltin(expression *KIRExpr) error {
	if expression == nil || len(builder.exprArgs(expression)) < 2 || builder.exprArgs(expression)[0] == nil {
		return fmt.Errorf("invalid KIR executable: direct map builtin has missing arguments")
	}
	mapTypes, ok := directKIRMapType(builder.exprArgs(expression)[0].Type)
	if !ok {
		return fmt.Errorf("invalid KIR executable: direct map builtin has a non-Map argument")
	}
	keyKind, ok := directKIRMapKeyKind(mapTypes[0])
	if !ok {
		return fmt.Errorf("direct KIR ELF does not lower map keys of type %q", mapTypes[0])
	}
	machine := builder.machine
	machine.mapRuntimeUsed = true
	switch expression.Name {
	case "map_get", "map_contains_key":
		if len(builder.exprArgs(expression)) != 2 || builder.exprArgs(expression)[1] == nil {
			return fmt.Errorf("direct KIR ELF %s expects a map and key", expression.Name)
		}
		if err := builder.emitExpr(builder.exprArgs(expression)[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(builder.exprArgs(expression)[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f) // rsi=key; rdi=map
		builder.emitMapKeyKind(keyKind)
		if err := machine.emitLabelCall(machine.mapFindLabel); err != nil {
			return err
		}
		if expression.Name == "map_contains_key" {
			machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, 0x95, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
			return nil
		}
		none, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x00)
		if err := machine.emitBoxCall(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "map_insert":
		if len(builder.exprArgs(expression)) != 3 || builder.exprArgs(expression)[1] == nil || builder.exprArgs(expression)[2] == nil {
			return fmt.Errorf("direct KIR ELF map_insert expects a map, key, and value")
		}
		if err := builder.emitExpr(builder.exprArgs(expression)[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(builder.exprArgs(expression)[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(builder.exprArgs(expression)[2]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x5e, 0x5f) // rcx=value, rsi=key, rdi=map
		builder.emitMapKeyKind(keyKind)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.mapInsertLabel)
	case "map_remove":
		if len(builder.exprArgs(expression)) != 2 || builder.exprArgs(expression)[1] == nil {
			return fmt.Errorf("direct KIR ELF map_remove expects a map and key")
		}
		if err := builder.emitExpr(builder.exprArgs(expression)[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(builder.exprArgs(expression)[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f) // rsi=key; rdi=map
		builder.emitMapKeyKind(keyKind)
		machine.arrayRuntimeUsed = true
		machine.boxRuntimeUsed = true
		if err := machine.emitLabelCall(machine.mapRemoveLabel); err != nil {
			return err
		}
		// The shared dynamic-machine helper boxes its result. KIR's static
		// Map[K,V] value is the array payload, so discard the box wrapper.
		machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08)
		return nil
	default:
		return fmt.Errorf("direct KIR ELF does not lower map builtin %q", expression.Name)
	}
}

func (builder *kirDirectBuilder) emitMapKeyKind(kind uint64) {
	builder.machine.code = append(builder.machine.code, 0x48, 0xba)
	var immediate [8]byte
	binary.LittleEndian.PutUint64(immediate[:], kind)
	builder.machine.code = append(builder.machine.code, immediate[:]...)
}

func (builder *kirDirectBuilder) emitArrayLiteral(expression *KIRExpr) error {
	machine := builder.machine
	machine.emitMoveImmediate(uint64(len(builder.exprItems(expression))))
	if err := machine.emitArrayAllocCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x50) // retain the allocated array
	for index, item := range builder.exprItems(expression) {
		if err := builder.emitExpr(item); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x89, 0xc0, 0x48, 0x8b, 0x0c, 0x24)
		machine.code = append(machine.code, 0x48, 0xba)
		var offset [8]byte
		binary.LittleEndian.PutUint64(offset[:], uint64(8+index*8))
		machine.code = append(machine.code, offset[:]...)
		machine.code = append(machine.code, 0x48, 0x01, 0xca, 0x4c, 0x89, 0x02)
	}
	machine.code = append(machine.code, 0x58)
	return nil
}

func (builder *kirDirectBuilder) emitArrayIndex(expression *KIRExpr) error {
	if builder.exprBase(expression) == nil || builder.exprLeft(expression) == nil {
		return fmt.Errorf("invalid KIR executable: array index is missing an operand")
	}
	if err := builder.emitExpr(builder.exprBase(expression)); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x50)
	if err := builder.emitExpr(builder.exprLeft(expression)); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58) // rcx=index; rax=array
	negative := builder.diag(expression, CatRuntime, "index must be a non-negative Int")
	outOfRange := builder.diag(expression, CatRuntime, "array index out of range")
	machine.code = append(machine.code, 0x48, 0x85, 0xc9)
	if err := machine.emitConditionalJump(0x88, negative); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x3b, 0x08)
	if err := machine.emitConditionalJump(0x83, outOfRange); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0xc8, 0x08)
	return nil
}

func (builder *kirDirectBuilder) emitStructLiteral(expression *KIRExpr) error {
	structure := directKIRStruct(builder.metadata, expression.StructName)
	if structure == nil || len(expression.Fields) != len(builder.exprValues(expression)) || len(expression.Fields) != len(structure.Fields) {
		return fmt.Errorf("invalid KIR executable: struct %q literal has invalid metadata", expression.StructName)
	}
	if err := builder.machine.emitStructAllocCall(len(structure.Fields)); err != nil {
		return err
	}
	builder.machine.code = append(builder.machine.code, 0x50) // retain object while evaluating fields
	for valueIndex, name := range expression.Fields {
		field, fieldIndex, ok := directKIRStructField(builder.metadata, expression.StructName, name)
		value := builder.exprValues(expression)[valueIndex]
		if !ok || value == nil || value.Type != field.Type {
			return fmt.Errorf("invalid KIR executable: struct %q literal has invalid field %q", expression.StructName, name)
		}
		if err := builder.emitExpr(value); err != nil {
			return err
		}
		builder.machine.code = append(builder.machine.code, 0x49, 0x89, 0xc0, 0x48, 0x8b, 0x0c, 0x24, 0x48, 0xba)
		var offset [8]byte
		binary.LittleEndian.PutUint64(offset[:], uint64((fieldIndex+1)*8))
		builder.machine.code = append(builder.machine.code, offset[:]...)
		builder.machine.code = append(builder.machine.code, 0x48, 0x01, 0xca, 0x4c, 0x89, 0x02)
	}
	builder.machine.code = append(builder.machine.code, 0x58) // return object pointer
	return nil
}

func (builder *kirDirectBuilder) emitStructField(expression *KIRExpr) error {
	if expression == nil || builder.exprBase(expression) == nil {
		return fmt.Errorf("invalid KIR executable: direct struct field access has no base")
	}
	field, index, ok := directKIRStructField(builder.metadata, builder.exprBase(expression).Type, expression.Field)
	if !ok || field.Type != expression.Type {
		return fmt.Errorf("invalid KIR executable: direct struct field %q is not in %q", expression.Field, builder.exprBase(expression).Type)
	}
	if err := builder.emitExpr(builder.exprBase(expression)); err != nil {
		return err
	}
	builder.machine.code = append(builder.machine.code, 0x48, 0x8b, 0x80)
	var offset [4]byte
	binary.LittleEndian.PutUint32(offset[:], uint32((index+1)*8))
	builder.machine.code = append(builder.machine.code, offset[:]...)
	return nil
}

func (builder *kirDirectBuilder) emitStringPredicate(expression *KIRExpr, mode string) error {
	if expression == nil || len(builder.exprArgs(expression)) != 2 || builder.exprArgs(expression)[0].Type != "String" || builder.exprArgs(expression)[1].Type != "String" {
		return fmt.Errorf("direct KIR ELF %s expects two String arguments", mode)
	}
	if mode != "contains" && mode != "starts_with" && mode != "ends_with" {
		return fmt.Errorf("direct KIR ELF does not lower string predicate %q", mode)
	}
	if err := builder.emitExpr(builder.exprArgs(expression)[0]); err != nil {
		return err
	}
	builder.machine.code = append(builder.machine.code, 0x50)
	if err := builder.emitExpr(builder.exprArgs(expression)[1]); err != nil {
		return err
	}
	return builder.machine.emitStringPredicate(mode)
}

func (builder *kirDirectBuilder) emitBuiltin(expression *KIRExpr) error {
	if expression == nil || expression.CallTarget != "builtin:"+expression.Name {
		return fmt.Errorf("invalid KIR executable: direct ELF builtin has no resolved target")
	}
	machine := builder.machine
	args := builder.exprArgs(expression)
	switch expression.Name {
	case "json_kind":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONKind()
	case "json_is_null":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONIsNull()
	case "json_array_get":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // push rax
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x89, 0xc3, 0x41, 0x58) // r11=rax; pop r8
		return machine.emitJSONArrayGet(machine.emitBoxCall)
	case "json_object_get":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // push rax
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x89, 0xc1, 0x41, 0x58) // r9=rax; pop r8
		return machine.emitJSONObjectGet(machine.emitBoxCall)
	case "json_object_keys":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONObjectKeys(machine.emitBoxCall, machine.emitArrayAllocCall, builder.limits.MaxArrayElements)
	case "json_object_keys_allowed":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50) // push rax
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x89, 0xc1, 0x41, 0x58) // r9=rax; pop r8
		return machine.emitJSONObjectKeysAllowed()
	case "json_object_fields_empty_except":
		for _, argument := range args[:3] {
			if err := builder.emitExpr(argument); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x50) // push rax
		}
		if err := builder.emitExpr(args[3]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x49, 0x89, 0xc3, 0x41, 0x5a, 0x41, 0x59, 0x41, 0x58) // r11=empty arrays; pop r10/r9/r8
		return machine.emitJSONObjectFieldsEmptyExcept()
	case "json_stringify":
		return builder.emitExpr(args[0])
	case "json_bool":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONBool(machine.emitBoxCall)
	case "json_string":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONString(machine.emitBoxCall)
	case "json_array_len":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONArrayLen(machine.emitBoxCall)
	case "json_int":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONInt(machine.emitBoxCall)
	case "json_uint":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitJSONUInt(machine.emitBoxCall)
	case "poly_register", "poly_reorder":
		for _, argument := range args {
			if err := builder.emitExpr(argument); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x50)
		}
		machine.code = append(machine.code, 0x5a, 0x5e, 0x5f)
		operation := byte(0)
		if expression.Name == "poly_reorder" {
			operation = 1
		}
		if err := machine.emitPolyCall(operation); err != nil {
			return err
		}
		return machine.emitPolyStatusResult(operation == 0)
	case "poly_dispatch":
		return builder.emitPolyDispatch(expression)
	case "datetime_now":
		return machine.emitDateTimeNow()
	case "datetime_unix_ms":
		return machine.emitUnixMilliseconds()
	case "sleep_ms":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitSleepMS(builder.diag(expression, CatRuntime, "sleep duration cannot be negative"), func() error {
			if builder.limits.MaxWallTimeMS == 0 {
				return nil
			}
			return builder.emitTimeCheck(expression.Source, expression.Line, expression.Column)
		})
	case "yield_now":
		if len(args) != 0 || expression.Type != "Nil" {
			return fmt.Errorf("yield_now requires no arguments and returns Nil")
		}
		return machine.emitYieldNow()
	case "thread_spawn", "task_group", "task_spawn", "task_group_cancel", "task_group_wait", "await", "await_timeout":
		return builder.emitConcurrencyBuiltin(expression)
	case "shared_new", "shared_read", "shared_write", "shared_swap":
		return builder.emitSharedBuiltin(expression)
	case "actor_channel", "actor_channel_with_capacity", "actor_send", "actor_try_receive", "actor_receive_timeout", "actor_close":
		return builder.emitActorBuiltin(expression)
	case "print", "println":
		return builder.emitPrint(expression)
	case "str":
		return builder.emitStringCast(expression)
	case "int":
		return builder.emitIntCast(expression)
	case "float", "sqrt":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if args[0].Type == "Int" {
			machine.emitFloatFromInt()
		}
		if expression.Name == "sqrt" {
			return machine.emitFloatSqrt(builder.diag(expression, CatRuntime, "sqrt domain error"))
		}
		return nil
	case "log", "log10", "log2":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitFloatLog(expression.Name, builder.diag(expression, CatRuntime, expression.Name+" domain error"))
	case "exp":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitFloatExp(builder.diag(expression, CatRuntime, "exp result must be finite"))
	case "sin", "cos", "tan":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitFloatTrig(expression.Name, builder.diag(expression, CatRuntime, expression.Name+" result must be finite"))
	case "atan", "atan2":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if expression.Name == "atan2" {
			machine.code = append(machine.code, 0x50) // save y
			if err := builder.emitExpr(args[1]); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x59, 0x48, 0x91) // pop y, exchange with x
		}
		return machine.emitFloatAtan(expression.Name == "atan2")
	case "pow":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x59, 0x48, 0x91)
		return machine.emitFloatPow(builder.diag(expression, CatRuntime, "math result must be finite"))
	case "floor", "ceil", "round", "trunc":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitFloatRounding(expression.Name, builder.diag(expression, CatRuntime, "rounded value is outside Int range"))
	case "is_nan", "is_finite":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		value := uint64(0)
		if expression.Name == "is_finite" {
			value = 1
		}
		machine.emitMoveImmediate(value)
		return nil
	case "bool":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.emitTruthValue(args[0].Type)
		return nil
	case "u8", "u16", "u32", "u64":
		return builder.emitUnsignedCast(expression)
	case "sign":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if args[0].Type == "Float" {
			return machine.emitFloatSign()
		}
		machine.emitIntegerSign()
		return nil
	case "clamp":
		if args[0].Type == "Float" {
			return builder.emitFloatClampCall(expression, args)
		}
		return builder.emitIntegerClampCall(expression, args)
	case "abs", "min", "max":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if expression.Name == "abs" {
			if expression.Type == "Float" {
				machine.emitFloatAbs()
				return nil
			}
			failure := 0
			if expression.Type == "Int" {
				failure = builder.diag(expression, CatRuntime, "minimum Int cannot be represented by abs")
			}
			return machine.emitIntegerAbs(expression.Type, failure)
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		if expression.Type == "Float" {
			return machine.emitFloatMinMax(expression.Name)
		}
		return machine.emitIntegerMinMax(expression.Name, expression.Type)
	case "assert":
		if len(args) != 1 || args[0].Type != "Bool" {
			return fmt.Errorf("direct KIR ELF assert expects one Bool argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		failure := builder.diag(expression, CatRuntime, "assertion failed")
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, failure); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return nil
	case "assert_eq":
		if len(args) != 2 || args[0].Type != args[1].Type {
			return fmt.Errorf("direct KIR ELF assert_eq expects two values of the same scalar type")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58) // rcx=right; rax=left
		if args[0].Type == "String" {
			machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xce)
			machine.stringEqualUsed = true
			if err := machine.emitLabelCall(machine.stringEqualLabel); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x85, 0xc0)
			failure := builder.diag(expression, CatRuntime, "assertion failed: values are not equal")
			if err := machine.emitConditionalJump(0x84, failure); err != nil {
				return err
			}
		} else {
			switch args[0].Type {
			case "Int", "Bool", "Nil", "UInt8", "UInt16", "UInt32", "UInt64":
			default:
				return fmt.Errorf("direct KIR ELF assert_eq does not support %s values", args[0].Type)
			}
			machine.code = append(machine.code, 0x48, 0x39, 0xc8)
			failure := builder.diag(expression, CatRuntime, "assertion failed: values are not equal")
			if err := machine.emitConditionalJump(0x85, failure); err != nil {
				return err
			}
		}
		machine.emitMoveImmediate(0)
		return nil
	case "contains", "starts_with", "ends_with":
		return builder.emitStringPredicate(expression, expression.Name)
	case "len":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF len expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if args[0].Type == "String" {
			return machine.emitStringLength()
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x00)
		if _, isMap := directKIRMapType(args[0].Type); isMap {
			machine.code = append(machine.code, 0x48, 0xd1, 0xe8)
		}
		return nil
	case "bytes", "bytes_from_u8":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		if expression.Name == "bytes" {
			if err := machine.emitValidateByteArray(builder.diag(expression, CatRuntime, "bytes element must be in range 0..255")); err != nil {
				return err
			}
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed = true
		machine.bytesFromArrayUsed = true
		return machine.emitLabelCall(machine.bytesFromArrayLabel)
	case "u8_array":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed = true
		machine.arrayRuntimeUsed = true
		machine.u8ArrayUsed = true
		return machine.emitLabelCall(machine.u8ArrayLabel)
	case "string_to_bytes":
		return builder.emitExpr(args[0])
	case "bytes_to_string":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitValidateUTF8(builder.diag(expression, CatRuntime, "bytes are not valid UTF-8"))
	case "hex_encode":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitHexEncodeELF()
	case "base64_encode", "base64url_encode":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitBase64EncodeELF(expression.Name == "base64url_encode")
	case "base64_decode", "base64url_decode":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitBase64DecodeELF(expression.Name == "base64url_decode")
	case "hex_decode":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		return machine.emitHexDecodeELF()
	case "array_join":
		return builder.emitArrayJoin(args)
	case "string_repeat":
		return builder.emitStringRepeat(args)
	case "string_slice":
		return builder.emitStringSlice(args)
	case "string_format":
		return builder.emitStringFormat(args)
	case "string_pad_start", "string_pad_end":
		return builder.emitStringPad(args, expression.Name == "string_pad_start")
	case "string_to_upper", "string_to_lower":
		return builder.emitStringCase(args[0], expression.Name == "string_to_upper")
	case "replace":
		return builder.emitStringReplace(args)
	case "split":
		return builder.emitStringSplit(args)
	case "trim":
		return builder.emitStringTrim(args[0])
	case "string_lines":
		return builder.emitStringLines(args[0])
	case "codepoints":
		return builder.emitStringCodepoints(args[0])
	case "fs_read_dir":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsReadDirUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsReadDirLabel)
	case "fs_temp_file":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsTempFileUsed, machine.fsTempDirUsed = true, true, true
		machine.boxRuntimeUsed, machine.stringConcatUsed = true, true
		return machine.emitLabelCall(machine.fsTempFileLabel)
	case "fs_remove_dir_all":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsRemoveAllUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsRemoveAllLabel)
	case "fs_copy_file":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		machine.hostRuntimeUsed, machine.fsCopyFileUsed, machine.fsWriteBytesUsed = true, true, true
		machine.fsAbsolutePathUsed, machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true, true
		return machine.emitLabelCall(machine.fsCopyFileLabel)
	case "fs_move_file":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		machine.hostRuntimeUsed, machine.fsMoveFileUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsMoveFileLabel)
	case "fs_temp_dir":
		machine.hostRuntimeUsed, machine.fsTempDirUsed = true, true
		return machine.emitLabelCall(machine.fsTempDirLabel)
	case "fs_remove_file":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsRemoveFileUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsRemoveFileLabel)
	case "fs_create_dir_all":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsCreateDirAllUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsCreateDirAllLabel)
	case "fs_create_dir":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsCreateDirUsed, machine.fsAbsolutePathUsed = true, true, true
		machine.fsJoinPathUsed, machine.boxRuntimeUsed, machine.stringConcatUsed = true, true, true
		return machine.emitLabelCall(machine.fsCreateDirLabel)
	case "fs_absolute_path":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.fsAbsolutePathUsed, machine.fsJoinPathUsed, machine.boxRuntimeUsed = true, true, true, true
		return machine.emitLabelCall(machine.fsAbsolutePathLabel)
	case "fs_join_path":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		machine.hostRuntimeUsed, machine.fsJoinPathUsed = true, true
		return machine.emitLabelCall(machine.fsJoinPathLabel)
	case "crypto_sha384", "crypto_sha512":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.sha512Used = true, true
		if expression.Name == "crypto_sha384" {
			return machine.emitLabelCall(machine.sha384Label)
		}
		return machine.emitLabelCall(machine.sha512Label)
	case "crypto_md5":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.md5Used = true, true
		return machine.emitLabelCall(machine.md5Label)
	case "crypto_sha1":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed, machine.sha1Used = true, true
		return machine.emitLabelCall(machine.sha1Label)
	case "crypto_sha256":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed = true
		machine.sha256Used = true
		return machine.emitLabelCall(machine.sha256Label)
	case "crypto_hmac_sha256":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		machine.hostRuntimeUsed = true
		machine.sha256Used = true
		machine.hmacSHA256Used = true
		return machine.emitLabelCall(machine.hmacSHA256Label)
	case "crypto_random_bytes":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed = true
		machine.randomBytesUsed = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.randomBytesLabel)
	case "env_get":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.hostRuntimeUsed = true
		machine.envGetUsed = true
		machine.boxRuntimeUsed = true
		if err := machine.emitLabelCall(machine.envGetLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xff)
		if err := machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "environment name cannot contain NUL")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xfe)
		return machine.emitConditionalJump(0x84, builder.diag(expression, CatRuntime, "environment value is not valid UTF-8"))
	case "crypto_hkdf_sha256":
		for _, argument := range args {
			if err := builder.emitExpr(argument); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x50)
		}
		machine.code = append(machine.code, 0x59, 0x5a, 0x5e, 0x5f)
		machine.hostRuntimeUsed = true
		machine.sha256Used = true
		machine.hmacSHA256Used = true
		machine.hkdfSHA256Used = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.hkdfSHA256Label)
	case "crypto_pbkdf2_sha256":
		for _, argument := range args {
			if err := builder.emitExpr(argument); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x50)
		}
		machine.code = append(machine.code, 0x59, 0x5a, 0x5e, 0x5f)
		machine.hostRuntimeUsed, machine.sha256Used, machine.pbkdf2SHA256Used, machine.boxRuntimeUsed, machine.heapAllocUsed = true, true, true, true, true
		return machine.emitLabelCall(machine.pbkdf2SHA256Label)
	case "byte_at":
		return builder.emitStringByteAt(args)
	case "string_index_of":
		return builder.emitStringIndex(args)
	case "array_slice_range":
		return builder.emitArraySliceRange(args)
	case "array_pop":
		return builder.emitArrayPop(args[0])
	case "crypto_xor", "crypto_constant_time_equal":
		return builder.emitByteCrypto(args, expression.Name == "crypto_xor")
	case "crypto_aes_gcm_encrypt", "crypto_aes_gcm_decrypt":
		return builder.emitAESGCM(args, expression.Name == "crypto_aes_gcm_decrypt")
	case "fs_read_text", "fs_read_bytes":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		if expression.Name == "fs_read_bytes" {
			machine.code = append(machine.code, 0xbe, 0x01, 0x00, 0x00, 0x00)
		} else {
			machine.code = append(machine.code, 0x31, 0xf6)
		}
		machine.hostRuntimeUsed = true
		machine.fsReadTextUsed = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.fsReadTextLabel)
	case "fs_is_file", "fs_is_dir", "fs_file_size", "fs_file_modified_time", "fs_exists":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		operation := map[string]uint32{
			"fs_is_file": fsStatIsFile, "fs_is_dir": fsStatIsDir,
			"fs_file_size": fsStatSize, "fs_file_modified_time": fsStatModified,
			"fs_exists": fsStatExists,
		}[expression.Name]
		machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0xbe, byte(operation), 0, 0, 0)
		machine.hostRuntimeUsed = true
		machine.fsStatUsed = true
		machine.boxRuntimeUsed = true
		if err := machine.emitLabelCall(machine.fsStatLabel); err != nil {
			return err
		}
		if expression.Name == "fs_exists" {
			otherError := machine.newLabel()
			machine.code = append(machine.code, 0x48, 0x83, 0xf8, 0xff)
			if err := machine.emitConditionalJump(0x85, otherError); err != nil {
				return err
			}
			if err := machine.emitJump(builder.diag(expression, CatRuntime, "path contains NUL")); err != nil {
				return err
			}
			if err := machine.bind(otherError); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x48, 0x85, 0xc0)
			if err := machine.emitConditionalJump(0x88, builder.diag(expression, CatRuntime, "filesystem access failed")); err != nil {
				return err
			}
			return nil
		}
		return nil
	case "fs_write_bytes", "fs_write_text":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		if expression.Name == "fs_write_text" {
			machine.code = append(machine.code, 0xba, 1, 0, 0, 0)
		} else {
			machine.code = append(machine.code, 0x31, 0xd2)
		}
		machine.hostRuntimeUsed = true
		machine.fsWriteBytesUsed = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.fsWriteBytesLabel)
	case "process_args":
		if len(args) != 0 {
			return fmt.Errorf("direct KIR ELF process_args expects no arguments")
		}
		builder.processArgsUsed = true
		machine.arrayRuntimeUsed = true
		machine.hostRuntimeUsed = true
		return machine.emitLabelCall(machine.processArgsLabel)
	case "process_run":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF process_run expects a program and an argument array")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f)
		machine.processRunUsed = true
		machine.hostRuntimeUsed = true
		machine.stringConcatUsed = true
		machine.intToStringUsed = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.processRunLabel)
	case "string_chars":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF string_chars expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.arrayRuntimeUsed = true
		machine.hostRuntimeUsed = true
		machine.stringCharsUsed = true
		return machine.emitLabelCall(machine.stringCharsLabel)
	case "substring":
		if len(args) != 3 {
			return fmt.Errorf("direct KIR ELF substring expects three arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[2]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x5e, 0x5f)
		machine.hostRuntimeUsed = true
		machine.substringUsed = true
		machine.boxRuntimeUsed = true
		return machine.emitLabelCall(machine.substringLabel)
	case "array_min", "array_max":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF %s expects one argument", expression.Name)
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		empty, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitIntegerArrayExtremum(expression.Name == "array_max", empty); err != nil {
			return err
		}
		if err := machine.emitBoxCall(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(empty); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "array_contains", "array_index_of":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		if err := machine.emitArraySearch(args[1].Type); err != nil {
			return err
		}
		if expression.Name == "array_contains" {
			return machine.emitSearchContains()
		}
		none, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x88, none); err != nil {
			return err
		}
		if err := machine.emitBoxCall(1); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "array_zip":
		return builder.emitArrayZip(args)
	case "array_sort":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x48, 0x8b, 0x10, 0x31, 0xf6)
		machine.arrayRuntimeUsed = true
		if err := machine.emitLabelCall(machine.arraySliceLabel); err != nil {
			return err
		}
		_, items, _ := parseKIRContainerType(expression.Type)
		if items[0] == "Float" {
			return machine.emitFloatArraySort(machine.emitArrayAllocCall)
		}
		return machine.emitArraySort(items[0])
	case "array_sum":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF array_sum expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x08, 0x48, 0x8d, 0x50, 0x08, 0x31, 0xc0, 0x48, 0x85, 0xc9)
		loop, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x84, done); err != nil {
			return err
		}
		if err := machine.bind(loop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x03, 0x02)
		if err := machine.emitConditionalJump(0x80, builder.diag(expression, CatRuntime, "array_sum overflow")); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc2, 0x08, 0x48, 0xff, 0xc9)
		if err := machine.emitConditionalJump(0x85, loop); err != nil {
			return err
		}
		return machine.bind(done)
	case "array_push":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF array_push expects two arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x58, 0x48, 0x89, 0xc7)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arrayPushLabel)
	case "array_concat":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF array_concat expects two arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc1, 0x58)
		machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x48, 0x89, 0xce)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arrayConcatLabel)
	case "array_get":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF array_get expects two arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f, 0x48, 0x85, 0xf6)
		none, join := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x88, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x3b, 0x37)
		if err := machine.emitConditionalJump(0x83, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x44, 0xf7, 0x08)
		if err := machine.emitBoxCall(1); err != nil {
			return err
		}
		if err := machine.emitJump(join); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(join)
	case "array_indices":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF array_indices expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x04, 0x24, 0x48, 0x8b, 0x00)
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x48, 0x31, 0xc9)
		loop, done := machine.newLabel(), machine.newLabel()
		if err := machine.bind(loop); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x54, 0x24, 0x08, 0x48, 0x3b, 0x0a)
		if err := machine.emitConditionalJump(0x83, done); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x14, 0x24, 0x49, 0x89, 0xc8, 0x49, 0xc1, 0xe0, 0x03, 0x49, 0x83, 0xc0, 0x08, 0x4c, 0x01, 0xc2, 0x48, 0x89, 0x0a, 0x48, 0xff, 0xc1)
		if err := machine.emitJump(loop); err != nil {
			return err
		}
		if err := machine.bind(done); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x58, 0x48, 0x83, 0xc4, 0x08)
		return nil
	case "array_slice":
		if len(args) != 3 {
			return fmt.Errorf("direct KIR ELF array_slice expects three arguments")
		}
		for index := 0; index < 2; index++ {
			if err := builder.emitExpr(args[index]); err != nil {
				return err
			}
			machine.code = append(machine.code, 0x50)
		}
		if err := builder.emitExpr(args[2]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		failure := builder.diag(expression, CatRuntime, "array slice range is out of bounds")
		machine.code = append(machine.code, 0x48, 0x83, 0x3c, 0x24, 0x00)
		if err := machine.emitConditionalJump(0x88, failure); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0x7c, 0x24, 0x08, 0x00)
		if err := machine.emitConditionalJump(0x88, failure); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x8b, 0x44, 0x24, 0x10,
			0x48, 0x8b, 0x08,
			0x48, 0x39, 0x4c, 0x24, 0x08,
		)
		if err := machine.emitConditionalJump(0x87, failure); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x2b, 0x4c, 0x24, 0x08,
			0x48, 0x39, 0x0c, 0x24,
		)
		if err := machine.emitConditionalJump(0x87, failure); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x8b, 0x7c, 0x24, 0x10,
			0x48, 0x8b, 0x74, 0x24, 0x08,
			0x48, 0x8b, 0x14, 0x24,
			0x48, 0x83, 0xc4, 0x18,
		)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arraySliceLabel)
	case "array_take", "array_drop":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF %s expects two arguments", expression.Name)
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		failure := builder.diag(expression, CatRuntime, "array_take/array_drop count out of range")
		machine.code = append(machine.code, 0x48, 0x83, 0x3c, 0x24, 0x00)
		if err := machine.emitConditionalJump(0x8c, failure); err != nil {
			return err
		}
		machine.code = append(machine.code,
			0x48, 0x8b, 0x44, 0x24, 0x08,
			0x48, 0x8b, 0x08,
			0x48, 0x39, 0x0c, 0x24,
		)
		if err := machine.emitConditionalJump(0x8f, failure); err != nil {
			return err
		}
		if expression.Name == "array_take" {
			machine.code = append(machine.code, 0x48, 0x8b, 0x7c, 0x24, 0x08, 0x31, 0xf6, 0x48, 0x8b, 0x14, 0x24)
		} else {
			machine.code = append(machine.code,
				0x48, 0x8b, 0x7c, 0x24, 0x08,
				0x48, 0x8b, 0x34, 0x24,
				0x48, 0x8b, 0x07,
				0x48, 0x2b, 0x04, 0x24,
				0x48, 0x89, 0xc2,
			)
		}
		machine.code = append(machine.code, 0x48, 0x83, 0xc4, 0x10)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arraySliceLabel)
	case "array_reverse":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF array_reverse expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc7)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arrayReverseLabel)
	case "array_set":
		if len(args) != 3 {
			return fmt.Errorf("direct KIR ELF array_set expects three arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[2]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x5e, 0x5f)
		machine.arrayRuntimeUsed = true
		return machine.emitLabelCall(machine.arraySetLabel)
	case "set_contains", "set_insert", "set_remove", "set_len", "set_to_array":
		return builder.emitSetBuiltin(expression.Name, args)
	case "map_keys", "map_values":
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50, 0x48, 0x8b, 0x00, 0x48, 0xd1, 0xe8)
		if err := machine.emitArrayAllocCall(); err != nil {
			return err
		}
		return machine.emitMapProjection(expression.Name == "map_values")
	case "map_get", "map_contains_key", "map_insert", "map_remove":
		return builder.emitMapBuiltin(expression)
	case "some", "ok", "err":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF %s expects one argument", expression.Name)
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		tag := uint64(1)
		if expression.Name == "ok" {
			tag = 0
		}
		return machine.emitBoxCall(tag)
	case "none":
		if len(args) != 0 {
			return fmt.Errorf("direct KIR ELF none expects no arguments")
		}
		machine.emitMoveImmediate(0)
		return nil
	case "is_some", "is_none":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF %s expects one argument", expression.Name)
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		set := byte(0x95)
		if expression.Name == "is_none" {
			set = 0x94
		}
		machine.code = append(machine.code, 0x48, 0x85, 0xc0, 0x0f, set, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		return nil
	case "is_ok", "is_err":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF %s expects one argument", expression.Name)
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		nilLabel, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, nilLabel); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
		condition := byte(0x94)
		if expression.Name == "is_err" {
			condition = 0x95
		}
		machine.code = append(machine.code, 0x0f, condition, 0xc0, 0x48, 0x0f, 0xb6, 0xc0)
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(nilLabel); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "unwrap_or":
		if len(args) != 2 {
			return fmt.Errorf("direct KIR ELF unwrap_or expects two arguments")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x50)
		if err := builder.emitExpr(args[1]); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xc6, 0x5f, 0x48, 0x85, 0xff)
		none, done := machine.newLabel(), machine.newLabel()
		if err := machine.emitConditionalJump(0x84, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x47, 0x08)
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x89, 0xf0)
		return machine.bind(done)
	case "result_error":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF result_error expects one argument")
		}
		if err := builder.emitExpr(args[0]); err != nil {
			return err
		}
		none, done := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x48, 0x85, 0xc0)
		if err := machine.emitConditionalJump(0x84, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
		if err := machine.emitConditionalJump(0x84, none); err != nil {
			return err
		}
		machine.code = append(machine.code, 0x48, 0x8b, 0x78, 0x08, 0x48, 0xbe, 1, 0, 0, 0, 0, 0, 0, 0)
		machine.boxRuntimeUsed = true
		if err := machine.emitLabelCall(machine.boxAllocLabel); err != nil {
			return err
		}
		if err := machine.emitJump(done); err != nil {
			return err
		}
		if err := machine.bind(none); err != nil {
			return err
		}
		machine.emitMoveImmediate(0)
		return machine.bind(done)
	case "result_unwrap":
		if len(args) != 1 {
			return fmt.Errorf("direct KIR ELF result_unwrap expects one argument")
		}
		return builder.emitResultUnwrap(expression, args[0])
	default:
		return fmt.Errorf("direct KIR ELF does not lower builtin %q", expression.Name)
	}
}

func (builder *kirDirectBuilder) emitStringCast(expression *KIRExpr) error {
	if expression == nil || len(builder.exprArgs(expression)) != 1 {
		return fmt.Errorf("direct KIR ELF str expects one Display argument")
	}
	argument := builder.exprArgs(expression)[0]
	if argument.Type == "Bytes" {
		return builder.emitBytesDisplay(argument)
	}
	if argument.Type == "TaskGroup" {
		builder.machine.emitStringAddress("<TaskGroup>")
		return nil
	}
	if _, thread := directThreadElementType(argument.Type); thread {
		builder.machine.emitStringAddress("<Thread>")
		return nil
	}
	typ, err := builder.machineType(argument.Type)
	if err != nil {
		return err
	}
	if typ.Kind == TyString {
		return builder.emitExpr(argument)
	}
	if typ.Kind == TyNil {
		builder.machine.emitStringAddress("nil")
		return nil
	}
	if typ.Kind == TyEnum {
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		return builder.machine.emitEnumDisplay(builder.enums[argument.Type])
	}
	kind := uint64(0)
	switch typ.Kind {
	case TyInt:
		kind = 0
	case TyUInt:
		kind = 1
	case TyBool:
		kind = 2
	default:
		return fmt.Errorf("direct KIR ELF str does not support %s", argument.Type)
	}
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	builder.machine.code = append(builder.machine.code, 0x48, 0x89, 0xc7, 0x48, 0xbe)
	var displayKind [8]byte
	binary.LittleEndian.PutUint64(displayKind[:], kind)
	builder.machine.code = append(builder.machine.code, displayKind[:]...)
	builder.machine.hostRuntimeUsed = true
	builder.machine.intToStringUsed = true
	return builder.machine.emitLabelCall(builder.machine.intToStringLabel)
}

func (builder *kirDirectBuilder) emitBytesDisplay(argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x48, 0x8b, 0x00) // RAX = byte length
	machine.code = append(machine.code, 0x48, 0x89, 0xc7, 0x48, 0xbe)
	var displayKind [8]byte
	binary.LittleEndian.PutUint64(displayKind[:], 1) // UInt
	machine.code = append(machine.code, displayKind[:]...)
	machine.hostRuntimeUsed = true
	machine.intToStringUsed = true
	if err := machine.emitLabelCall(machine.intToStringLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1) // RCX = decimal length
	machine.emitStringAddress("<Bytes:")
	if err := machine.emitStringConcatCall(); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x89, 0xc1) // preserve left string
	machine.emitStringAddress(">")
	machine.code = append(machine.code, 0x48, 0x89, 0xc2, 0x48, 0x89, 0xc8, 0x48, 0x89, 0xd1)
	return machine.emitStringConcatCall()
}

func (builder *kirDirectBuilder) emitIntCast(expression *KIRExpr) error {
	if expression == nil || len(builder.exprArgs(expression)) != 1 {
		return fmt.Errorf("direct KIR ELF int expects one numeric, Bool, or String argument")
	}
	argument := builder.exprArgs(expression)[0]
	typ, err := builder.machineType(argument.Type)
	if err != nil {
		return err
	}
	switch typ.Kind {
	case TyInt, TyBool:
		return builder.emitExpr(argument)
	case TyFloat:
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		return builder.machine.emitIntFromFloat(builder.diag(expression, CatRuntime, "float is outside Int range"))
	case TyUInt:
		if err := builder.emitExpr(argument); err != nil {
			return err
		}
		if typ.Bits == 64 {
			failure := builder.diag(expression, CatRuntime, "UInt is outside Int range")
			builder.machine.code = append(builder.machine.code, 0x48, 0x85, 0xc0)
			return builder.machine.emitConditionalJump(0x88, failure) // js: UInt > MaxInt64
		}
		return nil
	case TyString:
		return builder.emitIntStringCast(expression, argument)
	default:
		return fmt.Errorf("direct KIR ELF int does not lower %s inputs", argument.Type)
	}
}

func (builder *kirDirectBuilder) emitIntStringCast(expression, argument *KIRExpr) error {
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	failure := builder.diag(expression, CatRuntime, "String must be a complete decimal String")
	return builder.machine.emitDecimalInt(failure)
}

func (builder *kirDirectBuilder) emitUnsignedCast(expression *KIRExpr) error {
	if expression == nil || len(builder.exprArgs(expression)) != 1 {
		return fmt.Errorf("direct KIR ELF conversion %s expects one argument", expression.Name)
	}
	argument := builder.exprArgs(expression)[0]
	inputType, err := builder.machineType(argument.Type)
	if err != nil {
		return err
	}
	outputType, err := builder.machineType(expression.Type)
	if err != nil {
		return err
	}
	if inputType.Kind != TyInt && inputType.Kind != TyUInt {
		return fmt.Errorf("direct KIR ELF unsigned conversion expects Int or UInt")
	}
	if err := builder.emitExpr(argument); err != nil {
		return err
	}
	if inputType.Kind == TyInt {
		negative := builder.diag(expression, CatRuntime, "Int is outside unsigned range")
		builder.machine.code = append(builder.machine.code, 0x48, 0x85, 0xc0)
		if err := builder.machine.emitConditionalJump(0x88, negative); err != nil {
			return err
		}
	}
	if outputType.Bits < 64 {
		failure := builder.diag(expression, CatRuntime, "value is outside unsigned range")
		builder.machine.code = append(builder.machine.code, 0x48, 0xb9)
		var maximum [8]byte
		binary.LittleEndian.PutUint64(maximum[:], uint64(1)<<outputType.Bits)
		builder.machine.code = append(builder.machine.code, maximum[:]...)
		builder.machine.code = append(builder.machine.code, 0x48, 0x39, 0xc8)      // cmp rax, rcx
		if err := builder.machine.emitConditionalJump(0x83, failure); err != nil { // jae
			return err
		}
	}
	builder.machine.emitUIntMask(outputType.Bits)
	return nil
}

func (builder *kirDirectBuilder) emitResultUnwrap(call, value *KIRExpr) error {
	if call == nil || value == nil {
		return fmt.Errorf("direct KIR ELF result_unwrap expects one argument")
	}
	_, resultTypes, composite := parseKIRContainerType(value.Type)
	if !composite || !strings.HasPrefix(value.Type, "Result[") || len(resultTypes) != 2 {
		return fmt.Errorf("direct KIR ELF cannot determine result_unwrap payload type")
	}
	payloadType, err := builder.machineType(resultTypes[1])
	if err != nil {
		return err
	}
	switch payloadType.Kind {
	case TyString, TyInt, TyBool, TyUInt:
	default:
		return fmt.Errorf("direct KIR ELF cannot report result_unwrap error payload type %s", resultTypes[1])
	}
	if err := builder.emitExpr(value); err != nil {
		return err
	}
	machine := builder.machine
	machine.code = append(machine.code, 0x48, 0x85, 0xc0)
	if err := machine.emitConditionalJump(0x84, machine.trapLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x83, 0x38, 0)
	errorLabel, join := machine.newLabel(), machine.newLabel()
	if err := machine.emitConditionalJump(0x85, errorLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x48, 0x8b, 0x40, 0x08)
	if err := machine.emitJump(join); err != nil {
		return err
	}
	if err := machine.bind(errorLabel); err != nil {
		return err
	}
	machine.code = append(machine.code, 0x4c, 0x8b, 0x60, 0x08) // preserve error payload in r12
	const payloadMarker = "__DIRECT_KIR_ELF_RESULT_ERROR__"
	source := builder.sources[call.Source]
	if source == nil && call.Source != "" {
		source = &Source{Name: call.Source}
	}
	diagnostic := Diag(CatRuntime, source, call.Line, call.Column, "cannot unwrap error Result: %s", payloadMarker)
	formatted := diagnostic.Format(false)
	parts := strings.SplitN(formatted, payloadMarker, 2)
	if len(parts) != 2 {
		return fmt.Errorf("direct KIR ELF could not format result_unwrap diagnostic")
	}
	if err := machine.emitELFWriteRawTo(parts[0], 2); err != nil {
		return err
	}
	switch payloadType.Kind {
	case TyString:
		machine.code = append(machine.code, 0x4c, 0x89, 0xe0)
		if err := machine.emitELFWriteStringFD(2); err != nil {
			return err
		}
	case TyInt:
		machine.code = append(machine.code, 0x4c, 0x89, 0xe0)
		if err := machine.emitELFIntegerToFD(false, 2); err != nil {
			return err
		}
	case TyUInt:
		machine.code = append(machine.code, 0x4c, 0x89, 0xe0)
		if err := machine.emitELFIntegerToFD(true, 2); err != nil {
			return err
		}
	case TyBool:
		falseLabel, boolDone := machine.newLabel(), machine.newLabel()
		machine.code = append(machine.code, 0x4d, 0x85, 0xe4)
		if err := machine.emitConditionalJump(0x84, falseLabel); err != nil {
			return err
		}
		if err := machine.emitELFWriteRawTo("true", 2); err != nil {
			return err
		}
		if err := machine.emitJump(boolDone); err != nil {
			return err
		}
		if err := machine.bind(falseLabel); err != nil {
			return err
		}
		if err := machine.emitELFWriteRawTo("false", 2); err != nil {
			return err
		}
		if err := machine.bind(boolDone); err != nil {
			return err
		}
	}
	if err := machine.emitELFWriteRawTo(parts[1], 2); err != nil {
		return err
	}
	if err := builder.emitDynamicDiagnosticStack(); err != nil {
		return err
	}
	if err := machine.emitExit(1); err != nil {
		return err
	}
	return machine.bind(join)
}
