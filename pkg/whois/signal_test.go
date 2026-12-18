package whois

import (
	"os"
	"testing"
)

func TestAvailabilitySignal(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want Signal
	}{
		{"gtld record", mustFile(t, "gtld.txt"), SignalRegistered},
		{"ca record", mustFile(t, "ca.txt"), SignalRegistered},
		{"not found", mustFile(t, "notfound.txt"), SignalAvailable},
		{"empty", "", SignalUnknown},
		{"gibberish", "the moon is made of cheese", SignalUnknown},
		{"no match phrase", "No match for \"ghost.example\".", SignalAvailable},
	}
	for _, tc := range cases {
		if got := AvailabilitySignal(tc.raw); got != tc.want {
			t.Errorf("%s: AvailabilitySignal = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func mustFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
