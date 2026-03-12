package handlers

import (
	"net/http"

	"deflearn/middleware"
	"deflearn/models"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// GetUserByID godoc
// GET /api/v1/users/:id
// Fetches a user's public profile. For security, this should only return
// non-sensitive information. The user must be in the same team as the caller.
func (h *Handler) GetUserByID(c *gin.Context) {
	claims := middleware.GetClaims(c)
	if claims.TeamID == "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "You are not part of a team"})
		return
	}

	userID, err := primitive.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid user ID format"})
		return
	}

	ctx, cancel := dbCtx()
	defer cancel()

	var user models.User
	err = h.DB.Collection("users").FindOne(ctx, bson.M{"_id": userID}).Decode(&user)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "User not found"})
		return
	}

	// Security check: ensure the requested user is in the same team as the caller.
	// A user's team ID can be nil if they haven't been added to a team yet.
	if user.TeamID == nil || user.TeamID.Hex() != claims.TeamID {
		c.JSON(http.StatusForbidden, gin.H{"error": "You can only view profiles of your own team members"})
		return
	}

	// Return the public user object (password hash is already omitted by json:"-")
	c.JSON(http.StatusOK, user)
}
