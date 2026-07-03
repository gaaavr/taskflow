package jwt

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestManager_GenerateAndParse(t *testing.T) {
	m := NewManager("secret", time.Hour)
	now := time.Now()

	token, err := m.Generate(42, now)
	require.NoError(t, err)
	require.NotEmpty(t, token)

	claims, err := m.Parse(token)
	require.NoError(t, err)
	require.Equal(t, int64(42), claims.UserID)
}

func TestManager_Parse_Expired(t *testing.T) {
	m := NewManager("secret", time.Hour)
	// Токен выпущен «в прошлом» и уже истёк.
	token, err := m.Generate(1, time.Now().Add(-2*time.Hour))
	require.NoError(t, err)

	_, err = m.Parse(token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestManager_Parse_WrongSecret(t *testing.T) {
	signer := NewManager("secret-a", time.Hour)
	verifier := NewManager("secret-b", time.Hour)

	token, err := signer.Generate(1, time.Now())
	require.NoError(t, err)

	_, err = verifier.Parse(token)
	require.ErrorIs(t, err, ErrInvalidToken)
}

func TestManager_Parse_Garbage(t *testing.T) {
	m := NewManager("secret", time.Hour)
	_, err := m.Parse("not-a-jwt")
	require.ErrorIs(t, err, ErrInvalidToken)
}
