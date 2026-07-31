package yun139

import (
	"bytes"
	"encoding/hex"
	"testing"
)

func TestPKCS7RoundTripAndStrictValidation(t *testing.T) {
	for _, input := range [][]byte{nil, []byte("a"), bytes.Repeat([]byte{'x'}, 16)} {
		padded, err := pkcs7Pad(input, 16)
		if err != nil {
			t.Fatal(err)
		}
		got, err := pkcs7Unpad(padded, 16)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, input) {
			t.Fatalf("round trip = %x, want %x", got, input)
		}
	}
	invalid := [][]byte{
		{},
		bytes.Repeat([]byte{0}, 16),
		append(bytes.Repeat([]byte{'x'}, 14), 1, 2),
		bytes.Repeat([]byte{17}, 16),
	}
	for _, input := range invalid {
		if _, err := pkcs7Unpad(input, 16); err == nil {
			t.Fatalf("pkcs7Unpad(%x) unexpectedly succeeded", input)
		}
	}
}

func TestAESCBCKnownVectorRoundTrip(t *testing.T) {
	key, _ := hex.DecodeString("00112233445566778899aabbccddeeff")
	iv, _ := hex.DecodeString("0102030405060708090a0b0c0d0e0f10")
	plaintext := []byte("sensitive payload")
	ciphertext, err := aesCBCEncrypt(plaintext, key, iv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := aesCBCDecrypt(ciphertext, key, iv)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plaintext) {
		t.Fatalf("decrypted = %q, want %q", got, plaintext)
	}
	ciphertext[len(ciphertext)-2] ^= 1
	if _, err := aesCBCDecrypt(ciphertext, key, iv); err == nil {
		t.Fatal("tampered padding unexpectedly accepted")
	}
}

func TestCanonicalJSONSortsKeysAndNormalizesJSONStringValues(t *testing.T) {
	got, err := canonicalJSON(map[string]any{"z": "a&b", "numeric": "886", "a": map[string]any{"y": 2, "x": 1}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":{"x":1,"y":2},"numeric":886,"z":"a&b"}`
	if string(got) != want {
		t.Fatalf("canonicalJSON = %s, want %s", got, want)
	}
}
