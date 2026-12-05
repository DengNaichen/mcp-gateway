package tooltrace

import "testing"

func TestInstallationIDPerDirectory(t *testing.T) {
	dir := t.TempDir()
	type result struct {
		id  string
		err error
	}
	results := make(chan result, 8)
	for range cap(results) {
		go func() { id, err := installationID(dir); results <- result{id, err} }()
	}
	stable, err := installationID(dir)
	if err != nil {
		t.Fatal(err)
	}
	for range cap(results) {
		got := <-results
		if got.err != nil || got.id != stable {
			t.Fatalf("concurrent ID: %q, %v", got.id, got.err)
		}
	}
	other, err := installationID(t.TempDir())
	if err != nil || other == stable {
		t.Fatalf("different directory: %q, %v", other, err)
	}
}
