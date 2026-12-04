package scoring

import (
	"fmt"
	"sort"

	"github.com/ohchanwu/jobcron/internal/ai"
	"github.com/ohchanwu/jobcron/internal/profile"
	"github.com/ohchanwu/jobcron/internal/scraper"
)

// aiLineLabel is the chip label for the merged Stage-2 AI delta.
const aiLineLabel = "AI 분석"

// LineItem is one contribution to a posting's score. The json tags keep the
// persisted breakdown_json stable; Evidence/Stale are omitempty so non-AI
// line items (and breakdown_json written before v2.0) stay byte-minimal and
// still unmarshal.
type LineItem struct {
	Label    string         `json:"Label"`
	Delta    int            `json:"Delta"`
	Reason   string         `json:"Reason"`
	Evidence []EvidenceItem `json:"evidence,omitempty"` // AI 분석 popover (Stage 2)
	Stale    bool           `json:"stale,omitempty"`    // delta computed vs a prior profile
	// Kind is LineKindCondition for a preference condition line; empty for
	// every other line, so breakdown_json written before conditions is
	// unchanged.
	Kind string `json:"kind,omitempty"`
	// Quotes are the evidence sentences of a condition line that changes
	// the score, each the exact text of one sentence of the posting, in the
	// selection order (specification 261103-friend-qa-feedback, 3.11.1).
	// EvidenceNote is the label shown instead when the evidence request
	// named no sentence (EvidenceNoMention or EvidenceInferred). Both are
	// empty when the evidence request has no answer yet.
	Quotes       []string `json:"quotes,omitempty"`
	EvidenceNote string   `json:"evidence_note,omitempty"`
}

// EvidenceItem is one cited signal behind the AI delta — rendered in the
// Evidence popover (T6). Quote is the model's cited text for a presence
// signal; absence signals carry no quote.
type EvidenceItem struct {
	Kind        string `json:"kind"` // "presence" | "absence"
	Delta       int    `json:"delta"`
	Quote       string `json:"quote,omitempty"`
	MatchedGoal string `json:"matched_goal,omitempty"`
}

// DealbreakerHit records why a posting was excluded from scoring.
type DealbreakerHit struct {
	Kind   string // "keyword" | "education"
	Phrase string // the offending or missing phrase
}

// ExclusionReason is one persisted explanation for an excluded posting.
//
// For a contextual keyword exclusion, Evidence/Source/Category come from the
// server-owned DealbreakerMatch — never from the provider's optional reason
// evidence. The model owns the verdict; the detector owns the proof.
type ExclusionReason struct {
	Kind       string                    `json:"kind"`
	Label      string                    `json:"label"`
	Phrase     string                    `json:"phrase,omitempty"`
	Evidence   string                    `json:"evidence,omitempty"`
	Source     ai.DealbreakerMatchSource `json:"source,omitempty"`
	Category   string                    `json:"category,omitempty"`
	Confidence string                    `json:"confidence"`
	// Quotes and EvidenceNote are the evidence of a dealbreaker exclusion
	// (specification 261103-friend-qa-feedback, 3.11.1): for one decided by
	// Jev, the sentences of the evidence request (or the label when it named
	// none), which take the place of Evidence; for one decided by the
	// keyword alone, the sentences in which the phrase matches.
	Quotes       []string `json:"quotes,omitempty"`
	EvidenceNote string   `json:"evidence_note,omitempty"`
}

// ScoreResult is the outcome of scoring one posting against a profile.
type ScoreResult struct {
	// Total is the sum of the Breakdown lines, with no maximum or minimum;
	// -1 on a dealbreaker hit. A total of -1 or below is not an exclusion by
	// itself: the posting is excluded exactly when DealbreakerHit is non-nil.
	Total            int
	Breakdown        []LineItem // contributions, ordered by Delta descending
	DealbreakerHit   *DealbreakerHit
	ExclusionReasons []ExclusionReason `json:"exclusion_reasons,omitempty"`
}

// Score evaluates a posting against a user profile, producing a total (the
// sum of all lines, with no maximum or minimum) with an explained breakdown.
//
// ext is the cached Stage-1 AI extraction (nil = none): when present,
// scoreCareer and educationDealbreaker prefer the AI career/education facts
// over the regex path. delta is the cached Stage-2 AI score delta (nil = none):
// when present it is merged as one "AI 분석" line item.
//
// A dealbreaker short-circuits FIRST, before any AI delta is merged — a
// dealbroken posting (DealbreakerHit set, Total: -1) never carries an AI line
// item (D3/S4). Exclusion is read from DealbreakerHit, never from the total.
func Score(
	p scraper.Posting,
	prof profile.Profile,
	ext *ai.Extraction,
	delta *ai.Delta,
	validations map[string]ai.DealbreakerValidation,
) ScoreResult {
	return Prepare(p).Score(prof, ext, delta, validations)
}

