// knock.go — generates a valid Flow A knock signature for testing.
// Usage: go run scripts/knock.go <knock-key>
// Example: go run scripts/knock.go "$(vault kv get -field=value secret/fortis/knock-key)"
package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/knock.go <knock-key-base64>")
		os.Exit(1)
	}

	keyB64 := os.Args[1]
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		fmt.Fprintln(os.Stderr, "invalid base64 key:", err)
		os.Exit(1)
	}

	timestamp := strconv.FormatInt(time.Now().Unix(), 10)

	mac := hmac.New(sha256.New, key)
	fmt.Fprint(mac, timestamp)
	signature := hex.EncodeToString(mac.Sum(nil))

	fmt.Println("timestamp:", timestamp)
	fmt.Println("signature:", signature)
	fmt.Println()
	fmt.Printf(`{"signature": "%s", "timestamp": "%s"}`+"\n", signature, timestamp)
}
