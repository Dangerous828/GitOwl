package prefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNavHiddenRoundTrip(t *testing.T) {
	s := Store{Path: filepath.Join(t.TempDir(), "preferences.json")}
	p := Default()
	if p.NavHidden {
		t.Fatal("a first launch starts with the navigation hidden")
	}
	p.NavHidden = true
	if err := s.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil || !got.NavHidden || !got.Equal(p) {
		t.Fatalf("round trip %+v %v", got, err)
	}

	// A file with a recent list of another shape keeps the collapse.
	os.WriteFile(s.Path, []byte(`{"language":"en","navHidden":true,"recent":[42]}`), 0o600)
	if got, err := s.Load(); err != nil || !got.NavHidden {
		t.Fatalf("mixed file %+v %v", got, err)
	}
}
