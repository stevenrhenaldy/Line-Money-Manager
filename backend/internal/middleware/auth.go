package middleware

import (
	"context"
	"github.com/google/uuid"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

const (
	ContextUserIDKey     = "auth_user_id"
	ContextLineUserIDKey = "auth_line_user_id"
	JWTIssuer            = "line-money-manager"
)

type UserExistenceChecker interface {
	UserExists(ctx context.Context, id uuid.UUID) (bool, error)
}

type JWTClaims struct {
	UserID     uuid.UUID `json:"uid"`
	LineUserID string    `json:"line_uid"`
	jwt.RegisteredClaims
}

func JWTAuth(secret string, checker ...UserExistenceChecker) gin.HandlerFunc {
	var userChecker UserExistenceChecker
	if len(checker) > 0 {
		userChecker = checker[0]
	}

	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing or invalid authorization header"})
			return
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(
			tokenStr,
			claims,
			func(t *jwt.Token) (any, error) {
				if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, jwt.ErrSignatureInvalid
				}
				return []byte(secret), nil
			},
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
		)
		if err != nil || !token.Valid || claims.UserID == uuid.Nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		if claims.Issuer != "" && claims.Issuer != JWTIssuer {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		if userChecker != nil {
			exists, err := userChecker.UserExists(c.Request.Context(), claims.UserID)
			if err == nil && !exists {
				c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "user not found"})
				return
			}
		}

		c.Set(ContextUserIDKey, claims.UserID)
		c.Set(ContextLineUserIDKey, claims.LineUserID)
		c.Next()
	}
}

func GetAuthUserID(c *gin.Context) uuid.UUID {
	if v, ok := c.Get(ContextUserIDKey); ok {
		if id, ok := v.(uuid.UUID); ok {
			return id
		}
	}
	return uuid.Nil
}
