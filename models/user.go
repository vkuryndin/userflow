package models

import (
	"errors"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// User is the public representation of a user.
type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

// UserInput excludes the server-assigned ID.
type UserInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (u UserInput) Validate() (UserInput, error) {
	u.Name = strings.TrimSpace(u.Name)
	u.Email = strings.TrimSpace(u.Email)
	if u.Name == "" || utf8.RuneCountInString(u.Name) > 100 {
		return UserInput{}, errors.New("name must contain 1 to 100 characters")
	}
	address, err := mail.ParseAddress(u.Email)
	if err != nil || address.Address != u.Email || len(u.Email) > 254 {
		return UserInput{}, errors.New("email must be a valid email address")
	}
	return u, nil
}
