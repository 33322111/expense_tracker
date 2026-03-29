package jwtx

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestGenerateAndParse(t *testing.T) {
	manager := NewManager("secret", time.Hour)
	userID := uuid.New()

	token, err := manager.Generate(userID, "user@example.com")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}

	if claims.Subject != userID.String() {
		t.Fatalf("subject mismatch: got %s want %s", claims.Subject, userID.String())
	}
	if claims.Email != "user@example.com" {
		t.Fatalf("email mismatch: got %s", claims.Email)
	}
}