// Score is Score(p, prof, ext, delta, validations) for the prepared posting.
func (pp *PreparedPosting) Score(
	prof profile.Profile,
	ext *ai.Extraction,
	delta *ai.Delta,
	validations map[string]ai.DealbreakerValidation,
) ScoreResult {
	p := pp.p
	if hit, reasons := pp.hardExclusionReasons(prof, ext, validations); hit != nil {
		return ScoreResult{Total: -1, DealbreakerHit: hit, ExclusionReasons: reasons}
	}

	var breakdown []LineItem
	breakdown = append(breakdown, scoreStacks(p, prof)...)
	if li, ok := pp.scoreCareer(prof, ext); ok {
		breakdown = append(breakdown, li)
	}
	// The location line without picked districts: the profile cities and
	// remote work. ScoreWithLocation adds the districts.
	if li, ok := LocationLine(p, prof, nil); ok {
		breakdown = append(breakdown, li)
	}
	if li, ok := scoreSalary(p, prof); ok {
		breakdown = append(breakdown, li)
	}
	// The 직군 line, from the posting categories (specification 3.23).
	if li, ok := scoreJobGroup(p, prof); ok {
		breakdown = append(breakdown, li)
	}
	// Append the AI line only when at least one signal survived the citation
	// gate. A delta with no surviving items contributes nothing and must show no
	// chip — the calm surface stays silent rather than rendering an empty
	// "AI 분석" chip (design §c).
	if delta != nil && len(delta.Items) > 0 {
		breakdown = append(breakdown, aiLineItem(*delta))
	}

	sort.SliceStable(breakdown, func(i, j int) bool {
		return breakdown[i].Delta > breakdown[j].Delta
	})

	// The total is the sum of all lines, with no maximum or minimum
	// (specification 3.27). It may be -1 or below without an exclusion:
	// exclusion is read from DealbreakerHit, never from the total.
	total := 0
	for _, li := range breakdown {
		total += li.Delta
	}

	var reasons []ExclusionReason
	if reason, ok := pp.careerExclusionReason(prof, ext); ok {
		reasons = append(reasons, reason)
	}
	if BelowMinScore(total, prof) {
		reasons = append(reasons, ExclusionReason{
			Kind:       minScoreReasonKind,
			Label:      fmt.Sprintf("기준 점수 미달: %s점 / 기준 %d점", DisplayTotal(total), prof.EffectiveMinScore()),
			Confidence: "deterministic",
		})
	}
	return ScoreResult{Total: total, Breakdown: breakdown, ExclusionReasons: reasons}
}

func (pp *PreparedPosting) hardExclusionReasons(
	prof profile.Profile,
	ext *ai.Extraction,
	validations map[string]ai.DealbreakerValidation,
) (*DealbreakerHit, []ExclusionReason) {
	p := pp.p
	var hit *DealbreakerHit
	var reasons []ExclusionReason
	for _, candidate := range pp.DealbreakerCandidates(prof) {
		validation, ok := validations[candidate.ID]
		if ok && validation.CandidateID == candidate.ID && validation.Verdict == ai.DealbreakerNotApplicable {
			continue
		}

		reason := ExclusionReason{
			Kind:       dealbreakerKeyword,
			Label:      "제외 키워드: " + candidate.Phrase,
			Phrase:     candidate.Phrase,
			Source:     candidate.Match.Source,
			Category:   candidate.Match.Category,
			Confidence: "unverified",
		}
		if ok && validation.CandidateID == candidate.ID {
			switch validation.Verdict {
			case ai.DealbreakerApplies:
				reason.Confidence = "confirmed"
				reason.Evidence = candidate.Match.Evidence
			case ai.DealbreakerUncertain:
				reason.Confidence = "uncertain"
				reason.Evidence = candidate.Match.Evidence
			}
		}
		if hit == nil {
			hit = &DealbreakerHit{Kind: dealbreakerKeyword, Phrase: candidate.Phrase}
		}
		reasons = append(reasons, reason)
	}

	if phrase, ok := educationDealbreaker(p, prof, ext); ok {
		reason := ExclusionReason{
			Kind:       dealbreakerEducation,
			Label:      "학력 조건 불일치",
			Phrase:     phrase,
			Evidence:   p.EducationName,
			Confidence: "deterministic",
		}
		if ext != nil {
			reason.Evidence = ext.EducationEvidence
			reason.Confidence = "confirmed"
		}
		if hit == nil {
			hit = &DealbreakerHit{Kind: dealbreakerEducation, Phrase: phrase}
		}
		reasons = append(reasons, reason)
	}
	return hit, reasons
}

func (pp *PreparedPosting) careerExclusionReason(prof profile.Profile, ext *ai.Extraction) (ExclusionReason, bool) {
	minC, maxC, newcomer, _ := pp.careerFacts(ext)
	years := prof.CareerYears
	if (newcomer && years == 0) || (years >= minC && years <= maxC) {
		return ExclusionReason{}, false
	}

	label := fmt.Sprintf("경력 %d년 지원 불가", years)
	if years == 0 {
		label = "신입 지원 불가"
	}
	reason := ExclusionReason{
		Kind:       "career",
		Label:      label,
		Phrase:     formatExperienceRange(minC, maxC),
		Confidence: "deterministic",
	}
	if ext != nil {
		reason.Evidence = ext.CareerEvidence
		reason.Confidence = "confirmed"
	}
	return reason, true
}

// aiLineItem folds an AI Delta into one "AI 분석" line item: the net delta as
// the chip value, the surviving signals as Evidence for the popover, and the
// stale flag passed through.
func aiLineItem(d ai.Delta) LineItem {
	evidence := make([]EvidenceItem, 0, len(d.Items))
	var itemSum int64
	for _, it := range d.Items {
		itemSum += int64(it.Delta)
		evidence = append(evidence, EvidenceItem{
			Kind:        it.Kind,
			Delta:       it.Delta,
			Quote:       it.Evidence,
			MatchedGoal: it.MatchedGoal,
		})
	}
	li := LineItem{Label: aiLineLabel, Delta: d.NetDelta, Reason: aiLineLabel, Stale: d.Stale}
	if itemSum != int64(d.NetDelta) {
		li.Reason = fmt.Sprintf("항목 합계 %+d점에서 AI 반영 한도 ±%d점에 맞춰 %+d점을 반영했어요.", itemSum, ai.MaxNetDelta, d.NetDelta)
	}
	if len(evidence) > 0 {
		li.Evidence = evidence
	}
	return li
}
