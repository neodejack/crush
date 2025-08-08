package cmd

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/auth"
	"github.com/charmbracelet/crush/internal/config"
	"github.com/spf13/cobra"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage AI provider authentication",
	Long:  `Login, logout, and manage authentication for AI providers using OAuth or API keys.`,
}

var loginCmd = &cobra.Command{
	Use:   "login [provider]",
	Short: "Login to an AI provider",
	Long: `Authenticate with an AI provider using OAuth (recommended) or API key.
Supports interactive provider selection and multiple authentication methods.`,
	Example: `
# Interactive provider selection
crush auth login

# Login to Anthropic directly  
crush auth login anthropic

# Login with specific method
crush auth login anthropic --method oauth`,
	Args: cobra.MaximumNArgs(1),
	RunE: runLogin,
}

var logoutCmd = &cobra.Command{
	Use:   "logout [provider]",
	Short: "Logout from an AI provider",
	Long:  `Remove stored authentication credentials for an AI provider.`,
	Example: `
# Interactive logout
crush auth logout

# Logout from specific provider
crush auth logout anthropic`,
	Args: cobra.MaximumNArgs(1),
	RunE: runLogout,
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show authentication status",
	Long:  `Display the current authentication status for all configured providers.`,
	RunE:  runStatus,
}

func init() {
	loginCmd.Flags().StringP("method", "m", "", "Authentication method (oauth, api-key)")
	loginCmd.Flags().Bool("no-browser", false, "Don't open browser automatically for OAuth")

	authCmd.AddCommand(loginCmd)
	authCmd.AddCommand(logoutCmd)
	authCmd.AddCommand(statusCmd)
	rootCmd.AddCommand(authCmd)
}

func runLogin(cmd *cobra.Command, args []string) error {
	cwd, err := ResolveCwd(cmd)
	if err != nil {
		return err
	}

	cfg, err := config.Init(cwd, false)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	var providerID string
	if len(args) > 0 {
		providerID = args[0]
	} else {
		// Interactive provider selection
		providerID, err = selectProvider(cfg)
		if err != nil {
			return err
		}
	}

	// For now, focus on Anthropic OAuth implementation
	if providerID != "anthropic" {
		return fmt.Errorf("OAuth authentication is currently only supported for Anthropic. Use API key configuration for other providers.")
	}

	method, _ := cmd.Flags().GetString("method")
	if method == "" {
		method, err = selectAuthMethod()
		if err != nil {
			return err
		}
	}

	switch method {
	case "oauth":
		return loginOAuth(cfg, providerID, cmd)
	case "api-key":
		return loginAPIKey(cfg, providerID)
	default:
		return fmt.Errorf("unsupported authentication method: %s", method)
	}
}

func runLogout(cmd *cobra.Command, args []string) error {
	oauthClient := auth.NewClaudeOAuthClient()
	
	var providerID string
	if len(args) > 0 {
		providerID = args[0]
	} else {
		// Interactive provider selection from authenticated providers
		providers, err := oauthClient.ListAuthenticatedProviders()
		if err != nil {
			return fmt.Errorf("failed to list authenticated providers: %w", err)
		}
		
		if len(providers) == 0 {
			fmt.Println("No authenticated providers found.")
			return nil
		}

		if len(providers) == 1 {
			providerID = providers[0]
		} else {
			fmt.Println("Select provider to logout from:")
			for i, provider := range providers {
				fmt.Printf("%d. %s\n", i+1, provider)
			}
			
			scanner := bufio.NewScanner(os.Stdin)
			fmt.Print("Enter selection (1-" + fmt.Sprintf("%d", len(providers)) + "): ")
			if !scanner.Scan() {
				return fmt.Errorf("failed to read input")
			}
			
			var selection int
			if _, err := fmt.Sscanf(scanner.Text(), "%d", &selection); err != nil || selection < 1 || selection > len(providers) {
				return fmt.Errorf("invalid selection")
			}
			
			providerID = providers[selection-1]
		}
	}

	err := oauthClient.DeleteTokens(providerID)
	if err != nil {
		return fmt.Errorf("failed to logout from %s: %w", providerID, err)
	}

	fmt.Printf("Successfully logged out from %s\n", providerID)
	return nil
}

