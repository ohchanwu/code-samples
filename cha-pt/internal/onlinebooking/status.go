package onlinebooking

import "context"

// ReasonReady is the reason category when GET /api/online-booking/config
// offers website booking.
const ReasonReady = "ready"

// Reason categories for the switch and payment configuration part of the
// decision. Every other category comes unchanged from the staff calendar
// readiness rule (webpt.BookingEvaluation.Reason).
const (
	ReasonPublicSwitchOff      = "public_switch_off"
	ReasonPaymentConfiguration = "payment_configuration"
	ReasonServiceIncomplete    = "service_incomplete"
	ReasonUnknown              = "unknown"
)

// configDecisionResult is the one readiness decision that GET
// /api/online-booking/config makes. gateOpen reports whether the switch and
// payment configuration check (BookingGate) passed; today and last are set
// only when it passed.
type configDecisionResult struct {
	gateOpen    bool
	today, last string
	reason      string
}

// configDecision runs BookingGate and then one BookingSnapshot for today, the
// same calls and the same order as GET /api/online-booking/config. It writes
// nothing and calls no payment provider.
func (s *Service) configDecision(ctx context.Context) configDecisionResult {
	var d configDecisionResult
	if !s.BookingGate() {
		d.reason = s.gateReason()
		return d
	}
	d.gateOpen = true
	d.today, d.last = horizonDates(s.now())
	// The switches alone are not enough: a stale feed, unready schedule rules
	// or a missing weekday lunch break also make booking unavailable, and the
	// page must then show the request-form fallback.
	ev := s.cal.BookingSnapshot(ctx, d.today, d.today)
	switch {
	case ev.Ready:
		d.reason = ReasonReady
	case ev.Reason == "" || ev.Reason == ReasonReady:
		d.reason = ReasonUnknown
	default:
		d.reason = ev.Reason
	}
	return d
}

// gateReason names the first failed part of BookingGate. It only describes a
// result that BookingGate already decided; it never decides readiness.
func (s *Service) gateReason() string {
	switch {
	case !s.cfg.PublicEnabled:
		return ReasonPublicSwitchOff
	case !s.cfg.FeeValid || !s.cfg.PaymentKeysValid() || s.provider == nil:
		return ReasonPaymentConfiguration
	case s.cal == nil || s.db == nil:
		return ReasonServiceIncomplete
	}
	return ReasonUnknown
}

// WebsiteStatus is the staff view of the website booking decision. It holds no
// key, fee, patient or other configuration value.
type WebsiteStatus struct {
	// PublicSwitchOn is ONLINE_BOOKING_PUBLIC_ENABLED as this server read it at
	// startup.
	PublicSwitchOn bool
	// Offered is true only when GET /api/online-booking/config would offer
	// website booking at the moment of the check.
	Offered bool
	// Reason is ReasonReady when Offered is true, and otherwise the category
	// that made GET /api/online-booking/config answer 503. It is empty only
	// when no decision was made.
	Reason string
}

// WebsiteStatus reports the result of the same decision that GET
// /api/online-booking/config makes, at the moment of the call. Its cost is one
// GET /api/online-booking/config decision: one read-only, bounded staff
// calendar snapshot when the switch and payment configuration pass, and no
// work beyond configuration checks otherwise. It writes nothing.
func (s *Service) WebsiteStatus(ctx context.Context) WebsiteStatus {
	if s == nil {
		return WebsiteStatus{}
	}
	d := s.configDecision(ctx)
	return WebsiteStatus{PublicSwitchOn: s.cfg.PublicEnabled, Offered: d.reason == ReasonReady, Reason: d.reason}
}
