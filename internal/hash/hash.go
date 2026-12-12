package hash

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

type Result struct {
	Hash    string
	Skipped bool
	Reason  string
}

func SumBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func SumFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// ForFile hashes a file unless it exceeds the configured limit (0 = unlimited).
func ForFile(path string, maxBytes int64) (Result, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Result{}, err
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return Result{
			Skipped: true,
			Reason:  fmt.Sprintf("file size %d bytes exceeds the hash limit of %d bytes", info.Size(), maxBytes),
		}, nil
	}
	value, err := SumFile(path)
	if err != nil {
		return Result{}, err
	}
	return Result{Hash: value}, nil
}
