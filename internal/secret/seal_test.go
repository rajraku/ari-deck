package secret

import (
	"errors"
	"strings"
	"testing"
)

func TestSealAndOpen(t *testing.T) {
	k := derive("a-key-for-this-test")
	sealed, err := k.Seal("hunter2", "ari")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sealed, "hunter2") {
		t.Fatal("sealed value holds the plain text")
	}
	if got, err := k.Open(sealed, "ari"); err != nil || got != "hunter2" {
		t.Fatalf("Open = %q, %v", got, err)
	}
	for name, open := range map[string]func() (string, error){
		"other key":   func() (string, error) { return derive("another-key").Open(sealed, "ari") },
		"other label": func() (string, error) { return k.Open(sealed, "ami") },
		"damaged":     func() (string, error) { return k.Open("AAAA", "ari") },
	} {
		if _, err := open(); !errors.Is(err, ErrOpen) {
			t.Errorf("%s: err = %v, want ErrOpen", name, err)
		}
	}
}
