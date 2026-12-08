package api

import (
	"testing"
	"time"

	"sublink/config"
	"sublink/middlewares"
	"sublink/models"
)

func TestGetTokenUsesConfiguredExpiration(t *testing.T) {
	previousConfig := *config.Get()
	t.Cleanup(func() {
		config.UpdateConfig(func(cfg *config.AppConfig) {
			*cfg = previousConfig
		})
	})
	t.Setenv("SUBLINK_DB_PATH", t.TempDir())

	for _, tt := range []struct {
		name       string
		expireDays string
		want       time.Duration
	}{
		{name: "default", want: 14 * 24 * time.Hour},
		{name: "environment override", expireDays: "3", want: 3 * 24 * time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SUBLINK_EXPIRE_DAYS", tt.expireDays)
			config.LoadBootstrap()
			config.UpdateConfig(func(cfg *config.AppConfig) {
				cfg.JwtSecret = "test-jwt-secret"
			})

			token, err := GetToken(&models.User{Username: "test-user"})
			if err != nil {
				t.Fatalf("sign token: %v", err)
			}
			claims, err := middlewares.ParseToken(token)
			if err != nil {
				t.Fatalf("parse token: %v", err)
			}
			if claims.IssuedAt == nil || claims.ExpiresAt == nil {
				t.Fatal("token is missing an issuance or expiration time")
			}
			if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != tt.want {
				t.Errorf("token lifetime = %s, want %s", got, tt.want)
			}
		})
	}
}
