package jwt

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecryptAsymmetricPassword(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	svc := &JWTService{
		accessPrivateKey: privKey,
		accessPublicKey:  &privKey.PublicKey,
	}
	plainPassword := "SecretPassword123!@#"

	t.Run("RSA-OAEP SHA-256", func(t *testing.T) {
		cipherBytes, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, &privKey.PublicKey, []byte(plainPassword), nil)
		require.NoError(t, err)

		b64 := base64.StdEncoding.EncodeToString(cipherBytes)
		decrypted, err := svc.DecryptAsymmetricPassword(b64)
		require.NoError(t, err)
		assert.Equal(t, plainPassword, decrypted)
	})

	t.Run("RSA-OAEP SHA-1", func(t *testing.T) {
		cipherBytes, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, &privKey.PublicKey, []byte(plainPassword), nil)
		require.NoError(t, err)

		b64 := base64.StdEncoding.EncodeToString(cipherBytes)
		decrypted, err := svc.DecryptAsymmetricPassword(b64)
		require.NoError(t, err)
		assert.Equal(t, plainPassword, decrypted)
	})

	t.Run("Invalid Cipher", func(t *testing.T) {
		_, err := svc.DecryptAsymmetricPassword("invalid-base64@@@")
		assert.Error(t, err)

		_, err = svc.DecryptAsymmetricPassword(base64.StdEncoding.EncodeToString([]byte("random-corrupt-bytes")))
		assert.Error(t, err)
	})
}
