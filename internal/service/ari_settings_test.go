package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rajraku/ari-deck/internal/config"
	"github.com/rajraku/ari-deck/internal/secret"
)

type fakeLink struct {
	checkErr error
	checked  int
	set      []config.ARI
}

func (f *fakeLink) Check(context.Context, config.ARI) error { f.checked++; return f.checkErr }
func (f *fakeLink) SetServer(c config.ARI)                  { f.set = append(f.set, c) }

var good = ARIServerInput{URL: " http://asterisk:8088/ari/ ", User: "arideck", Password: "s3cret-pw"}

func TestSaveEncryptsAppliesAndSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	link := &fakeLink{}
	s := NewARISettings(config.Default().ARI, path, secret.Key{1}, link)

	got, err := s.Save(context.Background(), good)
	if err != nil {
		t.Fatal(err)
	}
	if want := (ARIServer{URL: "http://asterisk:8088/ari", User: "arideck", PasswordSet: true}); got != want {
		t.Fatalf("Save = %+v, want %+v", got, want)
	}
	if len(link.set) != 1 || link.set[0].Password != "s3cret-pw" || link.set[0].App != "arideck" {
		t.Fatal("the link did not get the new server")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "s3cret-pw") {
		t.Fatal("password saved in plain text")
	}

	// Same key: the next start connects by itself.
	link = &fakeLink{}
	s = NewARISettings(config.Default().ARI, path, secret.Key{1}, link)
	if err := s.Load(); err != nil || len(link.set) != 1 || link.set[0].Password != "s3cret-pw" {
		t.Fatalf("Load = %v, set %d servers", err, len(link.set))
	}

	// Other key: keep the address, ask for the password, don't connect.
	link = &fakeLink{}
	s = NewARISettings(config.Default().ARI, path, secret.Key{2}, link)
	if err := s.Load(); !errors.Is(err, secret.ErrOpen) || len(link.set) != 0 {
		t.Fatalf("Load with another key = %v, set %d servers", err, len(link.set))
	}
	if g := s.Get(); g.URL == "" || g.PasswordSet {
		t.Fatalf("Get = %+v", g)
	}
}

func TestBlankPasswordOnlyReusedForSameServer(t *testing.T) {
	link := &fakeLink{}
	s := NewARISettings(config.Default().ARI, filepath.Join(t.TempDir(), "s.json"), secret.Key{1}, link)
	if _, err := s.Save(context.Background(), good); err != nil {
		t.Fatal(err)
	}
	same := good
	same.Password = ""
	if _, err := s.Save(context.Background(), same); err != nil {
		t.Fatalf("same server: %v", err)
	}
	checked := link.checked
	for _, in := range []ARIServerInput{
		{URL: "http://evil.example/ari", User: "arideck"},
		{URL: good.URL, User: "other"},
	} {
		var ie InputError
		if _, err := s.Save(context.Background(), in); !errors.As(err, &ie) {
			t.Errorf("%+v: err = %v, want InputError", in, err)
		}
	}
	if link.checked != checked {
		t.Fatal("the saved password was sent to another server or user")
	}
}

func TestFailedCheckChangesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	link := &fakeLink{checkErr: errors.New("refused")}
	s := NewARISettings(config.Default().ARI, path, secret.Key{1}, link)
	var ce ConnectError
	if _, err := s.Save(context.Background(), good); !errors.As(err, &ce) {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) || len(link.set) != 0 || s.Get().URL != "" {
		t.Fatal("a failed check must not save or connect")
	}
}

func TestBadInputAndConfigPriority(t *testing.T) {
	s := NewARISettings(config.Default().ARI, filepath.Join(t.TempDir(), "s.json"), secret.Key{1}, &fakeLink{})
	for _, u := range []string{"", "asterisk:8088/ari", "ftp://x/ari", "http://a:b@x/ari", "http://x/ari?y=1", "http://:8088/ari"} {
		var ie InputError
		if _, err := s.Save(context.Background(), ARIServerInput{URL: u, User: "a", Password: "b"}); !errors.As(err, &ie) {
			t.Errorf("URL %q: err = %v, want InputError", u, err)
		}
	}

	cfg := config.Default().ARI
	cfg.URL = "http://u:hidden@pbx/ari"
	s = NewARISettings(cfg, "unused", secret.Key{1}, &fakeLink{})
	if _, err := s.Save(context.Background(), good); !errors.Is(err, ErrFromConfig) {
		t.Fatalf("err = %v", err)
	}
	if g := s.Get(); !g.FromConfig || strings.Contains(g.URL, "hidden") {
		t.Fatalf("Get = %+v", g)
	}
}
