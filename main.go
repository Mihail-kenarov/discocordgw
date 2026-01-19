// main.go
package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	clerk "github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	ginprometheus "github.com/zsais/go-gin-prometheus"
)

// changes to test git, last time there were problems
// reverseProxy creates a handler that proxies requests to a target service
func reverseProxy(target string) gin.HandlerFunc {
	return func(c *gin.Context) {
		remote, err := url.Parse(target)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "invalid backend URL"})
			return
		}

		proxy := httputil.NewSingleHostReverseProxy(remote)

		fmt.Printf("Proxying %s request to %s\n", c.Request.Method, remote)

		c.Request.URL.Host = remote.Host
		c.Request.URL.Scheme = remote.Scheme
		c.Request.Host = remote.Host

		proxy.ServeHTTP(c.Writer, c.Request)
	}
}

// ClerkAuthMiddleware verifies Clerk session tokens from Authorization headers
func ClerkAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		fmt.Println("[Auth] Incoming request:", path)

		if path == "/" || strings.HasPrefix(path, "/nginx/healthz") || path == "/metrics" {
			c.Next()
			return
		}

		authHeader := c.GetHeader("Authorization")
		var token string
		if authHeader != "" && strings.HasPrefix(authHeader, "Bearer ") {
			token = strings.TrimPrefix(authHeader, "Bearer ")
		}

		if token == "" {
			fmt.Println("[Auth] Missing or invalid Authorization header or token query param")
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Missing or invalid Authorization header"})
			return
		}

		claims, err := jwt.Verify(c.Request.Context(), &jwt.VerifyParams{
			Token:  token,
			Leeway: 10 * time.Second,
		})
		if err != nil {
			fmt.Println("[Auth] Token verification failed:", err)
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token: " + err.Error()})
			return
		}

		fmt.Println("[Auth] Token verified for user:", claims.Subject)
		c.Request.Header.Set("X-User-ID", claims.Subject)
		c.Next()
	}
}

func main() {
	if err := godotenv.Load(); err != nil {
		fmt.Printf("warning: could not load .env file: %v\n", err)
	}

	clerk.SetKey(os.Getenv("CLERK_SECRET_KEY"))

	userServiceURL := getEnv("USER_SERVICE_URL", "http://discocord_user_service:8081")
	guildServiceURL := getEnv("GUILD_SERVICE_URL", "http://discocord_gs:8082")
	chatServiceURL := getEnv("CHAT_SERVICE_URL", "http://discocord_cs:8083")

	router := gin.Default()
	p := ginprometheus.NewPrometheus("gin")
	p.Use(router)
	router.RedirectTrailingSlash = false

	// Public assets (icons, etc.) from guild service
	router.GET("/guild-assets/*proxyPath", reverseProxy(guildServiceURL))
	router.HEAD("/guild-assets/*proxyPath", reverseProxy(guildServiceURL))
	// Attachments need to be publicly readable so images load without auth headers
	router.GET("/attachments/*proxyPath", reverseProxy(chatServiceURL))
	router.HEAD("/attachments/*proxyPath", reverseProxy(chatServiceURL))
	router.Any("/users", reverseProxy(userServiceURL))
	router.Any("/users/*proxyPath", reverseProxy(userServiceURL))

	// Health check
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "API Gateway is running"})
	})

	// Authenticated routes
	auth := router.Group("/")
	auth.Use(ClerkAuthMiddleware())

	// User service (authenticated so we can inject the subject)
	auth.Any("/guilds", reverseProxy(guildServiceURL))
	auth.Any("/guilds/*proxyPath", reverseProxy(guildServiceURL))
	auth.Any("/my/guilds", reverseProxy(guildServiceURL))
	auth.Any("/my/guilds/*proxyPath", reverseProxy(guildServiceURL))
	auth.Any("/channels", reverseProxy(chatServiceURL))
	auth.Any("/channels/:id", reverseProxy(chatServiceURL))
	auth.Any("/channels/:id/messages", reverseProxy(chatServiceURL))
	auth.Any("/channels/:id/messages/*proxyPath", reverseProxy(chatServiceURL))

	// Voice channel signaling (WebRTC)
	auth.GET("/voice/signal", handleVoiceSignaling)
	auth.GET("/voice/ice-servers", getIceServers)
	auth.GET("/voice/channels/:channelId/participants", getVoiceParticipants)

	router.Run(":8080")
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
