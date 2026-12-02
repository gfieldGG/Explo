package client

import (
	"testing"

	"explo/src/models"
)

func TestDropDuplicateSongs(t *testing.T) {
	tracks := []*models.Track{
		{CleanTitle: "Common Song", ID: "1", Present: true, MusicBrainzTrackID: "right"},
		{CleanTitle: "Other Song", ID: "2", Present: true},
		{CleanTitle: "Common Song", ID: "1", Present: true, MusicBrainzTrackID: "wrong"},
		{CleanTitle: "Missing Song"},
		{CleanTitle: "Missing Song Too"},
	}
	got := dropDuplicateSongs(tracks)
	if len(got) != 4 {
		t.Fatalf("len=%d want 4", len(got))
	}
	for _, tr := range got {
		if tr.MusicBrainzTrackID == "wrong" {
			t.Errorf("kept the duplicate of song 1")
		}
	}
}
