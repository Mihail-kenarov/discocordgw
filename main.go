package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"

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
	authConfig := clerkConfig{
		secretKey: clerkSecret,
		apiURL:    strings.TrimSuffix(clerkAPIURL, "/"),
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
	secretKey string
	apiURL    string
}

// authMiddleware validates a Bearer token using Clerk and injects the user ID.
func authMiddleware(cfg clerkConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		if isPublicPath(c.FullPath(), c.Request.URL.Path) {
			c.Next()
			return
		}

		userID, err := validateWithClerk(c.GetHeader("Authorization"), cfg)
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

func validateWithClerk(header string, cfg clerkConfig) (string, error) {
	tokenString, err := extractBearerToken(header)
	if err != nil {
		return "", err
	}

	userID, err := verifyWithClerkAPI(tokenString, cfg)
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

// verifyWithClerkAPI delegates token verification to Clerk's backend API (Option 2).
// It expects CLERK_SECRET_KEY and optionally CLERK_API_URL (default https://api.clerk.com).
func verifyWithClerkAPI(token string, cfg clerkConfig) (string, error) {
	if cfg.secretKey == "" {
		return "", errors.New("clerk secret key not configured")
	}

	payload, err := json.Marshal(map[string]string{"token": token})
	if err != nil {
		return "", fmt.Errorf("clerk verify marshal failed: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1/sessions/verify", cfg.apiURL)
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("clerk verify request build failed: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+cfg.secretKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("clerk verify failed: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("clerk verify failed: status %d", resp.StatusCode)
	}

	var parsed clerkVerifyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("clerk verify parse failed: %w", err)
	}

	userID := strings.TrimSpace(parsed.Claims.Sub)
	if userID == "" {
		userID = strings.TrimSpace(parsed.UserID)
	}
	if userID == "" {
		userID = strings.TrimSpace(parsed.Session.UserID)
	}
	if userID == "" {
		return "", errors.New("clerk verify missing user id")
	}

	return userID, nil
}

type clerkVerifyResponse struct {
	Claims struct {
		Sub string `json:"sub"`
	} `json:"claims"`
	UserID  string `json:"user_id"`
	Session struct {
		UserID string `json:"user_id"`
	} `json:"session"`
}
