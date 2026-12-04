// 발췌: cha-pt 저장소 internal/onlinebooking/http.go, 커밋 46fdc17 (2026-12-03)
// 아래 블록은 원본 파일의 해당 행을 그대로 옮긴 것이며, 블록 밖의 행은 생략했습니다.

// ---- 원본 26-30행 ----
// writeUnavailable is the 503 fallback with the retired-route tombstone body
// shape; the request form and telephone fallback stay active.
func writeUnavailable(w http.ResponseWriter) {
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{"success": false, "error": errUnavailable.Message, "request_url": "/book"})
}

// ---- 원본 77-99행 ----
// HandleConfig is GET /api/online-booking/config.
func (s *Service) HandleConfig(w http.ResponseWriter, r *http.Request) {
	if !methodOnly(w, r, http.MethodGet) {
		return
	}
	d := s.configDecision(r.Context())
	if d.reason != ReasonReady {
		if d.gateOpen {
			logCategory("config", d.reason)
		}
		writeUnavailable(w)
		return
	}
	today, last := d.today, d.last
	disclosure, _ := DisclosureText(PolicyVersion, s.cfg.FeeCents)
	checkbox, _ := CheckboxText(PolicyVersion, s.cfg.FeeCents)
	writeJSON(w, http.StatusOK, map[string]any{
		"success": true, "enabled": true, "publishable_key": s.cfg.PublishableKey,
		"policy_version": PolicyVersion, "fee_cents": s.cfg.FeeCents, "currency": Currency, "cutoff_hours": CutoffHours,
		"disclosure_text": disclosure, "checkbox_text": checkbox, "first_date": today, "last_date": last,
		"hold_minutes": int(HoldDuration / time.Minute),
	})
}
