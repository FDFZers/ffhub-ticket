// Package crypto 负责从共享目录加载 student-id 的 JWT 公钥并本地验签。
package crypto

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"ffhub-ticket/internal/model"
	"ffhub-ticket/internal/platform/cfg"
)

var jwtPublicKey *rsa.PublicKey

// LoadJWTKeys 从 SHARED_DIR/certs/jwt/public.pem 读取 RSA 公钥。
// 与 student-id 使用同一个共享卷；本服务不签发令牌，因此不需要私钥。
func LoadJWTKeys() error {
	path := filepath.Join(cfg.C.SharedDir, "certs", "jwt", "public.pem")
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read jwt public key: %w", err)
	}
	pub, err := jwt.ParseRSAPublicKeyFromPEM(raw)
	if err != nil {
		return fmt.Errorf("parse jwt public key: %w", err)
	}
	jwtPublicKey = pub
	return nil
}

// ParseJWT 校验 RS512 签名、issuer 与有效期，返回 student-id 声明。
func ParseJWT(tokenString string) (*model.RegisteredTokenClaims, error) {
	if jwtPublicKey == nil {
		return nil, errors.New("jwt public key not loaded")
	}
	token, err := jwt.ParseWithClaims(
		tokenString,
		&model.RegisteredTokenClaims{},
		func(token *jwt.Token) (any, error) {
			if _, ok := token.Method.(*jwt.SigningMethodRSA); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
			}
			return jwtPublicKey, nil
		},
		jwt.WithValidMethods([]string{"RS512"}),
		jwt.WithIssuer(cfg.C.StudentIDIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(5*time.Second),
	)
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*model.RegisteredTokenClaims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
