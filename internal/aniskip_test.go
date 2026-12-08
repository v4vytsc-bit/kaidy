package internal

import "testing"

func TestParseAniSkipResponseRespectsSkipType(t *testing.T) {
	// Regression: ED-only AniSkip response must populate Ed, not Op.
	edOnly := `{"found":true,"results":[{"interval":{"start_time":1310.4,"end_time":1400.2},"skipType":"ed"}]}`
	var anime Anime
	if err := ParseAniSkipResponse(edOnly, &anime, 0); err != nil {
		t.Fatalf("ParseAniSkipResponse failed: %v", err)
	}
	if anime.Ep.SkipTimes.Op.Start != 0 || anime.Ep.SkipTimes.Op.End != 0 {
		t.Fatalf("expected Op to remain unset for ED-only response, got %+v", anime.Ep.SkipTimes.Op)
	}
	if anime.Ep.SkipTimes.Ed.Start != 1310 || anime.Ep.SkipTimes.Ed.End != 1400 {
		t.Fatalf("expected Ed 1310..1400, got %+v", anime.Ep.SkipTimes.Ed)
	}

	// Both OP and ED in reversed order.
	both := `{"found":true,"results":[{"interval":{"start_time":1300,"end_time":1390},"skipType":"ed"},{"interval":{"start_time":85,"end_time":175},"skipType":"op"}]}`
	var anime2 Anime
	if err := ParseAniSkipResponse(both, &anime2, 0); err != nil {
		t.Fatalf("ParseAniSkipResponse failed: %v", err)
	}
	if anime2.Ep.SkipTimes.Op.Start != 85 || anime2.Ep.SkipTimes.Op.End != 175 {
		t.Fatalf("expected Op 85..175, got %+v", anime2.Ep.SkipTimes.Op)
	}
	if anime2.Ep.SkipTimes.Ed.Start != 1300 || anime2.Ep.SkipTimes.Ed.End != 1390 {
		t.Fatalf("expected Ed 1300..1390, got %+v", anime2.Ep.SkipTimes.Ed)
	}
}
