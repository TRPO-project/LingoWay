package auth

import (
	"errors"
	"os"
	"time"

	"lingoway/internal/models/users"

	"github.com/golang-jwt/jwt/v5"
)

// Claims переносит ID и роль на момент выдачи токена. В защищённых маршрутах
// middleware.ActiveUser сверяет учётную запись с БД и подставляет текущую роль.
type Claims struct {
	UserID int64          `json:"user_id"`
	Role   users.UserRole `json:"role"`
	jwt.RegisteredClaims
}

func getSecretKey() ([]byte, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		return nil, errors.New("JWT_SECRET is required")
	}
	return []byte(secret), nil
}

// GenerateToken выдаёт подписанный HS256 токен входа сроком на 24 часа.
func GenerateToken(user users.User) (string, error) {
	claims := Claims{
		UserID: user.ID,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	key, err := getSecretKey()
	if err != nil {
		return "", err
	}
	return token.SignedString(key)
}

// ParseToken проверяет подпись HMAC и стандартные поля JWT.
func ParseToken(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(*jwt.Token) (any, error) {
		return getSecretKey()
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())

	if err != nil {
		return nil, err
	}

	if claims, ok := token.Claims.(*Claims); ok && token.Valid && claims.UserID > 0 {
		return claims, nil
	}

	return nil, errors.New("invalid token")
}
