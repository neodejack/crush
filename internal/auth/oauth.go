package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// Claude OAuth endpoints and configuration
	clientID             = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
	authorizationURL     = "https://claude.ai/oauth/authorize"
	tokenURL             = "https://console.anthropic.com/v1/oauth/token"
	defaultScopes        = "org:create_api_key user:profile user:inference"
	anthropicBetaHeader  = "oauth-2025-04-20"
)

// ClaudeOAuthClient handles OAuth2 authentication flow for Claude Pro subscriptions.
type ClaudeOAuthClient struct {
	httpClient *http.Client
	store      TokenStore
}

// tokenResponse represents the OAuth2 token response from Anthropic.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Scope        string `json:"scope,omitempty"`
}

// NewClaudeOAuthClient creates a new Claude OAuth2 client.
func NewClaudeOAuthClient() *ClaudeOAuthClient {
	return &ClaudeOAuthClient{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		store: NewFileTokenStore(),
	}
}

// AuthorizeURL generates the OAuth2 authorization URL with PKCE challenge and state parameter.
// Returns the authorization URL, PKCE verifier, and state that must be stored for later use.
func (c *ClaudeOAuthClient) AuthorizeURL() (authURL string, verifier string, state string, err error) {
	// Generate PKCE challenge
	pkce, err := GeneratePKCE()
	if err != nil {
		return "", "", "", fmt.Errorf("failed to generate PKCE challenge: %w", err)
	}

	// Generate state parameter for CSRF protection
	state, err = GenerateState()
	if err != nil {
		return "", "", "", fmt.Errorf("failed to generate OAuth state: %w", err)
	}

	// Build authorization URL
	params := url.Values{
		"client_id":             {clientID},
		"response_type":         {"code"},
		"scope":                 {defaultScopes},
		"state":                 {state},
		"code_challenge":        {pkce.Challenge},
		"code_challenge_method": {pkce.Method},
		"redirect_uri":          {"https://console.anthropic.com/oauth/code/callback"}, // Official callback URL
	}

	authURL = authorizationURL + "?" + params.Encode()
	return authURL, pkce.Verifier, state, nil
}

// ExchangeCode exchanges an authorization code for access and refresh tokens.
func (c *ClaudeOAuthClient) ExchangeCode(code, verifier string) (*TokenInfo, error) {
	// Handle code format like OpenCode does - split by # to separate code and state
	splits := strings.Split(code, "#")
	actualCode := splits[0]
	var state string
	if len(splits) > 1 {
		state = splits[1]
	}

	// Prepare JSON request body like OpenCode
	requestBody := map[string]string{
		"code":          actualCode,
		"state":         state,
		"grant_type":    "authorization_code",
		"client_id":     clientID,
		"redirect_uri":  "https://console.anthropic.com/oauth/code/callback",
		"code_verifier": verifier,
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	req, err := http.NewRequest("POST", tokenURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create token exchange request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	// Note: OpenCode doesn't set the anthropic-beta header for token exchange

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token exchange request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token exchange failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var tokenResp tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
	}

	// Calculate expiration time
	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	// Parse scopes
	var scopes []string
	if tokenResp.Scope != "" {
		scopes = strings.Fields(tokenResp.Scope)
	}

	return &TokenInfo{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		ExpiresAt:    expiresAt,
		TokenType:    tokenResp.TokenType,
		Scopes:       scopes,
	}, nil
}

// RefreshToken uses a refresh token to obtain new access and refresh tokens.
func (c *ClaudeOAuthClient) RefreshToken(refreshToken string) (*TokenInfo, error) {
	// Prepare JSON request body like OpenCode
	requestBody := map[string]string{
		"grant_type":    "refresh_token",
		"refresh_token": refreshToken,
		"client_id":     clientID,
	}

	jsonData, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal refresh request body: %w", err)
	}

	req, err := http.NewRequest("POST", tokenURL, bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("failed to create refresh token request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	// Note: OpenCode doesn't set the anthropic-beta header for token refresh

	// Execute request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("refresh token request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("token refresh failed with status %d: %s", resp.StatusCode, string(body))
	}

	// Parse response
	var tokenResp tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse refresh response: %w", err)
	}

	// Calculate expiration time
	expiresAt := time.Now().Add(time.Duration(tokenResp.ExpiresIn) * time.Second)

	// Parse scopes
	var scopes []string
	if tokenResp.Scope != "" {
		scopes = strings.Fields(tokenResp.Scope)
	}

	return &TokenInfo{
		AccessToken:  tokenResp.AccessToken,
		RefreshToken: tokenResp.RefreshToken,
		ExpiresAt:    expiresAt,
		TokenType:    tokenResp.TokenType,
		Scopes:       scopes,
	}, nil
}

// GetValidAccessToken returns a valid access token, refreshing if necessary.
// This method handles automatic token refresh and storage updates.
func (c *ClaudeOAuthClient) GetValidAccessToken(providerID string) (string, error) {
	// Retrieve stored tokens
	tokens, err := c.store.GetTokens(providerID)
	if err != nil {
		return "", fmt.Errorf("failed to get stored tokens: %w", err)
	}

	// If token is not expired, return it
	if !tokens.IsExpired() {
		return tokens.AccessToken, nil
	}

	// Token is expired, refresh it
	if tokens.RefreshToken == "" {
		return "", fmt.Errorf("access token expired and no refresh token available")
	}

	refreshedTokens, err := c.RefreshToken(tokens.RefreshToken)
	if err != nil {
		return "", fmt.Errorf("failed to refresh token: %w", err)
	}

	// Store the new tokens
	if err := c.store.StoreTokens(providerID, refreshedTokens); err != nil {
		return "", fmt.Errorf("failed to store refreshed tokens: %w", err)
	}

	return refreshedTokens.AccessToken, nil
}

// StoreTokens stores OAuth tokens for a provider.
func (c *ClaudeOAuthClient) StoreTokens(providerID string, tokens *TokenInfo) error {
	return c.store.StoreTokens(providerID, tokens)
}

// DeleteTokens removes stored tokens for a provider (logout).
func (c *ClaudeOAuthClient) DeleteTokens(providerID string) error {
	return c.store.DeleteTokens(providerID)
}

// ListAuthenticatedProviders returns a list of providers with stored OAuth tokens.
func (c *ClaudeOAuthClient) ListAuthenticatedProviders() ([]string, error) {
	return c.store.ListProviders()
}

// GetTokenInfo retrieves token information for a provider, including expiration status.
func (c *ClaudeOAuthClient) GetTokenInfo(providerID string) (*TokenInfo, error) {
	return c.store.GetTokens(providerID)
}

// TestConnection verifies that the stored tokens work by making a test API call.
func (c *ClaudeOAuthClient) TestConnection(providerID string) error {
	accessToken, err := c.GetValidAccessToken(providerID)
	if err != nil {
		return fmt.Errorf("failed to get valid access token: %w", err)
	}

	// Make a simple API call to verify the token works
	req, err := http.NewRequest("GET", "https://api.anthropic.com/v1/models", nil)
	if err != nil {
		return fmt.Errorf("failed to create test request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("anthropic-beta", anthropicBetaHeader)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("test connection request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("authentication failed: token may be invalid")
	}

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("test connection failed with status %d: %s", resp.StatusCode, string(body))
	}

	return nil
}