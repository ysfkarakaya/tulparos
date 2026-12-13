package api

import "testing"

func TestNormalizePMA(t *testing.T) {
	for raw, want := range map[string]string{
		" ":                                     "",
		"https://db.example.test":               "https://db.example.test/index.php",
		" https://db.example.test:9443/pma/ ":   "https://db.example.test:9443/pma/index.php",
		"https://db.example.test/pma/index.php": "https://db.example.test/pma/index.php",
	} {
		if got, ok := normalizePMA(raw); !ok || got != want {
			t.Errorf("normalizePMA(%q) = %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"http://db.example.test", "/pma", "https:///pma", "https://user@db.example.test", "https://db.example.test/?db=other", "https://db.example.test/#other", "https://db.example.test\\path"} {
		if _, ok := normalizePMA(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}
