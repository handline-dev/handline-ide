package devices

import (
	"crypto/sha256"
	"fmt"
)

// ApprovalCode is the six-digit display value for a device.ask exchange, as described in the contract.
func ApprovalCode(mainKey, newKey, nonce, challenge [32]byte) string {
	hash := sha256.New()
	hash.Write([]byte("handline approve v1"))
	hash.Write(mainKey[:])
	hash.Write(newKey[:])
	hash.Write(nonce[:])
	hash.Write(challenge[:])
	code := 0
	for _, octet := range hash.Sum(nil) {
		code = (code*256 + int(octet)) % 1_000_000
	}
	return fmt.Sprintf("%06d", code)
}
