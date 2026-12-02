package discovery

import (
	"fmt"
	"net/url"
	"sort"
	"strings"

	"explo/src/models"
	"explo/src/util"
)

// On Repeat mixes the user's top recordings of three ListenBrainz stats ranges: last month's
// evergreens, this month's rotation and last week's current favourites.
const (
	onRepeatSize      = 30 // playlist length, filled up from last month's ranking
	onRepeatTierDepth = 10 // only the top of each range is considered, skipped duplicates aren't replaced
	onRepeatMinPlays  = 3  // below this, a recording's rank is mostly chance
	onRepeatFetch     = 50 // recordings fetched per range; merging and backfill need more than the top 10
)

// onRepeatRanges are the stats ranges in tier order. this_week is left out: it's thin, and
// ListenBrainz' stats lag behind recent listens. The weights favour recent ranges when ordering,
// so last month's top recordings don't lead the playlist for the whole following month.
var onRepeatRanges = []struct {
	statsRange string
	weight     float64
}{
	{"month", 0.7},
	{"this_month", 0.85},
	{"week", 1.0},
}

type topRecording struct {
	ArtistName    string   `json:"artist_name"`
	ArtistMbids   []string `json:"artist_mbids"`
	ListenCount   int      `json:"listen_count"`
	RecordingMbid string   `json:"recording_mbid"`
	ReleaseMbid   string   `json:"release_mbid"`
	ReleaseName   string   `json:"release_name"`
	TrackName     string   `json:"track_name"`

	id int // identity across rows and ranges, see assignIdentities
}

// identityKeys returns the keys under which rows count as the same song: the recording MBID,
// and the artist with the normalized title.
func (r topRecording) identityKeys() []string {
	var keys []string
	if r.RecordingMbid != "" {
		keys = append(keys, "mbid:"+r.RecordingMbid)
	}
	if title := util.NormalizeTitle(r.TrackName); title != "" {
		keys = append(keys, "song:"+r.artistKey()+"|"+title)
	}
	return keys
}

func (r topRecording) artistKey() string {
	if len(r.ArtistMbids) > 0 && r.ArtistMbids[0] != "" {
		return r.ArtistMbids[0]
	}
	return strings.ToLower(r.ArtistName)
}

// fetchTopRecordings returns the user's top recordings for a stats range. A range ListenBrainz
// hasn't calculated stats for yet (204 No Content) returns no recordings and no error.
func (c *ListenBrainz) fetchTopRecordings(user, statsRange string, count int) ([]topRecording, error) {
	reqURL := fmt.Sprintf("https://api.listenbrainz.org/1/stats/user/%s/recordings?count=%d&range=%s",
		url.PathEscape(user), count, statsRange)
	body, err := c.HttpClient.MakeRequest("GET", reqURL, nil, c.Headers)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s top recordings from ListenBrainz: %s", statsRange, err)
	}
	if len(body) == 0 {
		return nil, nil
	}
	var resp TopRecordings
	if err := util.ParseResp(body, &resp); err != nil {
		return nil, fmt.Errorf("failed to parse %s top recordings: %s", statsRange, err)
	}
	return resp.Payload.Recordings, nil
}

// assignIdentities gives rows sharing a recording MBID or artist and title the same id, across
// all tiers. ListenBrainz lists a song in several rows when its listens were submitted with
// different release names, or mapped to different recordings of the same song (e.g. a
// duplicate MusicBrainz entry).
func assignIdentities(tiers [][]topRecording) {
	ids := make(map[string]int)
	next := 0
	for _, tier := range tiers {
		for i := range tier {
			keys := tier[i].identityKeys()
			id, found := 0, false
			for _, k := range keys {
				if id, found = ids[k]; found {
					break
				}
			}
			if !found {
				next++
				id = next
			}
			for _, k := range keys {
				if _, ok := ids[k]; !ok {
					ids[k] = id
				}
			}
			tier[i].id = id
		}
	}
}

// mergeRecordings sums the listen counts of rows with the same id and sorts the result by
// count, keeping ListenBrainz' order for ties.
func mergeRecordings(recs []topRecording) []topRecording {
	idx := make(map[int]int, len(recs))
	merged := make([]topRecording, 0, len(recs))
	for _, r := range recs {
		if i, ok := idx[r.id]; ok {
			merged[i].ListenCount += r.ListenCount
			continue
		}
		idx[r.id] = len(merged)
		merged = append(merged, r)
	}
	sort.SliceStable(merged, func(i, j int) bool { return merged[i].ListenCount > merged[j].ListenCount })
	return merged
}

