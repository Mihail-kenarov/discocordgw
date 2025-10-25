package main

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"

	"github.com/gin-gonic/gin"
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
	router := gin.Default()
	router.RedirectTrailingSlash = false

	// Forward all /users requests to the user service
	router.Any("/users", reverseProxy("http://discocord_us:8081"))
	router.Any("/users/:id", reverseProxy("http://discocord_us:8081"))

	// Future services (guilds, etc.) - to be implemented
	router.Static("/guild-assets", "./assets")
	router.Any("/guild-assets/*filepath", reverseProxy("http://discocord_gs:8082"))
	router.Any("/guilds", reverseProxy("http://discocord_gs:8082"))
	router.Any("/guilds/*proxyPath", reverseProxy("http://discocord_gs:8082"))

	// Health check
	router.GET("/", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "API Gateway is running"})
	})

	router.Run(":8080") // Gateway on port 8080
}