func runStatus(cmd *cobra.Command, args []string) error {
	oauthClient := auth.NewClaudeOAuthClient()
	
	providers, err := oauthClient.ListAuthenticatedProviders()
	if err != nil {
		return fmt.Errorf("failed to list authenticated providers: %w", err)
	}
	
	if len(providers) == 0 {
		fmt.Println("No OAuth-authenticated providers found.")
		return nil
	}

	fmt.Println("OAuth Authentication Status:")
	fmt.Println("============================")
	
	for _, providerID := range providers {
		tokenInfo, err := oauthClient.GetTokenInfo(providerID)
		if err != nil {
			fmt.Printf("❌ %s: Error retrieving token info - %s\n", providerID, err.Error())
			continue
		}

		status := "✅ Valid"
		if tokenInfo.IsExpired() {
			status = "⚠️  Expired (will auto-refresh)"
		}

		fmt.Printf("🔐 %s: %s\n", providerID, status)
		fmt.Printf("   Token Type: %s\n", tokenInfo.TokenType)
		fmt.Printf("   Expires At: %s\n", tokenInfo.ExpiresAt.Format(time.RFC3339))
		if len(tokenInfo.Scopes) > 0 {
			fmt.Printf("   Scopes: %s\n", strings.Join(tokenInfo.Scopes, ", "))
		}
		
		// Test connection
		if err := oauthClient.TestConnection(providerID); err != nil {
			fmt.Printf("   Connection: ❌ Failed - %s\n", err.Error())
		} else {
			fmt.Printf("   Connection: ✅ Working\n")
		}
		fmt.Println()
	}

	return nil
}

func selectProvider(cfg *config.Config) (string, error) {
	// For now, only support Anthropic
	fmt.Println("Available providers:")
	fmt.Println("1. anthropic (Claude Pro OAuth)")
	
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("Select provider (1): ")
	if !scanner.Scan() {
		return "", fmt.Errorf("failed to read input")
	}
	
	input := strings.TrimSpace(scanner.Text())
	if input == "" || input == "1" {
		return "anthropic", nil
	}
	
	return "", fmt.Errorf("invalid selection")
}

func selectAuthMethod() (string, error) {
	fmt.Println("Select authentication method:")
	fmt.Println("1. OAuth (Recommended - use your Claude Pro subscription)")
	fmt.Println("2. API Key (Manual API key entry)")
	
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("Enter selection (1-2): ")
	if !scanner.Scan() {
		return "", fmt.Errorf("failed to read input")
	}
	
	switch strings.TrimSpace(scanner.Text()) {
	case "1", "":
		return "oauth", nil
	case "2":
		return "api-key", nil
	default:
		return "", fmt.Errorf("invalid selection")
	}
}

