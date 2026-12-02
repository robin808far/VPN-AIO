// Package crypto provides cryptographic utilities for password hashing and verification,
// and for encrypting-at-rest the API tokens this panel holds for remote Nodes.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// nodeTokenKeyEnv, when set, is used verbatim (base64 or raw 32 bytes after
// decoding) as the AES-256 key for Node API token encryption. Mirrors the
// config.VPNAIO_* env override pattern so an operator CAN pin a key (e.g. to
// share it across a fleet of panels or restore after a lost key file), but
// nothing requires it: see keyFilePath for the no-env default.
const nodeTokenKeyEnv = "VPNAIO_NODE_TOKEN_KEY"

// encPrefix tags a value in the Node.Token column as our encrypted format, so
// a value written by the OLD plaintext-token code (no prefix) is recognized
// and lazily re-encrypted in place on next save, rather than mistaken for
// already-encrypted ciphertext or silently corrupted.
const encPrefix = "ntk1:"

var (
	keyOnce sync.Once
	keyErr  error
	key     []byte
)

// keyFolder is where the generated key persists across restarts when
// nodeTokenKeyEnv is not set. crypto must not import config (layering), so
// the folder is passed in by the caller at startup -- see SetNodeTokenKeyFolder.
var keyFolder = "."

// SetNodeTokenKeyFolder tells this package where to persist the generated key
// file when no VPNAIO_NODE_TOKEN_KEY is set. Call it once at startup, before
// any Encrypt/Decrypt, with config.GetDBFolderPath(). Safe to call more than
// once (e.g. in tests); it only affects a key not yet loaded.
func SetNodeTokenKeyFolder(folder string) {
	keyFolder = folder
}

func keyFilePath() string {
	return filepath.Join(keyFolder, ".vpn-aio-node-token.key")
}

// loadOrCreateKey resolves the AES-256 key once per process: the env override
// if set, else a key persisted on disk, generating and persisting a new
// random one on first run. A file written with mode 0600 and an O_EXCL create
// avoids a second process racing the same first run into clobbering it.
func loadOrCreateKey() ([]byte, error) {
	keyOnce.Do(func() {
		if v := strings.TrimSpace(os.Getenv(nodeTokenKeyEnv)); v != "" {
			decoded, err := base64.StdEncoding.DecodeString(v)
			if err != nil || len(decoded) != 32 {
				// Accept a raw 32-byte string too, so copy-pasting a key is forgiving.
				if len(v) == 32 {
					key = []byte(v)
					return
				}
				keyErr = fmt.Errorf("%s must decode to 32 bytes (base64 or raw): %w", nodeTokenKeyEnv, err)
				return
			}
			key = decoded
			return
		}

		path := keyFilePath()
		if data, err := os.ReadFile(path); err == nil {
			decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
			if derr != nil || len(decoded) != 32 {
				keyErr = fmt.Errorf("node token key file %s is corrupt (expected 32 bytes base64)", path)
				return
			}
			key = decoded
			return
		} else if !os.IsNotExist(err) {
			keyErr = fmt.Errorf("reading node token key file %s: %w", path, err)
			return
		}

		fresh := make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, fresh); err != nil {
			keyErr = fmt.Errorf("generating node token key: %w", err)
			return
		}
		encoded := base64.StdEncoding.EncodeToString(fresh)
		if err := os.MkdirAll(keyFolder, 0o700); err != nil {
			keyErr = fmt.Errorf("creating node token key folder %s: %w", keyFolder, err)
			return
		}
		// O_EXCL: if another process won the race and created it first, fall
		// through to reading its file instead of overwriting it.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			if os.IsExist(err) {
				data, rerr := os.ReadFile(path)
				if rerr != nil {
					keyErr = fmt.Errorf("reading node token key file %s after create race: %w", path, rerr)
					return
				}
				decoded, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
				if derr != nil || len(decoded) != 32 {
					keyErr = fmt.Errorf("node token key file %s is corrupt (expected 32 bytes base64)", path)
					return
				}
				key = decoded
				return
			}
			keyErr = fmt.Errorf("creating node token key file %s: %w", path, err)
			return
		}
		defer f.Close()
		if _, err := f.WriteString(encoded); err != nil {
			keyErr = fmt.Errorf("writing node token key file %s: %w", path, err)
			return
		}
		key = fresh
	})
	return key, keyErr
}

// EncryptNodeToken returns plaintext encrypted at rest, tagged with encPrefix.
// Empty input returns empty output (an unregistered/never-set token stays
// empty, not a ciphertext of the empty string).
func EncryptNodeToken(plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	k, err := loadOrCreateKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return encPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptNodeToken reverses EncryptNodeToken. A value with no encPrefix is
// treated as a legacy PLAINTEXT token (written by the old monitoring-only
// code before this encryption existed) and returned as-is: callers that save
// it back (NodeService.Update et al.) always call EncryptNodeToken first, so
// an old row self-heals into encrypted form the next time it is touched,
// instead of locking the operator out of an already-registered node.
func DecryptNodeToken(stored string) (string, error) {
	if stored == "" {
		return "", nil
	}
	if !strings.HasPrefix(stored, encPrefix) {
		return stored, nil // legacy plaintext row, not yet migrated
	}
	k, err := loadOrCreateKey()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encPrefix))
	if err != nil {
		return "", fmt.Errorf("decoding stored node token: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("stored node token is truncated")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypting stored node token: %w", err)
	}
	return string(plain), nil
}
