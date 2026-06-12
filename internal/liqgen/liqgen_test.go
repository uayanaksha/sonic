package liqgen

import (
	"strings"
	"testing"

	"sonic/internal/catalog"
)

func TestRenderCategories(t *testing.T) {
	out := Render(Options{
		Categories: []catalog.Category{
			{Name: "Lo-Fi Beats", Dir: "/music/Lo-Fi Beats", Mount: "lo-fi-beats"},
			{Name: "Rock", Dir: "/music/Rock", Mount: "rock"},
		},
		IcecastHost: "127.0.0.1",
		IcecastPort: 8000,
		Bitrate:     192,
	})

	// One output.icecast per category.
	if n := strings.Count(out, "output.icecast("); n != 2 {
		t.Fatalf("got %d output.icecast blocks, want 2", n)
	}
	for _, want := range []string{
		`mount="/lo-fi-beats"`,
		`mount="/rock"`,
		`"/music/Lo-Fi Beats"`, // directory string literal
		`src_lo_fi_beats = mksafe(`,
		`%mp3(bitrate=192, samplerate=44100, stereo=true)`,
		`password=environment.get("ICECAST_SOURCE_PASSWORD")`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n---\n%s", want, out)
		}
	}
}

func TestRenderEscaping(t *testing.T) {
	out := Render(Options{
		Categories: []catalog.Category{
			{Name: `we"ird`, Dir: `/music/we"ird`, Mount: "we-ird"},
		},
	})
	if !strings.Contains(out, `\"`) {
		t.Errorf("expected escaped double-quote in output:\n%s", out)
	}
}

func TestRenderEmpty(t *testing.T) {
	out := Render(Options{})
	if strings.Contains(out, "output.icecast(") {
		t.Errorf("empty render should have no icecast outputs:\n%s", out)
	}
	if !strings.Contains(out, "output.dummy(") {
		t.Errorf("empty render should have a dummy output:\n%s", out)
	}
}
