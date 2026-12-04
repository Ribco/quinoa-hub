package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

func readKey(path string, size int) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	key, err := base64.StdEncoding.DecodeString(string(data))
	if err != nil {
		return nil, fmt.Errorf("invalid base64 key: %w", err)
	}
	if len(key) != size {
		return nil, fmt.Errorf("invalid key size: expected %d bytes", size)
	}
	return key, nil
}

func writeKey(path string, key []byte, mode os.FileMode) error {
	return os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(key)+"\n"), mode)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "keygen":
		if len(os.Args) != 4 {
			usage()
			os.Exit(1)
		}
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			fail(err)
		}
		if err := writeKey(os.Args[2], private, 0600); err != nil {
			fail(err)
		}
		if err := writeKey(os.Args[3], public, 0644); err != nil {
			fail(err)
		}
		fmt.Println("[OK] Signing keys generated.")
		fmt.Println("Keep the private key secret. Publish only the public key.")

	case "sign":
		if len(os.Args) != 4 {
			usage()
			os.Exit(1)
		}
		private, err := readKey(os.Args[2], ed25519.PrivateKeySize)
		if err != nil {
			fail(err)
		}
		data, err := os.ReadFile(os.Args[3])
		if err != nil {
			fail(err)
		}
		signature := ed25519.Sign(ed25519.PrivateKey(private), data)
		if err := writeKey(os.Args[3]+".sig", signature, 0644); err != nil {
			fail(err)
		}
		fmt.Println("[OK] Signature written to", os.Args[3]+".sig")

	case "verify":
		if len(os.Args) != 5 {
			usage()
			os.Exit(1)
		}
		public, err := readKey(os.Args[2], ed25519.PublicKeySize)
		if err != nil {
			fail(err)
		}
		data, err := os.ReadFile(os.Args[3])
		if err != nil {
			fail(err)
		}
		signature, err := readKey(os.Args[4], ed25519.SignatureSize)
		if err != nil {
			fail(err)
		}
		if !ed25519.Verify(ed25519.PublicKey(public), data, signature) {
			fmt.Fprintln(os.Stderr, "[FAIL] Signature verification failed.")
			os.Exit(1)
		}
		fmt.Println("[OK] Signature verified.")

	default:
		usage()
		os.Exit(1)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "Error:", err)
	os.Exit(1)
}

func usage() {
	fmt.Println(`Quinoa Hub Signing Tool

Usage:
  qhub-sign keygen <private-key> <public-key>
  qhub-sign sign <private-key> <file>
  qhub-sign verify <public-key> <file> <signature-file>`)
}
