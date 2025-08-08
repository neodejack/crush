# Technical Specifications: Claude Pro OAuth Authentication for Crush

## Executive Summary

This document outlines the technical specification for implementing Claude Pro OAuth authentication in the Crush AI coding agent tool, based on the implementation found in sst/opencode. The implementation will enable users to authenticate using their existing Claude Pro subscription through OAuth2 flow, providing seamless access to Claude models without requiring separate API keys.

## Background Analysis

### OpenCode Implementation Overview

The opencode implementation provides three authentication methods for Anthropic:
1. **Claude Pro/Max OAuth** - Uses OAuth2 to authenticate with existing Claude subscription
2. **Console OAuth to API Key** - OAuth flow that creates a new API key
3. **Manual API Key** - Traditional API key entry

The Claude Pro OAuth implementation specifically:

- Uses OAuth2 PKCE (Proof Key for Code Exchange) flow for security
- Client ID: `9d1c250a-e61b-44d9-88ed-5944d1962f5e`
- Authorization endpoint: `https://claude.ai/oauth/authorize` 
- Token exchange endpoint: `https://console.anthropic.com/v1/oauth/token`
- Scopes: `org:create_api_key user:profile user:inference`
- Stores refresh/access tokens in local auth.json file
- Automatically refreshes expired access tokens
- Uses special `anthropic-beta: oauth-2025-04-20` header for API calls

### Crush Codebase Structure

Crush is a Go-based CLI application with:

- **Configuration system** - `internal/config/` handles provider configuration
- **Provider system** - `internal/llm/provider/` manages AI providers including Anthropic
- **Command system** - `internal/cmd/` handles CLI commands using Cobra
- **TUI interface** - `internal/tui/` provides terminal user interface
- **Database layer** - `internal/db/` for persistent storage

Key integration points:
- Providers configured via `ProviderConfig` struct in config system
- Anthropic client in `internal/llm/provider/anthropic.go` already handles authentication
- CLI commands use Cobra framework
- Config stored in `crush.json` files

## Technical Implementation Plan

### Phase 1: Authentication Core Infrastructure

#### 1.1 OAuth Client Implementation

**Location**: `internal/auth/oauth.go`

Create OAuth2 client specifically for Anthropic Claude Pro authentication:

```go
package auth

type ClaudeOAuthClient struct {
    clientID     string
    authURL      string
    tokenURL     string
    scopes       []string
    store        TokenStore
}

type TokenInfo struct {
    AccessToken  string    `json:"access_token"`
    RefreshToken string    `json:"refresh_token"`
    ExpiresAt    time.Time `json:"expires_at"`
    TokenType    string    `json:"token_type"`
}

func NewClaudeOAuthClient() *ClaudeOAuthClient
func (c *ClaudeOAuthClient) AuthorizeURL() (authURL, verifier string, err error) 
func (c *ClaudeOAuthClient) ExchangeCode(code, verifier string) (*TokenInfo, error)
func (c *ClaudeOAuthClient) RefreshToken(refreshToken string) (*TokenInfo, error)
func (c *ClaudeOAuthClient) GetValidAccessToken() (string, error)
```

#### 1.2 Token Storage System

**Location**: `internal/auth/storage.go`

Secure token persistence using the existing config system:

```go
type TokenStore interface {
    StoreTokens(providerID string, tokens *TokenInfo) error
    GetTokens(providerID string) (*TokenInfo, error)
    DeleteTokens(providerID string) error
}

type FileTokenStore struct {
    configDir string
}

func NewFileTokenStore(configDir string) *FileTokenStore
```

