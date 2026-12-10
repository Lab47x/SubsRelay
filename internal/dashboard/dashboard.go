// Package dashboard embeds the usage dashboard's static files and hashes its
// password.
package dashboard

import (
	"embed"

	"golang.org/x/crypto/bcrypt"
)

// Files holds static/index.html, app.js and style.css.
//
//go:embed static
var Files embed.FS

// HashPassword returns the bcrypt hash of a dashboard password, as kept in
// config.toml.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckPassword reports whether pw matches a hash from HashPassword. An
// empty hash matches nothing.
func CheckPassword(hash, pw string) bool {
	return hash != "" && bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}