func loginOAuth(cfg *config.Config, providerID string, cmd *cobra.Command) error {
	oauthClient := auth.NewClaudeOAuthClient()
	
	fmt.Printf("🔐 Starting OAuth authentication for %s...\n", providerID)
	
	// Generate authorization URL
	authURL, verifier, state, err := oauthClient.AuthorizeURL()
	if err != nil {
		return fmt.Errorf("failed to generate authorization URL: %w", err)
	}
	
	// For CLI applications, we don't need to validate state since there's no callback
	// The state is included in the URL for Claude's OAuth server requirements
	_ = state

	// Open browser unless disabled
	noBrowser, _ := cmd.Flags().GetBool("no-browser")
	if !noBrowser {
		fmt.Println("🌐 Opening browser for authentication...")
		if err := openBrowser(authURL); err != nil {
			fmt.Printf("⚠️  Failed to open browser automatically: %s\n", err.Error())
			fmt.Println("Please open the URL manually.")
		}
	}

	fmt.Println("\n📋 Please complete the following steps:")
	fmt.Println("1. Open this URL in your browser:")
	fmt.Printf("   %s\n", authURL)
	fmt.Println("2. Authorize the application")
	fmt.Println("3. Copy the authorization code from the callback page")
	fmt.Println("   (Look for the code displayed on the page after authorization)")
	
	// Get authorization code from user
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Print("\n🔑 Enter the authorization code: ")
	if !scanner.Scan() {
		return fmt.Errorf("failed to read authorization code")
	}
	
	authCode := strings.TrimSpace(scanner.Text())
	if authCode == "" {
		return fmt.Errorf("authorization code cannot be empty")
	}

	fmt.Println("🔄 Exchanging authorization code for tokens...")
	
	// Exchange code for tokens
	tokens, err := oauthClient.ExchangeCode(authCode, verifier)
	if err != nil {
		return fmt.Errorf("failed to exchange authorization code: %w", err)
	}

	// Store tokens
	if err := oauthClient.StoreTokens(providerID, tokens); err != nil {
		return fmt.Errorf("failed to store tokens: %w", err)
	}

	// Test connection
	fmt.Println("🧪 Testing connection...")
	if err := oauthClient.TestConnection(providerID); err != nil {
		fmt.Printf("⚠️  Warning: Token stored but connection test failed: %s\n", err.Error())
		fmt.Println("You may need to check your Claude Pro subscription status.")
	} else {
		fmt.Println("✅ Connection test successful!")
	}

	// Auto-configure provider
	if err := autoConfigureProvider(cfg, providerID, tokens); err != nil {
		fmt.Printf("⚠️  Warning: Failed to auto-configure provider: %s\n", err.Error())
		fmt.Println("You may need to configure the provider manually.")
	} else {
		fmt.Println("🎉 Provider automatically configured!")
	}

	fmt.Printf("✨ Successfully authenticated with %s using OAuth!\n", providerID)
	return nil
}

func loginAPIKey(cfg *config.Config, providerID string) error {
	scanner := bufio.NewScanner(os.Stdin)
	fmt.Printf("Enter API key for %s: ", providerID)
	if !scanner.Scan() {
		return fmt.Errorf("failed to read API key")
	}
	
	apiKey := strings.TrimSpace(scanner.Text())
	if apiKey == "" {
		return fmt.Errorf("API key cannot be empty")
	}

	// Store API key in configuration
	err := cfg.SetProviderAPIKey(providerID, apiKey)
	if err != nil {
		return fmt.Errorf("failed to store API key: %w", err)
	}

	fmt.Printf("✅ Successfully stored API key for %s\n", providerID)
	return nil
}

func autoConfigureProvider(cfg *config.Config, providerID string, tokens *auth.TokenInfo) error {
	// Check if provider already exists
	if _, exists := cfg.Providers.Get(providerID); exists {
		// Update existing provider to use OAuth authentication
		// The OAuth headers will be automatically added by the provider system
		return cfg.SetConfigField("providers."+providerID+".auth_method", "oauth")
	}

	// If provider doesn't exist, it will be auto-created by the existing provider loading system
	// when it detects the auth_method is set to oauth. We just need to set the auth method.
	return cfg.SetConfigField("providers."+providerID+".auth_method", "oauth")
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "linux":
		// Try common Linux browser launchers
		for _, launcher := range []string{"xdg-open", "sensible-browser", "firefox", "google-chrome", "chromium"} {
			if _, err := exec.LookPath(launcher); err == nil {
				cmd = exec.Command(launcher, url)
				break
			}
		}
		if cmd == nil {
			return fmt.Errorf("no suitable browser launcher found")
		}
	default:
		return fmt.Errorf("unsupported operating system: %s", runtime.GOOS)
	}
	
	return cmd.Start()
}