// 발췌: cha-pt 저장소 internal/analytics/human.go, 커밋 46fdc17 (2026-12-03)
// 아래 블록은 원본 파일의 해당 행을 그대로 옮긴 것이며, 블록 밖의 행은 생략했습니다.

// ---- 원본 67-248행 ----
// HumanStats holds the human visitor figures for one period. Every figure
// counts only page_view, engagement and key_event rows; page_timing rows are
// excluded. Every figure except DataCenterEvents counts only rows with
// client_class = browser.
//
// Engaged session: a session that has at least one engagement event, at least
// one key event, or two or more page_view events. Only sessions with at least
// one page_view (CountedSessions) are used for EngagedSessions, the engagement
// rate and the bounce rate; bounce rate = 100% minus engagement rate. Rows with
// an empty session_id are counted in KeyEvents but not as sessions.
type HumanStats struct {
	PageViews       int // page_view rows
	Visitors        int // distinct non-empty visitor_id
	Sessions        int // distinct non-empty session_id
	CountedSessions int // sessions with at least one page_view
	EngagedSessions int // counted sessions that are engaged sessions
	EngagementRate  float64
	BounceRate      float64

	KeyEvents []CategoryCount // key_event rows by event_name
	TopPages  []CategoryCount // page_view rows by path, top humanTopListLimit
	Referrers []CategoryCount // page_view rows by referrer_origin, top humanTopListLimit
	Devices   []CategoryCount // page_view rows by ParseDevice(user_agent)
	Browsers  []CategoryCount // page_view rows by ParseBrowser(user_agent)
	OSes      []CategoryCount // page_view rows by ParseOS(user_agent)

	DataCenterEvents int // page_view, engagement and key_event rows with client_class = data_center

	Truncated bool // the row scan reached humanEventScanLimit
}

type humanSession struct {
	pageViews int
	engaged   bool // has an engagement or key_event row
}

// humanAggregator computes HumanStats from rows added one at a time. Memory
// grows with distinct browser sessions, visitors, paths, referrer origins and
// user-agent categories; data_center rows only increase a counter.
type humanAggregator struct {
	stats     HumanStats
	sessions  map[string]*humanSession
	visitors  map[string]struct{}
	keyEvents map[string]int
	pages     map[string]int
	referrers map[string]int
	devices   map[string]int
	browsers  map[string]int
	oses      map[string]int
}

func newHumanAggregator() *humanAggregator {
	return &humanAggregator{
		sessions:  map[string]*humanSession{},
		visitors:  map[string]struct{}{},
		keyEvents: map[string]int{},
		pages:     map[string]int{},
		referrers: map[string]int{},
		devices:   map[string]int{},
		browsers:  map[string]int{},
		oses:      map[string]int{},
	}
}

func (a *humanAggregator) add(row HumanEventRow) {
	// Only these three event types contribute to the human figures; for
	// example, page_timing rows are not counted in any figure.
	switch row.EventType {
	case EventTypePageView, EventTypeEngagement, EventTypeKeyEvent:
	default:
		return
	}
	if row.ClientClass == ClientClassDataCenter {
		a.stats.DataCenterEvents++
		return
	}
	if row.ClientClass != ClientClassBrowser {
		return
	}

	if row.VisitorID != "" {
		a.visitors[row.VisitorID] = struct{}{}
	}
	var session *humanSession
	if row.SessionID != "" {
		session = a.sessions[row.SessionID]
		if session == nil {
			session = &humanSession{}
			a.sessions[row.SessionID] = session
		}
	}

	switch row.EventType {
	case EventTypePageView:
		a.stats.PageViews++
		a.pages[row.Path]++
		referrer := row.ReferrerOrigin
		if referrer == "" {
			referrer = NoReferrerLabel
		}
		a.referrers[referrer]++
		if row.UserAgent != "" {
			a.devices[ParseDevice(row.UserAgent)]++
			a.browsers[ParseBrowser(row.UserAgent)]++
			a.oses[ParseOS(row.UserAgent)]++
		}
		if session != nil {
			session.pageViews++
		}
	case EventTypeEngagement:
		if session != nil {
			session.engaged = true
		}
	case EventTypeKeyEvent:
		a.keyEvents[row.EventName]++
		if session != nil {
			session.engaged = true
		}
	}
}

func (a *humanAggregator) result() HumanStats {
	stats := a.stats
	stats.Visitors = len(a.visitors)
	stats.Sessions = len(a.sessions)
	for _, session := range a.sessions {
		if session.pageViews == 0 {
			continue
		}
		stats.CountedSessions++
		if session.engaged || session.pageViews >= 2 {
			stats.EngagedSessions++
		}
	}
	stats.EngagementRate, stats.BounceRate = EngagementAndBounceRates(stats.EngagedSessions, stats.CountedSessions)
	stats.KeyEvents = sortedCategoryCounts(a.keyEvents, 0)
	stats.TopPages = sortedCategoryCounts(a.pages, humanTopListLimit)
	stats.Referrers = sortedCategoryCounts(a.referrers, humanTopListLimit)
	stats.Devices = sortedCategoryCounts(a.devices, 0)
	stats.Browsers = sortedCategoryCounts(a.browsers, 0)
	stats.OSes = sortedCategoryCounts(a.oses, 0)
	return stats
}

// AggregateHumanEvents computes HumanStats from rows.
func AggregateHumanEvents(rows []HumanEventRow) HumanStats {
	aggregator := newHumanAggregator()
	for _, row := range rows {
		aggregator.add(row)
	}
	return aggregator.result()
}

// EngagementAndBounceRates returns the engagement rate (engaged sessions as a
// percentage of counted sessions) and the bounce rate (100 minus the
// engagement rate). Both are 0 when there are no counted sessions.
func EngagementAndBounceRates(engagedSessions, countedSessions int) (engagementRate, bounceRate float64) {
	if countedSessions <= 0 {
		return 0, 0
	}
	engagementRate = float64(engagedSessions) / float64(countedSessions) * 100
	return engagementRate, 100 - engagementRate
}

// sortedCategoryCounts orders counts by count descending, then by name, and
// keeps at most limit entries when limit is positive.
func sortedCategoryCounts(counts map[string]int, limit int) []CategoryCount {
	result := make([]CategoryCount, 0, len(counts))
	for category, count := range counts {
		result = append(result, CategoryCount{Category: category, Count: count})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Category < result[j].Category
	})
	if limit > 0 && len(result) > limit {
		result = result[:limit]
	}
	return result
}
