package kry

import (
	"encoding/hex"
	"fmt"
	"runtime"
	"strings"
	"testing"
)

func TestDirectAESGCMMatchesInterpreter(t *testing.T) {
	const key = "31bdadd96698c204aa9ce1448ea94ae1fb4a9a0b3c9d773b51bb1822666b8f22"
	const wrongKey = "0000000000000000000000000000000000000000000000000000000000000000"
	const nonce = "0d18e06c7c725ac9e362e1ce"
	const plaintext = "2db5168e932556f8089a0622981d017d"
	const ciphertext = "fa4362189661d163fcd6a56d8bf0405ad636ac1bbedd5cc3ee727dc2ab4a9489"
	const tamperedCiphertext = "fa4362189661d163fcd6a56d8bf0405ad636ac1bbedd5cc3ee727dc2ab4a9488"

	source := fmt.Sprintf(`fn show_encrypt(label: String, result: Result[Bytes, String]) -> Nil {
    match result {
        ok(value) => { println(label + ":ok:" + hex_encode(value)) }
        err(problem) => { println(label + ":err:" + problem) }
    }
}
fn show_decrypt(label: String, result: Result[Bytes, String]) -> Nil {
    match result {
        ok(value) => { println(label + ":ok:" + hex_encode(value)) }
        err(problem) => { println(label + ":err:" + problem) }
    }
}
fn main() -> Nil {
    let key: Bytes = result_unwrap(hex_decode(%q))
    let wrong_key: Bytes = result_unwrap(hex_decode(%q))
    let nonce: Bytes = result_unwrap(hex_decode(%q))
    let plaintext: Bytes = result_unwrap(hex_decode(%q))
    let ciphertext: Bytes = result_unwrap(hex_decode(%q))
    let tampered: Bytes = result_unwrap(hex_decode(%q))
    let short_key: Bytes = result_unwrap(hex_decode("00"))
    let short_nonce: Bytes = result_unwrap(hex_decode("00"))
    let short_ciphertext: Bytes = result_unwrap(hex_decode("00"))
    let empty_plaintext: Bytes = string_to_bytes("")
    let partial_plaintext: Bytes = string_to_bytes("abc")
    let multi_block_plaintext: Bytes = string_to_bytes("abcdefghijklmnopqrstuvwxyz1234567")
    let empty_ciphertext: Bytes = result_unwrap(crypto_aes_gcm_encrypt(key, nonce, empty_plaintext))
    let partial_ciphertext: Bytes = result_unwrap(crypto_aes_gcm_encrypt(key, nonce, partial_plaintext))
    let multi_block_ciphertext: Bytes = result_unwrap(crypto_aes_gcm_encrypt(key, nonce, multi_block_plaintext))

    show_encrypt("encrypt_vector", crypto_aes_gcm_encrypt(key, nonce, plaintext))
    show_decrypt("decrypt_vector", crypto_aes_gcm_decrypt(key, nonce, ciphertext))
    show_decrypt("decrypt_wrong_key", crypto_aes_gcm_decrypt(wrong_key, nonce, ciphertext))
    show_decrypt("decrypt_wrong_tag", crypto_aes_gcm_decrypt(key, nonce, tampered))
    show_decrypt("decrypt_short_ciphertext", crypto_aes_gcm_decrypt(key, nonce, short_ciphertext))
    show_encrypt("encrypt_short_key", crypto_aes_gcm_encrypt(short_key, nonce, plaintext))
    show_decrypt("decrypt_short_key", crypto_aes_gcm_decrypt(short_key, nonce, ciphertext))
    show_encrypt("encrypt_short_nonce", crypto_aes_gcm_encrypt(key, short_nonce, plaintext))
    show_decrypt("decrypt_short_nonce", crypto_aes_gcm_decrypt(key, short_nonce, ciphertext))
    show_encrypt("encrypt_empty", ok(empty_ciphertext))
    show_decrypt("decrypt_empty", crypto_aes_gcm_decrypt(key, nonce, empty_ciphertext))
    show_encrypt("encrypt_partial", ok(partial_ciphertext))
    show_decrypt("decrypt_partial", crypto_aes_gcm_decrypt(key, nonce, partial_ciphertext))
    show_encrypt("encrypt_multi_block", ok(multi_block_ciphertext))
    show_decrypt("decrypt_multi_block", crypto_aes_gcm_decrypt(key, nonce, multi_block_ciphertext))
    return nil
}
`, key, wrongKey, nonce, plaintext, ciphertext, tamperedCiphertext)

	interpreted, diagnostic := runInterpreterCapture(t, source)
	if diagnostic != nil {
		t.Fatalf("interpreter failed: %s", diagnostic.Message)
	}
	keyBytes, err := hex.DecodeString(key)
	if err != nil {
		t.Fatal(err)
	}
	nonceBytes, err := hex.DecodeString(nonce)
	if err != nil {
		t.Fatal(err)
	}
	emptyCiphertext, err := cryptoAESGCMEncrypt(keyBytes, nonceBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	partialPlaintext := []byte("abc")
	partialCiphertext, err := cryptoAESGCMEncrypt(keyBytes, nonceBytes, partialPlaintext)
	if err != nil {
		t.Fatal(err)
	}
	multiBlockPlaintext := []byte("abcdefghijklmnopqrstuvwxyz1234567")
	multiBlockCiphertext, err := cryptoAESGCMEncrypt(keyBytes, nonceBytes, multiBlockPlaintext)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"encrypt_vector:ok:" + ciphertext,
		"decrypt_vector:ok:" + plaintext,
		"decrypt_wrong_key:err:AES-GCM authentication failed",
		"decrypt_wrong_tag:err:AES-GCM authentication failed",
		"decrypt_short_ciphertext:err:AES-GCM authentication failed",
		"encrypt_short_key:err:AES-256-GCM key must be 32 bytes",
		"decrypt_short_key:err:AES-256-GCM key must be 32 bytes",
		"encrypt_short_nonce:err:AES-GCM nonce must be 12 bytes",
		"decrypt_short_nonce:err:AES-GCM nonce must be 12 bytes",
		"encrypt_empty:ok:" + hex.EncodeToString(emptyCiphertext),
		"decrypt_empty:ok:",
		"encrypt_partial:ok:" + hex.EncodeToString(partialCiphertext),
		"decrypt_partial:ok:" + hex.EncodeToString(partialPlaintext),
		"encrypt_multi_block:ok:" + hex.EncodeToString(multiBlockCiphertext),
		"decrypt_multi_block:ok:" + hex.EncodeToString(multiBlockPlaintext),
		"",
	}, "\n")
	if interpreted != want {
		t.Fatalf("interpreter AES-GCM result differs from the NIST vector and error contract:\n got %q\nwant %q", interpreted, want)
	}

	if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
		assertDirectKIRMatchesInterpreter(t, source, "aes-gcm")
	}
	if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
		peInterpreted, diagnostic, peOutput, peStderr, peStatus := runDirectPEBuiltinOutcome(t, source, DefaultLimits())
		if diagnostic != nil || peInterpreted != interpreted || peOutput != interpreted || peStderr != "" || peStatus != 0 {
			t.Fatalf("direct PE AES-GCM stdout/stderr/status = %q/%q/%d, interpreter = %q, diagnostic = %v", peOutput, peStderr, peStatus, peInterpreted, diagnostic)
		}
	}
}
