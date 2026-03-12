package middleware

import (
	"net/http"
	"strings"

	"deflearn/models"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const claimsKey = "claims"

// JWTAuth validates the Bearer token and attaches parsed claims to the context.
func JWTAuth(secret string) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authorization header must be: Bearer <token>"})
			return
		}

		tokenStr := parts[1]
		token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, jwt.ErrSignatureInvalid
			}
			return []byte(secret), nil
		})

		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
			return
		}

		rawClaims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token claims"})
			return
		}

		claims := &models.JWTClaims{
			UserID: rawClaims["user_id"].(string),
			Email:  rawClaims["email"].(string),
			Role:   models.Role(rawClaims["role"].(string)),
		}
		if tid, ok := rawClaims["team_id"].(string); ok {
			claims.TeamID = tid
		}

		c.Set(claimsKey, claims)
		c.Next()
	}
}

// RequireRole returns a middleware that blocks access unless the caller has the given role.
func RequireRole(role models.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims := GetClaims(c)
		if claims == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Not authenticated"})
			return
		}
		if claims.Role != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Access denied: requires role '" + string(role) + "'",
			})
			return
		}
		c.Next()
	}
}

// GetClaims is a helper used by handlers to extract the parsed JWT claims.
func GetClaims(c *gin.Context) *models.JWTClaims {
	val, exists := c.Get(claimsKey)
	if !exists {
		return nil
	}
	claims, ok := val.(*models.JWTClaims)
	if !ok {
		return nil
	}
	return claims
}
