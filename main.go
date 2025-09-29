package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()
	router.GET("/", getHelloWorld)
	router.Run("0.0.0.0:8080") // listen on all interfaces
}

// getHelloWorld responds with "Hello World".
func getHelloWorld(c *gin.Context) {
	c.IndentedJSON(http.StatusOK, "Hello World, from gateway!")
}
