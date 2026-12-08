package replay

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestLZMADecodeVectors(t *testing.T) {
	for _, v := range lzmaVectors {
		plain, _ := hex.DecodeString(v.plain)
		packed, _ := hex.DecodeString(v.packed)
		got, err := lzmaDecode(packed)
		if err != nil {
			t.Fatalf("%s: %v", v.name, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("%s: got %d bytes, want %d", v.name, len(got), len(plain))
		}
	}
}

func TestLZMADecodeTruncatedAndCorrupt(t *testing.T) {
	for _, v := range lzmaVectors {
		packed, _ := hex.DecodeString(v.packed)
		for n := 0; n < len(packed)-1; n++ {
			_, _ = lzmaDecode(packed[:n]) // must not panic
		}
		for i := lzmaHeaderSize; i < len(packed); i++ {
			bad := append([]byte(nil), packed...)
			bad[i] ^= 0x55
			_, _ = lzmaDecode(bad)
		}
	}
}

func TestLZMADecodeRejects(t *testing.T) {
	if _, err := lzmaDecode(nil); err == nil {
		t.Fatal("empty input")
	}
	bad := make([]byte, 18)
	bad[0] = 225
	if _, err := lzmaDecode(bad); err == nil {
		t.Fatal("bad props")
	}
	huge := []byte{93, 0, 0, 0, 1, 0xff, 0xff, 0xff, 0xff, 0xff, 0, 0, 0, 0, 0, 0, 0, 0}
	if _, err := lzmaDecode(huge); err == nil {
		t.Fatal("huge size")
	}
}

func TestLZMAHalfStreamIsError(t *testing.T) {
	packed, _ := hex.DecodeString(lzmaVectors[1].packed)
	if _, err := lzmaDecode(packed[:len(packed)/2]); err == nil {
		t.Fatal("expected error for half stream")
	}
}
