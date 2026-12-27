package stack

import (
	"crypto/sha1"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func certID(home string) (string, error) {
	data, err := os.ReadFile(filepath.Join(home, "data", "caddy", "pki", "authorities", "local", "root.crt"))
	if err != nil {
		return "", err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("Chứng chỉ không hợp lệ")
	}
	// Windows certutil identifies an existing certificate by its SHA-1 thumbprint.
	return fmt.Sprintf("%X", sha1.Sum(block.Bytes)), nil
}
