// Package secret 目标库凭据的静态加密（AES-256-GCM）。
// 主密钥来自环境变量 DSC_MASTER_KEY（64 位 hex = 32 字节）。
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

type Box struct {
	aead cipher.AEAD
}

func NewBox(masterHex string) (*Box, error) {
	key, err := hex.DecodeString(masterHex)
	if err != nil || len(key) != 32 {
		return nil, errors.New("DSC_MASTER_KEY 必须是 64 位 hex（32 字节）")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal 加密。输出 nonce||ciphertext。
func (b *Box) Seal(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plaintext, nil), nil
}

// Open 解密。
func (b *Box) Open(sealed []byte) ([]byte, error) {
	ns := b.aead.NonceSize()
	if len(sealed) < ns {
		return nil, fmt.Errorf("密文长度不足")
	}
	return b.aead.Open(nil, sealed[:ns], sealed[ns:], nil)
}
