package sesion

import "testing"

func TestTokenDe(t *testing.T) {
	t.Run("prefiere Authorization Bearer", func(t *testing.T) {
		got := TokenDe("Bearer token-bearer", "sesion=token-cookie")
		if got != "token-bearer" {
			t.Fatalf("obtuve %q", got)
		}
	})

	t.Run("usa la cookie sesion", func(t *testing.T) {
		got := TokenDe("", "otra=1; sesion=token-cookie; otra=2")
		if got != "token-cookie" {
			t.Fatalf("obtuve %q", got)
		}
	})

	t.Run("sin credenciales devuelve vacío", func(t *testing.T) {
		if got := TokenDe("", ""); got != "" {
			t.Fatalf("obtuve %q", got)
		}
		if got := TokenDe("Basic algo", "otra=1"); got != "" {
			t.Fatalf("obtuve %q", got)
		}
	})
}
