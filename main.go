package main

import (
	"math/rand"
	"net/http"
	"net/url"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// 1. The Database Table Schema Model
type URLMapping struct {
	gorm.Model
	ShortCode string `gorm:"uniqueIndex;not null"`
	LongURL   string `gorm:"not null"`
}

// 2. I expect incoming JSON to contain a required field called long_url, and store it inside LongURL variable
type URLRequest struct {
	LongURL string `json:"long_url" binding:"required"`
}

// Global database connection pool pointer
var DB *gorm.DB

// 3. Database Initialization Function
func initDatabase() {
	var err error

	DB, err = gorm.Open(sqlite.Open("urls.db"), &gorm.Config{})
	if err != nil {
		panic("Failed to connect to the database! System shutting down.")
	}

	err = DB.AutoMigrate(&URLMapping{})
	if err != nil {
		panic("Failed to run database migrations!")
	}
}

// 4. DATABASE VALIDATION HELPER
func checkCodeExists(code string) bool {
	var count int64
	// Searches the table and counts how many records match this short code
	DB.Model(&URLMapping{}).Where("short_code = ?", code).Count(&count)
	return count > 0
}

// 5. RANDOM STRING GENERATOR
func generateShortCode(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	rand.Seed(time.Now().UnixNano())

	result := make([]byte, length)
	for i := range result {
		result[i] = charset[rand.Intn(len(charset))]
	}
	return string(result)
}

// 6. HTTP HANDLER: SHORTEN URL (POST)
func shortenURL(c *gin.Context) {
	var req URLRequest

	// Validate JSON body input
	if err := c.BindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "long_url field is required and JSON must be valid"})
		return
	}

	// Validate HTTP/HTTPS format
	parsedURL, err := url.ParseRequestURI(req.LongURL)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Please provide a valid HTTP/HTTPS URL"})
		return
	}

	// Generate a unique code and verify it using our database helper
	var shortCode string
	for {
		shortCode = generateShortCode(6)
		if !checkCodeExists(shortCode) { // If count is 0, code is available!
			break
		}
	}

	// Create a structural instance mapping out our values
	newRecord := URLMapping {
		ShortCode: shortCode,
		LongURL:   req.LongURL,
	}

	// GORM Magic: This physically inserts a new row into the urls.db file!
	if err := DB.Create(&newRecord).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save link to database"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":   "Short URL created and saved permanently!",
		"short_url": "http://localhost:8080/" + shortCode,
	})
}

// 7. HTTP HANDLER: REDIRECT TO LONG URL (GET)
func redirectURL(c *gin.Context) {
	// Extract the short_code parameter from the request path (e.g., /abc123 -> abc123)
	shortCode := c.Param("short_code")

	// Create an empty instance of our database struct model to hold the result
	var record URLMapping

	// GORM Magic: Search for the first row where short_code matches our variable
	// SQL Equivalent: SELECT * FROM url_mappings WHERE short_code = 'abc123' AND deleted_at IS NULL LIMIT 1;
	if err := DB.Where("short_code = ?", shortCode).First(&record).Error; err != nil {
		
		// If GORM can't find a matching row, it returns a specific "Record Not Found" error
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Short URL not found in our database"})
			return
		}

		// Handle any other unexpected database issues (e.g., corrupted file)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error occurred"})
		return
	}

	// If found, issue a permanent 301 Redirect to the original LongURL
	c.Redirect(http.StatusMovedPermanently, record.LongURL)
}

func main() {
	initDatabase()

	r := gin.Default()

	r.GET("/ping", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"message": "Project 3 engine and SQLite are ready!"})
	})

	// Register our new POST route
	r.POST("/shorten", shortenURL)

	// Add this line to handle incoming short URL lookups and browser redirects
	r.GET("/:short_code", redirectURL)

	r.Run(":8080")
}
