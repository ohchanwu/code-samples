// 발췌: jobcron 저장소 internal/server/postings.go, 커밋 79e01d6 (2026-11-27)
// 아래 블록은 원본 파일의 해당 행을 그대로 옮긴 것이며, 블록 밖의 행은 생략했습니다.

// ---- 원본 63-95행 ----
// Postings sort modes. 날짜순 (date) is the default day-grouped view; 점수순
// (score) flattens every kept row into one list ranked by fit, regardless of
// when it was first seen.
const (
	postingsSortDate  = "date"
	postingsSortScore = "score"
)

// normalizePostingsSort maps the ?sort= query value to a known mode, defaulting
// to date for anything unrecognized (incl. empty).
func normalizePostingsSort(v string) string {
	if v == postingsSortScore {
		return postingsSortScore
	}
	return postingsSortDate
}

// applyScoreSort collapses the day-grouped Days into a single, date-headerless
// group sorted by Total descending — the 점수순 (by-fit) view. Excluded rows
// (dealbreaker / below-MinScore) are untouched; they still collapse into the
// 관심 밖 section exactly as in 날짜순. A no-op when there are no kept rows.
func (v *postingsView) applyScoreSort() {
	var all []dashboardPosting
	for _, day := range v.Days {
		all = append(all, day.Postings...)
	}
	sort.SliceStable(all, func(a, b int) bool { return all[a].Total > all[b].Total })
	if len(all) == 0 {
		v.Days = nil
		return
	}
	v.Days = []postingsDay{{Postings: all}} // Date "" → the template omits the day header
}
