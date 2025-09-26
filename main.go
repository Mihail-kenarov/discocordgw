package main

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func main() {
	router := gin.Default()
	router.GET("/", getHelloWorld)

	router.Run("localhost:8080")
}

// getHelloWorld responds with "Hello World".
func getHelloWorld(c *gin.Context) {
	c.IndentedJSON(http.StatusOK, "Hello World")
}
