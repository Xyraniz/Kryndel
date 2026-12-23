package kry

import (
	"runtime"
	"strings"
	"testing"
)

func TestDirectELFMD5MatchesInterpreter(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("generated ELF execution requires Linux/amd64")
	}
	assertDirectKIRMatchesInterpreter(t, strings.ReplaceAll(nativeSHA1Source(), "crypto_sha1", "crypto_md5"), "md5")
}

func TestDirectPEMD5MatchesInterpreter(t *testing.T) {
	assertDirectPECryptoOutcome(t, strings.ReplaceAll(nativeSHA1Source(), "crypto_sha1", "crypto_md5"))
}
