package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDiscover(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a", "x.mp3"))          // audio at top
	writeFile(t, filepath.Join(root, "b", "deep", "y.flac")) // audio nested
	if err := os.MkdirAll(filepath.Join(root, "c"), 0o755); err != nil {
		t.Fatal(err) // empty category -> excluded
	}
	writeFile(t, filepath.Join(root, "d", "readme.txt"))  // no audio -> excluded
	writeFile(t, filepath.Join(root, ".hidden", "z.mp3")) // hidden -> excluded

	cats, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cats {
		names = append(names, c.Name)
	}
	want := []string{"a", "b"}
	if len(names) != len(want) || names[0] != "a" || names[1] != "b" {
		t.Fatalf("got categories %v, want %v", names, want)
	}
	if cats[0].Mount != "a" || cats[1].Mount != "b" {
		t.Fatalf("unexpected mounts: %q, %q", cats[0].Mount, cats[1].Mount)
	}
}

func TestMountName(t *testing.T) {
	cases := map[string]string{
		"rock":         "rock",
		"Lo-Fi Beats":  "lo-fi-beats",
		"Jazz & Blues": "jazz-blues",
		"  spaces  ":   "spaces",
		"90s/2000s":    "90s-2000s",
		"___":          "cat-", // hashed; we only check the prefix below
	}
	for in, want := range cases {
		got := MountName(in)
		if want == "cat-" {
			if len(got) <= len("cat-") || got[:4] != "cat-" {
				t.Errorf("MountName(%q) = %q, want cat-<hash>", in, got)
			}
			continue
		}
		if got != want {
			t.Errorf("MountName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiscoverMountCollision(t *testing.T) {
	root := t.TempDir()
	// Two distinct names that slugify to the same base "rock-roll".
	writeFile(t, filepath.Join(root, "Rock Roll", "a.mp3"))
	writeFile(t, filepath.Join(root, "rock/roll", "b.mp3"))

	cats, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(cats) != 2 {
		t.Fatalf("got %d categories, want 2", len(cats))
	}
	if cats[0].Mount == cats[1].Mount {
		t.Fatalf("mounts collided: both %q", cats[0].Mount)
	}
}