// pickOnRepeat selects the playlist from the ranges' recordings, given in tier order with
// the first tier being the one to fill up from, and weights[i] being tier i's ordering weight.
// It returns the recordings strongest first.
func pickOnRepeat(tiers [][]topRecording, weights []float64) []topRecording {
	assignIdentities(tiers)
	for i := range tiers {
		tiers[i] = mergeRecordings(tiers[i])
	}

	// a recording's strength is its count relative to its range's top count, weighted by the
	// range's recency, at its best range
	score := make(map[int]float64)
	for i, tier := range tiers {
		if len(tier) == 0 || tier[0].ListenCount == 0 {
			continue
		}
		for _, r := range tier {
			if s := weights[i] * float64(r.ListenCount) / float64(tier[0].ListenCount); s > score[r.id] {
				score[r.id] = s
			}
		}
	}

	var picked []topRecording
	seen := make(map[int]bool)
	add := func(r topRecording) {
		if len(picked) < onRepeatSize && r.ListenCount >= onRepeatMinPlays && !seen[r.id] {
			seen[r.id] = true
			picked = append(picked, r)
		}
	}
	for _, tier := range tiers {
		for _, r := range tier[:min(onRepeatTierDepth, len(tier))] {
			add(r)
		}
	}
	if len(tiers) > 0 {
		for _, r := range tiers[0] {
			add(r)
		}
	}

	// a merged song takes its details (recording MBID, release) from the most recent range it's in,
	// so a song listened to under a corrected MBID uses the corrected one; tiers go oldest to newest
	latest := make(map[int]topRecording)
	for _, tier := range tiers {
		for _, r := range tier {
			latest[r.id] = r
		}
	}
	for i, r := range picked {
		l := latest[r.id]
		l.ListenCount = r.ListenCount
		picked[i] = l
	}

	sort.SliceStable(picked, func(i, j int) bool { return score[picked[i].id] > score[picked[j].id] })
	return spreadArtists(picked)
}

// spreadArtists moves recordings so the same artist isn't played twice in a row, pulling the
// next recording by another artist forward. Order is otherwise kept.
func spreadArtists(recs []topRecording) []topRecording {
	for i := 1; i < len(recs); i++ {
		prev := recs[i-1].artistKey()
		if recs[i].artistKey() != prev {
			continue
		}
		for j := i + 1; j < len(recs); j++ {
			if recs[j].artistKey() != prev {
				r := recs[j]
				copy(recs[i+1:j+1], recs[i:j])
				recs[i] = r
				break
			}
		}
	}
	return recs
}

func (c *ListenBrainz) getTopRecordings(user string) ([]*models.Track, error) {
	tiers := make([][]topRecording, 0, len(onRepeatRanges))
	weights := make([]float64, 0, len(onRepeatRanges))
	for _, r := range onRepeatRanges {
		recs, err := c.fetchTopRecordings(user, r.statsRange, onRepeatFetch)
		if err != nil {
			return nil, fmt.Errorf("getTopRecordings(): %s", err)
		}
		tiers = append(tiers, recs)
		weights = append(weights, r.weight)
	}

	recs := pickOnRepeat(tiers, weights)
	if len(recs) == 0 {
		return nil, fmt.Errorf("no top recordings found for user %s", user)
	}

	tracks := make([]*models.Track, 0, len(recs))
	for _, rec := range recs {
		var coverURL string
		if rec.ReleaseMbid != "" {
			coverURL = fmt.Sprintf("https://coverartarchive.org/release/%s/front-%s", rec.ReleaseMbid, c.coverSize())
		}
		tracks = append(tracks, &models.Track{
			Title:              rec.TrackName,
			CleanTitle:         rec.TrackName,
			Artist:             rec.ArtistName,
			MainArtist:         rec.ArtistName,
			Album:              rec.ReleaseName,
			CoverURL:           coverURL,
			MusicBrainzTrackID: rec.RecordingMbid,
		})
	}
	return tracks, nil
}
