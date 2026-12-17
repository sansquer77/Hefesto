// Command roe-sign signs a validated ROE JSON document outside the Hefesto
// server. Keep the private key on an offline signing workstation or HSM.
package main

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Autumn-27/hefesto/roe"
)

func main() {
	inPath := flag.String("in", "", "path to the unsigned ROE JSON document")
	keyPath := flag.String("key", "", "path to a PKCS#8 Ed25519 private key PEM")
	keyID := flag.String("key-id", "", "stable identifier for the signing key")
	signedAt := flag.String("signed-at", "", "UTC RFC3339 signing time")
	outPath := flag.String("out", "", "path for the signed ROE JSON")
	flag.Parse()
	if *inPath == "" || *keyPath == "" || *keyID == "" || *signedAt == "" || *outPath == "" {
		flag.Usage()
		os.Exit(2)
	}
	docRaw, err := os.ReadFile(*inPath)
	fatal(err)
	var doc roe.Document
	if err := decodeStrict(docRaw, &doc); err != nil {
		fatal(fmt.Errorf("read ROE document: %w", err))
	}
	keyRaw, err := os.ReadFile(*keyPath)
	fatal(err)
	block, _ := pem.Decode(keyRaw)
	if block == nil || !strings.EqualFold(block.Type, "PRIVATE KEY") {
		fatal(fmt.Errorf("private key must be PKCS#8 PEM"))
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	fatal(err)
	privateKey, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		fatal(fmt.Errorf("private key is not Ed25519"))
	}
	ts, err := time.Parse(time.RFC3339Nano, *signedAt)
	fatal(err)
	if ts.Location() != time.UTC {
		fatal(fmt.Errorf("signed-at must use UTC Z"))
	}
	signed, err := roe.Sign(doc, *keyID, privateKey, ts)
	fatal(err)
	out, err := roe.EncodeSigned(signed)
	fatal(err)
	fatal(os.WriteFile(*outPath, out, 0o600))
}

func decodeStrict(raw []byte, dst any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func fatal(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
