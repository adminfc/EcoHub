package config

import "testing"

func TestValidateJwtSecret(t *testing.T) {
	for _, bad := range []string{"ecohub_2026!local@dev_secret$001", "ecohub_2026!local@dev_secret$$001", "short"} {
		if validateJwtSecret(bad) == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
	if err := validateJwtSecret("0123456789abcdef0123456789abcdef"); err != nil {
		t.Errorf("random 32-char secret should pass: %v", err)
	}
}
