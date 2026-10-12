package services

import (
	"logistic_bgs/pkg/auth"
	"logistic_bgs/pkg/database"
	"logistic_bgs/pkg/jwt"

	"github.com/redis/go-redis/v9"
)

// AuthGRPCServer type alias forwarding to pkg/auth for backward compatibility.
type AuthGRPCServer = auth.AuthGRPCServer

// NewAuthGRPCServer constructs an AuthGRPCServer via the isolated pkg/auth implementation.
func NewAuthGRPCServer(
	dbInstance *database.DBInstance,
	jwtService *jwt.JWTService,
	rdb *redis.Client,
) *AuthGRPCServer {
	return auth.NewAuthGRPCServer(dbInstance, jwtService, rdb)
}
