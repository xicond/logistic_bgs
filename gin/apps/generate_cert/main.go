package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	dirFlag := flag.String("dir", "certs", "Output directory for generated RSA certificates")
	forceFlag := flag.Bool("force", false, "Overwrite existing certificate files if they already exist")
	bitsFlag := flag.Int("bits", 2048, "RSA key size in bits")
	flag.Parse()

	targetDir := *dirFlag
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output directory '%s': %v\n", targetDir, err)
		os.Exit(1)
	}

	accessPrivPath := filepath.Join(targetDir, "jwt_access_private.pem")
	accessPubPath := filepath.Join(targetDir, "jwt_access_public.pem")
	refreshPrivPath := filepath.Join(targetDir, "jwt_refresh_private.pem")
	refreshPubPath := filepath.Join(targetDir, "jwt_refresh_public.pem")

	// 1. Access Token Key Pair
	if shouldGenerate(accessPrivPath, accessPubPath, *forceFlag) {
		fmt.Printf("[INFO] Generating Access Token RSA key pair (%d-bit)...\n", *bitsFlag)
		if err := generateKeyPair(*bitsFlag, accessPrivPath, accessPubPath); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to generate access token keys: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[OK] Generated: %s & %s\n", accessPrivPath, accessPubPath)
	} else {
		fmt.Printf("[SKIP] Access token keys already exist: %s (use -force to overwrite)\n", accessPrivPath)
	}

	// 2. Refresh Token Key Pair
	if shouldGenerate(refreshPrivPath, refreshPubPath, *forceFlag) {
		fmt.Printf("Generating Refresh Token RSA key pair (%d-bit)...\n", *bitsFlag)
		if err := generateKeyPair(*bitsFlag, refreshPrivPath, refreshPubPath); err != nil {
			fmt.Fprintf(os.Stderr, "Failed to generate refresh token keys: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[OK] Generated: %s & %s\n", refreshPrivPath, refreshPubPath)
	} else {
		fmt.Printf("[SKIP] Refresh token keys already exist: %s (use -force to overwrite)\n", refreshPrivPath)
	}

	fmt.Println("RSA certificates generation completed successfully.")
}

func shouldGenerate(privPath, pubPath string, force bool) bool {
	if force {
		return true
	}
	_, privErr := os.Stat(privPath)
	_, pubErr := os.Stat(pubPath)
	return os.IsNotExist(privErr) || os.IsNotExist(pubErr)
}

func generateKeyPair(bits int, privPath, pubPath string) error {
	privKey, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		return fmt.Errorf("rsa.GenerateKey: %w", err)
	}

	privDER, err := x509.MarshalPKCS8PrivateKey(privKey)
	if err != nil {
		return fmt.Errorf("x509.MarshalPKCS8PrivateKey: %w", err)
	}
	privBlock := &pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: privDER,
	}

	if err := os.WriteFile(privPath, pem.EncodeToMemory(privBlock), 0600); err != nil {
		return fmt.Errorf("write private key file: %w", err)
	}

	pubDER, err := x509.MarshalPKIXPublicKey(&privKey.PublicKey)
	if err != nil {
		return fmt.Errorf("x509.MarshalPKIXPublicKey: %w", err)
	}
	pubBlock := &pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubDER,
	}

	if err := os.WriteFile(pubPath, pem.EncodeToMemory(pubBlock), 0644); err != nil {
		return fmt.Errorf("write public key file: %w", err)
	}

	return nil
}