**Storage location**: Extend existing config system to store auth tokens in `{dataDirectory}/auth.json` (similar to opencode's approach)

#### 1.3 PKCE Implementation

**Location**: `internal/auth/pkce.go`

OAuth2 PKCE (Proof Key for Code Exchange) implementation for secure authentication:

```go
type PKCEChallenge struct {
    Verifier  string
    Challenge string
    Method    string
}

func GeneratePKCE() (*PKCEChallenge, error)
```

### Phase 2: CLI Command Integration

#### 2.1 Auth Command Structure

**Location**: `internal/cmd/auth.go`

New CLI command following Cobra patterns used in crush:

```bash
crush auth login              # Interactive provider selection
crush auth login anthropic    # Direct Anthropic login with method selection
crush auth logout             # Interactive logout
crush auth logout anthropic   # Direct provider logout  
crush auth status             # Show current authentication status
```

**Command structure**:
```go
var authCmd = &cobra.Command{
    Use:   "auth",
    Short: "Manage AI provider authentication",
    Long:  "Login, logout, and manage authentication for AI providers",
}

var loginCmd = &cobra.Command{
    Use:   "login [provider]",
    Short: "Login to an AI provider", 
    Args:  cobra.MaximumNArgs(1),
    RunE:  runLogin,
}
```

#### 2.2 Interactive Auth Flow

Following opencode's UX pattern but adapted for Go:

1. **Provider Selection**: Show configured providers, prioritize Anthropic
2. **Method Selection** (for Anthropic):
   - Claude Pro/Max (OAuth)
   - Create API Key (OAuth + API key creation) 
   - Manual API Key Entry
3. **OAuth Flow**:
   - Generate PKCE challenge
   - Open browser to authorization URL
   - Prompt for authorization code
   - Exchange code for tokens
   - Store tokens securely
4. **Verification**: Test authentication with API call

### Phase 3: Provider System Integration

#### 3.1 Enhanced Anthropic Provider

**Location**: `internal/llm/provider/anthropic.go`

Extend existing `AnthropicClient` to support OAuth authentication:

```go
type AuthType string

const (
    AuthTypeAPIKey AuthType = "api_key" 
    AuthTypeOAuth  AuthType = "oauth"
)

type AnthropicAuthConfig struct {
    Type     AuthType
    APIKey   string     // for API key auth
    OAuthClient *auth.ClaudeOAuthClient // for OAuth auth
}

func (a *anthropicClient) setupAuth() error {
    // Determine auth type and configure client accordingly
    // For OAuth: set Authorization header and anthropic-beta header
    // For API key: set X-Api-Key header
}
```

#### 3.2 Provider Configuration Updates

**Location**: `internal/config/config.go`

Extend `ProviderConfig` to support OAuth authentication method:

```go
type ProviderConfig struct {
    // ... existing fields ...
    
    AuthMethod string `json:"auth_method,omitempty"` // "api_key" or "oauth"
    
    // OAuth-specific fields (stored separately in auth.json)
    // API key field remains for backward compatibility
}
```

#### 3.3 Automatic Token Refresh

Integrate token refresh into the existing retry logic in `anthropicClient`:

```go
func (a *anthropicClient) shouldRetry(attempts int, err error) (bool, int64, error) {
    // ... existing retry logic ...
    
    // Handle 401 errors by attempting token refresh for OAuth
    if apiErr.StatusCode == 401 && a.authConfig.Type == AuthTypeOAuth {
        if err := a.refreshOAuthToken(); err == nil {
            return true, 0, nil // retry with new token
        }
    }
    
    // ... rest of existing logic ...
}
```

### Phase 4: Configuration and Setup Integration

#### 4.1 Provider Auto-Discovery

When OAuth authentication succeeds:

1. **Auto-configure provider**: If anthropic provider not configured, create it automatically
2. **Model discovery**: Populate available models from authenticated provider
3. **Default model setup**: Suggest Claude models as default large/small models

#### 4.2 Configuration Updates

**Location**: `internal/config/init.go`

Enhance the config initialization to handle OAuth-authenticated providers:

```go
func (c *Config) SetupOAuthProvider(providerID string, authInfo *auth.TokenInfo) error {
    // Auto-configure provider with OAuth authentication
    // Set appropriate headers and auth method
    // Test connection and populate models
}
```

#### 4.3 Migration Support

Provide smooth migration path for existing API key users:

```go
func MigrateToOAuth(providerID string) error {
    // Detect existing API key configuration
    // Offer to migrate to OAuth authentication
    // Preserve existing model configuration
}
```

### Phase 5: User Experience Enhancements

#### 4.1 TUI Integration

**Location**: `internal/tui/components/dialogs/models/`

Add OAuth authentication status to model selection dialog:

- Show authentication method (API Key vs OAuth) 
- Display token expiration status
- Quick re-authentication option for expired tokens

#### 4.2 Error Handling and User Guidance

Enhanced error messages and guidance:

```go
type AuthError struct {
    Type    string // "expired_token", "invalid_auth", etc.
    Message string
    Action  string // suggested user action
}

func HandleAuthError(err error) *AuthError {
    // Provide specific guidance for different auth failures
    // Guide users through re-authentication process
}
```

#### 4.3 Status Display

**Location**: `internal/cmd/auth.go`

Authentication status command showing:
- Provider authentication methods
- Token expiration times
- Last successful authentication
- Available models per provider

### Phase 6: Security and Best Practices

#### 6.1 Token Security

- **File permissions**: Store auth.json with 0600 permissions
- **Memory handling**: Clear sensitive data from memory after use
- **Transport security**: Enforce HTTPS for all OAuth calls
- **Token rotation**: Implement automatic refresh token rotation

#### 6.2 Error Recovery

- **Graceful fallback**: Fall back to API key auth if OAuth fails
- **Token cleanup**: Clean up invalid/expired tokens automatically  
- **User notification**: Clear communication about authentication state

### Phase 7: Testing and Validation

#### 7.1 Unit Tests

- OAuth flow implementation
- Token storage and retrieval
- PKCE challenge generation
- Provider configuration updates

#### 7.2 Integration Tests

- End-to-end OAuth authentication flow
- API calls with OAuth tokens
- Token refresh scenarios
- Error handling and recovery

#### 7.3 Mock Testing

Following crush patterns, implement mock OAuth provider for testing:

```go
func TestOAuthFlow(t *testing.T) {
    mockOAuth := NewMockOAuthProvider()
    // Test OAuth flow without actual HTTP calls
}
```

## Implementation Instructions

**Important**: Commit your changes to git frequently as you implement each component. Make logical, focused commits with clear commit messages describing what was implemented.

## Implementation Components

The implementation consists of these key components that should be developed together:

### Core Infrastructure
- Implement OAuth client and PKCE
- Create token storage system
- Basic authentication flow

### CLI Integration
- Add auth commands to CLI
- Interactive authentication flow
- Browser integration

### Provider Integration
- Enhance Anthropic provider with OAuth
- Token refresh implementation
- API call integration

### Configuration Updates
- Auto-configuration features
- Migration support
- TUI enhancements

### Testing and Polish
- Comprehensive testing
- Error handling improvements
- Documentation updates

## Risk Assessment and Mitigation

### Technical Risks

1. **OAuth Flow Complexity**: Mitigation through comprehensive testing and clear error messages
2. **Token Management**: Secure storage implementation and automatic cleanup
3. **Integration Complexity**: Incremental implementation with backward compatibility

### User Experience Risks

1. **Migration Friction**: Smooth migration path and clear documentation
2. **Auth Confusion**: Clear UI indicating authentication status and method
3. **Browser Dependency**: Fallback manual code entry option

## Success Criteria

1. **Functional**: Users can authenticate with Claude Pro subscription
2. **Seamless**: No API key required for Claude Pro users
3. **Secure**: Tokens stored securely with proper refresh handling
4. **Compatible**: Works alongside existing API key authentication
5. **Reliable**: Automatic token refresh and error recovery

## Dependencies and Prerequisites

### External Dependencies
- OAuth2 library for Go (e.g., `golang.org/x/oauth2`)
- HTTP client for API calls (already available)
- Browser opening utility (e.g., `github.com/pkg/browser`)

### Anthropic API Requirements
- OAuth client registration (using existing opencode client ID)
- API endpoint access for token exchange and refresh
- Beta header support for OAuth API calls

### Internal Dependencies
- Existing config system for provider management
- Anthropic provider client for API integration
- CLI command framework (Cobra)
- TUI system for status display

## Conclusion

This implementation will provide Crush users with seamless Claude Pro authentication, eliminating the need for separate API key management while maintaining full compatibility with existing authentication methods. The phased approach ensures stable incremental development with comprehensive testing at each stage.

The design leverages proven patterns from opencode while adapting them appropriately for Go and the Crush architecture. The result will be a robust, secure, and user-friendly authentication system that enhances the overall Crush user experience.