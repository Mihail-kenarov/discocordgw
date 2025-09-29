package main

import (
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()

	// Local gateway root
	router.GET("/", getHelloWorld)

	// User service base URL (change to container/service name in Docker network)
	userServiceURL := getenv("discocord_us", "http://discocord_gw:8081")
	userProxy := reverseProxy(userServiceURL)

	// Forward /user and anything under /user/* to the user service
	router.Any("/user", userProxy)
	router.Any("/user/*any", userProxy)

	// (Products handlers left as-is; still local stubs)
	productGroup := router.Group("/products")
	{
		productGroup.GET("/", getProducts)
		productGroup.POST("/", createProduct)
	}

	router.Run(":8080")
}

// --- Handlers still local for now ---
func getHelloWorld(c *gin.Context) { c.JSON(http.StatusOK, "Hello World, from gateway!") }
func getProducts(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"products": []string{"Product A", "Product B"}})
}
func createProduct(c *gin.Context) { c.JSON(http.StatusCreated, gin.H{"message": "Product created!"}) }

// --- Proxy helper ---
func reverseProxy(target string) gin.HandlerFunc {
	u, err := url.Parse(target)
	if err != nil {
		panic(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(u)

	// Custom director: keep original path (/user or /user/...)
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = u.Scheme
		req.URL.Host = u.Host
		// Leave req.URL.Path as received
		req.Host = u.Host
		// Forwarding headers
		if ip, _, e := net.SplitHostPort(req.RemoteAddr); e == nil {
			req.Header.Add("X-Forwarded-For", ip)
		}
		req.Header.Set("X-Forwarded-Host", req.Host)
		req.Header.Set("X-Forwarded-Proto", "http")
	}

	proxy.ErrorHandler = func(rw http.ResponseWriter, r *http.Request, e error) {
		http.Error(rw, "upstream error: "+e.Error(), http.StatusBadGateway)
	}

	return func(c *gin.Context) {
		proxy.ServeHTTP(c.Writer, c.Request)
	}
}

func getenv(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
