package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

// PKCEChallenge holds the PKCE code verifier and challenge for OAuth2 authentication.
type PKCEChallenge struct {
	Verifier  string
	Challenge string
	Method    string
}

// GeneratePKCE creates a new PKCE challenge using SHA256 method.
// This implements RFC 7636 - Proof Key for Code Exchange by OAuth Public Clients.
func GeneratePKCE() (*PKCEChallenge, error) {
	// Generate a cryptographically secure random code verifier
	// RFC 7636 requires 43-128 characters from [A-Z] / [a-z] / [0-9] / "-" / "." / "_" / "~"
	verifierBytes := make([]byte, 32) // 32 bytes = 43 base64url chars (after padding removal)
	if _, err := rand.Read(verifierBytes); err != nil {
		return nil, fmt.Errorf("failed to generate random bytes for PKCE verifier: %w", err)
	}

	// Encode as base64url without padding
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)

	// Generate SHA256 challenge
	hash := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(hash[:])

	return &PKCEChallenge{
		Verifier:  verifier,
		Challenge: challenge,
		Method:    "S256",
	}, nil
}

// GenerateState creates a cryptographically secure random state parameter for OAuth2.
func GenerateState() (string, error) {
	stateBytes := make([]byte, 32) // 32 bytes = 43 base64url chars
	if _, err := rand.Read(stateBytes); err != nil {
		return "", fmt.Errorf("failed to generate random bytes for OAuth state: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(stateBytes), nil
}