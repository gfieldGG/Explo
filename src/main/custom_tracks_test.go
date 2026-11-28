package main

import (
	"testing"

	"explo/src/models"
	"explo/src/web/backend/playlist"
)

// A run rewrites the custom playlist's cache before downloading; the next run must still read
// the main artist and recording MBID from it.
func TestCustomTracksSurviveCacheRewrite(t *testing.T) {
	dir := t.TempDir()
	tracks := []*models.Track{{
		CleanTitle:         "Common Song",
		Title:              "Common Song",
		Artist:             "Test Band feat. Guest Singer",
		MainArtist:         "Test Band",
		Album:              "Test Album",
		CoverURL:           "https://example.invalid/cover.jpg",
		CoverPath:          "/covers/cover.jpg", // set, so no cover is downloaded
		MusicBrainzTrackID: "00000000-0000-0000-0000-000000000001",
	}}

	playlist.WritePlaylistCache(dir, "custom-test", tracks, nil)

	got, _, err := loadCustomTracks(dir, "custom-test")
	if err != nil {
		t.Fatalf("loadCustomTracks: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d tracks, want 1", len(got))
	}
	if got[0].MusicBrainzTrackID != tracks[0].MusicBrainzTrackID {
		t.Errorf("MusicBrainzTrackID = %q, want %q", got[0].MusicBrainzTrackID, tracks[0].MusicBrainzTrackID)
	}
	if got[0].MainArtist != "Test Band" {
		t.Errorf("MainArtist = %q, want %q", got[0].MainArtist, "Test Band")
	}
	if got[0].CoverPath != tracks[0].CoverPath {
		t.Errorf("CoverPath = %q, want %q", got[0].CoverPath, tracks[0].CoverPath)
	}
}
