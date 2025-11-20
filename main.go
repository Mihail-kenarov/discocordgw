package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

// reverseProxy creates a handler that proxies requests to a target service
func reverseProxy(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		remote, err := url.Parse(target)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "invalid backend URL"})
			return
		}

		proxy := httputil.NewSingleHostReverseProxy(remote)

		// Log which path and method are being proxied
		fmt.Printf("Proxying %s request to %s\n", c.Request.Method, remote)

		// Update the request before sending it
		c.Request.URL.Host = remote.Host
		c.Request.URL.Scheme = remote.Scheme
		c.Request.Host = remote.Host

		proxy.ServeHTTP(c.Writer, c.Request)
	}
}

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Printf("warning: could not load .env file: %v\n", err)
	}

	clerkSecret := strings.TrimSpace(os.Getenv("CLERK_SECRET_KEY"))
	if clerkSecret == "" {
		log.Fatal("CLERK_SECRET_KEY env var is required for gateway auth")
	}
	clerkAPIURL := strings.TrimSpace(os.Getenv("CLERK_API_URL"))
	if clerkAPIURL == "" {
		clerkAPIURL = "https://api.clerk.com"
	}

	clerkClient, err := newClerkClient(clerkSecret, clerkAPIURL)
	if err != nil {
		log.Fatalf("failed to initialize Clerk client: %v", err)
	}
	authConfig := clerkConfig{
		client: clerkClient,
	}

	userServiceURL := getEnv("USER_SERVICE_URL", "http://discocord_us:8081")
	guildServiceURL := getEnv("GUILD_SERVICE_URL", "http://discocord_gs:8082")
	chatServiceURL := getEnv("CHAT_SERVICE_URL", "http://discocord_cs:8083")

	router := gin.Default()
	router.RedirectTrailingSlash = false
	router.Use(authMiddleware(authConfig))

	// Forward all /users requests to the user service
	router.Any("/users", reverseProxy(userServiceURL))
	router.Any("/users/:id", reverseProxy(userServiceURL))
	router.Any("/users/:id/*proxyPath", reverseProxy(userServiceURL))

	// Chat service routes (channels, messages)
	router.Any("/channels", reverseProxy(chatServiceURL))
	router.Any("/channels/:id", reverseProxy(chatServiceURL))
	router.Any("/channels/:id/messages", reverseProxy(chatServiceURL))
	router.Any("/channels/:id/messages/*proxyPath", reverseProxy(chatServiceURL))
	router.GET("/attachments/*proxyPath", reverseProxy(chatServiceURL))
	router.HEAD("/attachments/*proxyPath", reverseProxy(chatServiceURL))

	// Future services (guilds, etc.) - to be implemented
	router.Any("/guild-assets/*filepath", reverseProxy(guildServiceURL))
	router.Any("/guilds", reverseProxy(guildServiceURL))
	router.Any("/guilds/*proxyPath", reverseProxy(guildServiceURL))
	router.Any("/my/guilds", reverseProxy(guildServiceURL))
	router.Any("/my/guilds/*proxyPath", reverseProxy(guildServiceURL))

	// Health check
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "API Gateway is running"})
	})

	router.Run(":8080") // Gateway on port 8080
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

type clerkConfig struct {
	client clerk.Client
}

func newClerkClient(secretKey, apiURL string) (clerk.Client, error) {
	if strings.TrimSpace(secretKey) == "" {
		return nil, errors.New("clerk secret key not provided")
	}
	opts := &clerk.ClientOptions{
		APIURL: strings.TrimSuffix(apiURL, "/"),
	}
	return clerk.NewClient(secretKey, opts)
}

// authMiddleware validates a Bearer token using Clerk and injects the user ID.
func authMiddleware(cfg clerkConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if isPublicPath(c.FullPath(), c.Request.URL.Path) {
			c.Next()
			return
		}

		userID, err := validateWithClerk(c.Request.Context(), c.GetHeader("Authorization"), cfg)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
			return
		}

		// Pass the authenticated user ID downstream; services should trust this header.
		c.Set("userID", userID)
		c.Request.Header.Set("X-User-ID", userID)
		c.Next()
	}
}

func isPublicPath(fullPath, rawPath string) bool {
	path := fullPath
	if path == "" {
		path = rawPath
	}
	return path == "/"
}

func validateWithClerk(ctx context.Context, header string, cfg clerkConfig) (string, error) {
	tokenString, err := extractBearerToken(header)
	if err != nil {
		return "", err
	}
	userID, err := verifyWithClerkSDK(ctx, tokenString, cfg)
	if err != nil {
		return "", err
	}
	if userID == "" {
		return "", errors.New("token missing subject")
	}
	return userID, nil
}

func extractBearerToken(header string) (string, error) {
	if header == "" {
		return "", errors.New("missing Authorization header")
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", errors.New("invalid Authorization header")
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", errors.New("invalid Authorization header")
	}
	return token, nil
}

// verifyWithClerkSDK delegates token verification to Clerk's Go SDK.
func verifyWithClerkSDK(ctx context.Context, token string, cfg clerkConfig) (string, error) {
	if cfg.client == nil {
		return "", errors.New("clerk client not configured")
	}

	claims, err := cfg.client.VerifyToken(ctx, &clerk.VerifyTokenParams{Token: token})
	if err != nil {
		return "", fmt.Errorf("clerk verify failed: %w", err)
	}
	if claims == nil {
		return "", errors.New("clerk verify returned no claims")
	}

	userID := strings.TrimSpace(claims.Subject)
	if userID == "" && claims.Claims != nil {
		if sub, ok := claims.Claims["sub"].(string); ok {
			userID = strings.TrimSpace(sub)
		}
		if userID == "" {
			if uid, ok := claims.Claims["user_id"].(string); ok {
				userID = strings.TrimSpace(uid)
			}
		}
	}
	return userID, nil
}
