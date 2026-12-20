package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// sealPayload encrypts p into a Bark ciphertext envelope, keeping only ID on the outer payload.
func sealPayload(mode, key string, p BarkPayload) (BarkPayload, error) {
	plain, err := json.Marshal(p)
	if err != nil {
		return BarkPayload{}, err
	}
	rawLen := 12
	if mode == "gcm" {
		rawLen = 9
	}
	raw := make([]byte, rawLen)
	if _, err := rand.Read(raw); err != nil {
		return BarkPayload{}, fmt.Errorf("generate iv: %w", err)
	}
	iv := base64.RawURLEncoding.EncodeToString(raw)
	ct, err := encryptBarkWithIV(mode, []byte(key), []byte(iv), plain)
	if err != nil {
		return BarkPayload{}, err
	}
	return BarkPayload{Ciphertext: ct, IV: iv, ID: p.ID}, nil
}

func encryptBarkWithIV(mode string, key, iv, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("aes cipher: %w", err)
	}
	switch mode {
	case "cbc":
		if len(iv) != aes.BlockSize {
			return "", fmt.Errorf("cbc iv must be %d bytes, got %d", aes.BlockSize, len(iv))
		}
		pad := aes.BlockSize - len(plaintext)%aes.BlockSize
		buf := make([]byte, len(plaintext)+pad)
		copy(buf, plaintext)
		for i := len(plaintext); i < len(buf); i++ {
			buf[i] = byte(pad)
		}
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(buf, buf)
		return base64.StdEncoding.EncodeToString(buf), nil
	case "gcm":
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return "", fmt.Errorf("aes-gcm: %w", err)
		}
		if len(iv) != gcm.NonceSize() {
			return "", fmt.Errorf("gcm iv must be %d bytes, got %d", gcm.NonceSize(), len(iv))
		}
		return base64.StdEncoding.EncodeToString(gcm.Seal(nil, iv, plaintext, nil)), nil
	default:
		return "", fmt.Errorf("unsupported encryption mode %q", mode)
	}
}
