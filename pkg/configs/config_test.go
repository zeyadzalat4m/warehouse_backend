package configs

import (
	"strings"
	"testing"
)

func TestLoadRequiresDistinctStrongJWTSecretsInProduction(t *testing.T) {
	tests := []struct {
		name         string
		accessSecret string
		refresh      string
		wantError    bool
	}{
		{
			name:         "development example secrets",
			accessSecret: "change-me-access-secret",
			refresh:      "change-me-refresh-secret",
			wantError:    true,
		},
		{
			name:         "short secret",
			accessSecret: "short",
			refresh:      strings.Repeat("r", 32),
			wantError:    true,
		},
		{
			name:         "same secrets",
			accessSecret: strings.Repeat("s", 32),
			refresh:      strings.Repeat("s", 32),
			wantError:    true,
		},
		{
			name:         "distinct strong secrets",
			accessSecret: strings.Repeat("a", 32),
			refresh:      strings.Repeat("b", 32),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("APP_ENV", "Production")
			t.Setenv("JWT_ACCESS_SECRET", test.accessSecret)
			t.Setenv("JWT_REFRESH_SECRET", test.refresh)

			_, err := Load()
			if test.wantError && err == nil {
				t.Fatal("expected production configuration to be rejected")
			}
			if !test.wantError && err != nil {
				t.Fatalf("expected production configuration to be accepted, got %v", err)
			}
		})
	}
}

func TestLoadAllowsDevelopmentExampleSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_ACCESS_SECRET", "change-me-access-secret")
	t.Setenv("JWT_REFRESH_SECRET", "change-me-refresh-secret")

	if _, err := Load(); err != nil {
		t.Fatalf("expected development configuration to be accepted, got %v", err)
	}
}
