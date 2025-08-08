package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/charmbracelet/crush/internal/config"
)

// TokenInfo holds OAuth token information with expiration tracking.
type TokenInfo struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	TokenType    string    `json:"token_type"`
	Scopes       []string  `json:"scopes,omitempty"`
}

// IsExpired checks if the access token has expired.
func (t *TokenInfo) IsExpired() bool {
	// Add 5-minute buffer to avoid edge cases
	return time.Now().Add(5 * time.Minute).After(t.ExpiresAt)
}

// TokenStore defines the interface for secure token storage operations.
type TokenStore interface {
	StoreTokens(providerID string, tokens *TokenInfo) error
	GetTokens(providerID string) (*TokenInfo, error)
	DeleteTokens(providerID string) error
	ListProviders() ([]string, error)
}

// FileTokenStore implements secure file-based token storage using Crush's data directory.
type FileTokenStore struct {
	authFilePath string
}

// authTokens represents the structure of the auth.json file.
type authTokens struct {
	Providers map[string]*TokenInfo `json:"providers"`
}

// NewFileTokenStore creates a new file-based token store using Crush's standard data directory.
func NewFileTokenStore() *FileTokenStore {
	dataDir := config.GlobalConfigData()
	authPath := filepath.Join(filepath.Dir(dataDir), "auth.json")
	
	return &FileTokenStore{
		authFilePath: authPath,
	}
}

// StoreTokens securely stores OAuth tokens for a provider.
func (f *FileTokenStore) StoreTokens(providerID string, tokens *TokenInfo) error {
	// Ensure the directory exists
	if err := os.MkdirAll(filepath.Dir(f.authFilePath), 0o755); err != nil {
		return fmt.Errorf("failed to create auth directory: %w", err)
	}

	// Load existing tokens
	existing, err := f.loadTokens()
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to load existing tokens: %w", err)
	}
	if existing == nil {
		existing = &authTokens{
			Providers: make(map[string]*TokenInfo),
		}
	}

	// Update tokens for the provider
	existing.Providers[providerID] = tokens

	// Marshal to JSON
	data, err := json.MarshalIndent(existing, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal token data: %w", err)
	}

	// Write with secure permissions (readable only by owner)
	if err := os.WriteFile(f.authFilePath, data, 0o600); err != nil {
		return fmt.Errorf("failed to write auth tokens file: %w", err)
	}

	return nil
}

// GetTokens retrieves stored OAuth tokens for a provider.
func (f *FileTokenStore) GetTokens(providerID string) (*TokenInfo, error) {
	tokens, err := f.loadTokens()
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("no tokens found for provider %s", providerID)
		}
		return nil, fmt.Errorf("failed to load tokens: %w", err)
	}

	if tokens.Providers == nil {
		return nil, fmt.Errorf("no tokens found for provider %s", providerID)
	}

	token, exists := tokens.Providers[providerID]
	if !exists {
		return nil, fmt.Errorf("no tokens found for provider %s", providerID)
	}

	return token, nil
}

// DeleteTokens removes stored OAuth tokens for a provider.
func (f *FileTokenStore) DeleteTokens(providerID string) error {
	tokens, err := f.loadTokens()
	if err != nil {
		if os.IsNotExist(err) {
			return nil // Already deleted
		}
		return fmt.Errorf("failed to load tokens: %w", err)
	}

	if tokens.Providers == nil {
		return nil // Already deleted
	}

	delete(tokens.Providers, providerID)

	// If no providers left, remove the file entirely
	if len(tokens.Providers) == 0 {
		return os.Remove(f.authFilePath)
	}

	// Marshal and write back
	data, err := json.MarshalIndent(tokens, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal token data: %w", err)
	}

	if err := os.WriteFile(f.authFilePath, data, 0o600); err != nil {
		return fmt.Errorf("failed to write auth tokens file: %w", err)
	}

	return nil
}

// ListProviders returns a list of providers that have stored tokens.
func (f *FileTokenStore) ListProviders() ([]string, error) {
	tokens, err := f.loadTokens()
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("failed to load tokens: %w", err)
	}

	if tokens.Providers == nil {
		return []string{}, nil
	}

	providers := make([]string, 0, len(tokens.Providers))
	for providerID := range tokens.Providers {
		providers = append(providers, providerID)
	}

	return providers, nil
}

// loadTokens loads the auth tokens from disk.
func (f *FileTokenStore) loadTokens() (*authTokens, error) {
	data, err := os.ReadFile(f.authFilePath)
	if err != nil {
		return nil, err
	}

	var tokens authTokens
	if err := json.Unmarshal(data, &tokens); err != nil {
		return nil, fmt.Errorf("failed to parse auth tokens file: %w", err)
	}

	return &tokens, nil
}