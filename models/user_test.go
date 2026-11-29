package models

import (
	"strings"
	"testing"
)

func TestUserInputValidate(t *testing.T) {
	for _, tc := range []struct {
		name, email string
		valid       bool
	}{
		{" Alice ", " alice@example.com ", true}, {"Алиса", "alice@example.com", true}, {"", "a@example.com", false}, {"  ", "a@example.com", false}, {strings.Repeat("a", 101), "a@example.com", false}, {"Alice", "invalid", false}, {"Alice", "Alice <a@example.com>", false}, {"Alice", "", false},
	} {
		t.Run(tc.name+"/"+tc.email, func(t *testing.T) {
			result, err := (UserInput{Name: tc.name, Email: tc.email}).Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%v, err=%v", tc.valid, err)
			}
			if tc.valid && (result.Name != strings.TrimSpace(tc.name) || result.Email != strings.TrimSpace(tc.email)) {
				t.Fatalf("not normalized: %+v", result)
			}
		})
	}
}
