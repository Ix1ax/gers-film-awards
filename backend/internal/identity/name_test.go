package identity

import "testing"

func TestLoginName(t *testing.T) {
	for _, input := range []string{"  ФЁДОРОВ  СЕМЁН  ", "федоров семен", "Фе\u0308доров\u00a0Семён"} {
		value, ok := LoginName(input)
		if !ok || value != "федоров семен" {
			t.Fatalf("LoginName(%q) = %q, %t", input, value, ok)
		}
	}
	for _, input := range []string{"Иванов", "Иванов Иван Иванович", "Иванов 123"} {
		if _, ok := LoginName(input); ok {
			t.Fatalf("accepted %q", input)
		}
	}
}

func TestTable(t *testing.T) {
	if value, ok := Table(" 007 "); !ok || value != 7 {
		t.Fatalf("got %d, %t", value, ok)
	}
	for _, input := range []string{"7а", "0", "10000", "-1"} {
		if _, ok := Table(input); ok {
			t.Fatalf("accepted %q", input)
		}
	}
}
