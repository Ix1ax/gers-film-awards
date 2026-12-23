package identity

import "testing"

func TestGuestLogin(t *testing.T) {
	for input, want := range map[string]string{
		"  ФОДЕСКО20  ":  "фодеско20",
		"Катя":           "катя",
		"ФЁДОРОВ  СЕМЁН": "федоров семен",
		"Guest_12":       "guest_12",
	} {
		got, ok := GuestLogin(input)
		if !ok || got != want {
			t.Fatalf("GuestLogin(%q) = %q, %t", input, got, ok)
		}
	}
	for _, input := range []string{"", "123", "name<script>"} {
		if _, ok := GuestLogin(input); ok {
			t.Fatalf("accepted %q", input)
		}
	}
}
