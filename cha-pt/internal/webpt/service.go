// 발췌: cha-pt 저장소 internal/webpt/service.go, 커밋 46fdc17 (2026-12-03)
// 아래 블록은 원본 파일의 해당 행을 그대로 옮긴 것이며, 블록 밖의 행은 생략했습니다.

// ---- 원본 98-251행 ----
func (s *Service) Put(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPut {
		w.Header().Set("Allow", "PUT")
		reply(w, 405, "method_not_allowed")
		return
	}
	if !s.config.Enabled || !s.configured() {
		reply(w, 503, "integration_unavailable")
		return
	}
	if !s.authenticated(r, s.now()) {
		reply(w, 401, "unauthorized")
		return
	}
	// Do not inspect/read clinical body before dedicated auth. A missing or broken
	// store is similarly rejected before accepting any body data.
	if s.store == nil {
		reply(w, 503, "integration_unavailable")
		return
	}
	select {
	case s.admission <- struct{}{}:
		defer func() { <-s.admission }()
	default:
		reply(w, 503, "overload")
		return
	}
	capture, err := captureTime(id)
	if err != nil {
		code, cat := category(err)
		reply(w, code, cat)
		return
	}
	media, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "text/csv" || (params["charset"] != "" && !strings.EqualFold(params["charset"], "utf-8")) || len(params) > 1 || (len(params) == 1 && params["charset"] == "") || r.Header.Get("Content-Encoding") != "" {
		reply(w, 415, "unsupported_media")
		return
	}
	if r.ContentLength > MaxBody {
		reply(w, 413, "body_limit")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), ReceiveTimeout)
	defer cancel()
	if ctx.Err() != nil {
		reply(w, 503, "receive_timeout")
		return
	}
	// Network deadlines bound slow body reads on real net/http servers. No upload
	// goroutine/queue can remain behind after a timeout. File Sync is synchronous;
	// slow/failing storage fails closed and holds the single admission slot.
	controller := http.NewResponseController(w)
	_ = controller.SetReadDeadline(time.Now().Add(ReceiveTimeout))
	_ = controller.SetWriteDeadline(time.Now().Add(ReceiveTimeout))
	s.store.mu.Lock()
	err = s.store.probe()
	if s.store.db != nil {
		err = s.store.probeV2()
		if s.store.closed {
			err = fault(503, "outcome_unresolved")
		}
		if err == nil {
			err = s.store.recoverSQL(ctx, s.now, false)
		}
	}
	if err != nil {
		_, s.maintenanceFailure = category(err)
		if s.store.db != nil {
			s.store.closed = true
		}
	}
	s.store.mu.Unlock()
	if err != nil {
		reply(w, 503, "integration_unavailable")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			reply(w, 413, "body_limit")
		} else {
			reply(w, 503, "receive_failed")
		}
		return
	}
	if ctx.Err() != nil {
		reply(w, 503, "receive_timeout")
		return
	}
	digestBytes := sha256.Sum256(raw)
	digest := hex.EncodeToString(digestBytes[:])
	if s.store.db != nil {
		s.putSQL(w, ctx, id, digest, raw, capture)
		return
	}
	// Replay lookup precedes freshness/semantic validation, not authentication or
	// transport limits. Retained receipts recognize expired raw bytes after restart.
	s.store.mu.Lock()
	err = s.cleanupLocked(s.now())
	if err == nil {
		if prior, ok := s.store.state.Receipts[id]; ok {
			s.store.mu.Unlock()
			if prior.Digest == digest {
				reply(w, 200, "known_snapshot")
			} else {
				s.rejected(fault(409, "id_conflict"))
				reply(w, 409, "id_conflict")
			}
			return
		}
		err = eligible(capture, s.now(), s.store.state.Latest)
	}
	s.store.mu.Unlock()
	if err != nil {
		s.rejected(err)
		code, cat := category(err)
		reply(w, code, cat)
		return
	}
	parseCtx, parseCancel := context.WithTimeout(ctx, ParseTimeout)
	picture, err := parse(parseCtx, raw, capture)
	parseCancel()
	if err == nil && ctx.Err() != nil {
		err = fault(503, "receive_timeout")
	}
	if err != nil {
		s.rejected(err)
		code, cat := category(err)
		reply(w, code, cat)
		return
	}
	err = s.accept(ctx, id, digest, raw, capture, picture)
	if err != nil {
		s.rejected(err)
		code, cat := category(err)
		reply(w, code, cat)
		return
	}
	reply(w, 201, "committed_snapshot")
}

func eligible(capture, now time.Time, latest string) error {
	if capture.After(now) {
		return fault(409, "future_capture")
	}
	if now.Sub(capture) >= FreshFor {
		return fault(409, "stale_capture")
	}
	if latest != "" && capture.Format("20060102T150405Z") <= latest {
		return fault(409, "old_capture")
	}
	return nil
}
