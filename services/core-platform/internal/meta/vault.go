package meta

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
)

type VaultRecord struct {
	KMSKeyID   string
	DEKWrapped []byte
	Ciphertext []byte
	Algorithm  string
	ObjectKey  string
	SHA256Hex  string
	RegionID   string
}

type CellVault struct {
	mu   sync.Mutex
	rows map[string]VaultRecord
}

func NewCellVault() *CellVault {
	return &CellVault{rows: map[string]VaultRecord{}}
}

func (c *CellVault) Put(workspace string, rec VaultRecord) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows[workspace+"\n"+rec.ObjectKey] = rec
}

func (c *CellVault) Read(callerWorkspace, objectKey string) (VaultRecord, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rec, ok := c.rows[callerWorkspace+"\n"+objectKey]
	if !ok {
		return VaultRecord{}, errors.New("rls")
	}
	return rec, nil
}

func SealToken(kek, plaintext []byte, region, objectID string) (VaultRecord, error) {
	if len(kek) != 32 || region == "" || objectID == "" {
		return VaultRecord{}, errors.New("vault")
	}
	dek := make([]byte, 32)
	if _, err := rand.Read(dek); err != nil {
		return VaultRecord{}, err
	}
	wrapped, err := gcmSeal(kek, dek)
	if err != nil {
		return VaultRecord{}, err
	}
	body, err := gcmSeal(dek, plaintext)
	if err != nil {
		return VaultRecord{}, err
	}
	sum := sha256.Sum256(body)
	for i := range dek {
		dek[i] = 0
	}
	return VaultRecord{
		KMSKeyID:   "local-kek",
		DEKWrapped: wrapped,
		Ciphertext: body,
		Algorithm:  "AES-256-GCM",
		ObjectKey:  region + "/tokens/" + objectID,
		SHA256Hex:  hex.EncodeToString(sum[:]),
		RegionID:   region,
	}, nil
}

func OpenToken(kek []byte, rec VaultRecord) ([]byte, error) {
	dek, err := gcmOpen(kek, rec.DEKWrapped)
	if err != nil {
		return nil, err
	}
	defer func() {
		for i := range dek {
			dek[i] = 0
		}
	}()
	if len(dek) != 32 {
		return nil, errors.New("dek")
	}
	return gcmOpen(dek, rec.Ciphertext)
}

func gcmSeal(key, plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plaintext, nil), nil
}

func gcmOpen(key, packed []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(packed) < aead.NonceSize() {
		return nil, errors.New("ciphertext")
	}
	nonce := packed[:aead.NonceSize()]
	return aead.Open(nil, nonce, packed[aead.NonceSize():], nil)
}
