package user

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

func (s *userService) NewFolderPassword(ctx context.Context, userID uint) (string, error) {
	password := strings.ToLower(rand.Text())
	hash := hashFolderPassword(password)
	return password, s.users.SetFolderPassword(ctx, userID, &hash)
}

func (s *userService) RemoveFolderPassword(ctx context.Context, userID uint) error {
	return s.users.SetFolderPassword(ctx, userID, nil)
}

func (s *userService) GetByFolderPassword(ctx context.Context, password string) (*User, error) {
	return s.users.GetByFolderPassword(ctx, hashFolderPassword(password))
}

// hashFolderPassword needs no slow hash with a salt, because the password is
// random and long. File managers send it with every request.
func hashFolderPassword(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}
