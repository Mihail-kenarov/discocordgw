package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"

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

	userServiceURL := getEnv("USER_SERVICE_URL", "http://discocord_us:8081")
	guildServiceURL := getEnv("GUILD_SERVICE_URL", "http://discocord_gs:8082")
	chatServiceURL := getEnv("CHAT_SERVICE_URL", "http://discocord_cs:8083")

	router := gin.Default()
	router.RedirectTrailingSlash = false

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
