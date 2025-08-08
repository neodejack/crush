The Claude Pro login feature is implemented through OAuth2 authentication flow in the AuthAnthropic module. auth.ts:131-184 When you run opencode auth login and select Anthropic, you get three login options, including "Claude Pro/Max" which uses OAuth to authenticate with your existing Claude subscription. auth.ts:132-148

The implementation works as follows:
OAuth Flow Implementation

When you select the "Claude Pro/Max" option, opencode initiates an OAuth2 authorization flow by calling AuthAnthropic.authorize("max") to generate an authorization URL and verifier. auth.ts:154 The system then attempts to open your browser to the authorization URL and prompts you to paste the authorization code. auth.ts:155-169
Token Exchange and Storage

After you provide the authorization code, opencode exchanges it for access and refresh tokens using AuthAnthropic.exchange(code, verifier). auth.ts:172 The credentials are then stored locally using the Auth.set() method with the provider ID "anthropic" and credential type "oauth". auth.ts:173-178
Integration with Provider System

Once authenticated, the stored OAuth credentials are loaded when opencode starts up and integrated with the provider system. cli.mdx:69 The authentication data is stored in ~/.local/share/opencode/auth.json and automatically loaded to enable access to Claude models through your Pro subscription. cli.mdx:63

When you authenticate with Claude Pro/Max, the AuthAnthropic.exchange() function returns three pieces of data:

    access_token - A temporary bearer token
    refresh_token - Used to get new access tokens
    expires_in - Token expiration time anthropic.ts:46-50

How It's Used in opencode

The access token is used in a custom fetch function that adds special OAuth headers to API requests. provider.ts:54-66 Notice how it sets the authorization header to Bearer ${access} and adds the anthropic-beta: oauth-2025-04-20 header, which are specific to Anthropic's OAuth implementation.
