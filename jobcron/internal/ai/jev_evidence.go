package ai

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/ohchanwu/jobcron/internal/scraper"
)

// The evidence request (request 2) of specification
// 261103-friend-qa-feedback, section 3.11.1, and decision record
// 261105-jev-evidence-sentence-two-request. After the rating request
// (request 1, unchanged) is answered, request 2 sends the posting text,
// after a first line that states the label format, with each sentence of
// the split (PostingSentences) labelled #k, and asks, for each line that
// changes the score, which numbered sentence is the main reason for the
// rating; sentence option k has an empty description, none has one. It has
// no rating question, so it cannot change a rating. The program reads the
// probabilities of each answer, keeps the sentences from the highest
// probability down until they add up to JevEvidenceTopP (at most
// JevEvidenceMaxQuotes), and looks each number up in the split, with no
// further AI step.
//
// The text and the condition question are variant G of the ninth run
// (internal/ai/jev_label_measure_run_test.go, jevLabelPosting and
// jevLabelQuestion of jevLabelEmptySendings); the question instructions and
// none are the fourth and fifth run's. jev_evidence_measure_test.go (build
// tag jevmeasure) checks that they stay the same.

const (
	// JevEvidenceKeyPrefix starts the request key of a request-2 question
	// ("ev_cond0", "ev_db0", ...). The cache identifies a question by its
	// digest, not by this key.
	JevEvidenceKeyPrefix = "ev_"
	// JevEvidenceMaxOptions is the number of sentences offered as options,
	// plus none: the first 199 sentences of the split (owner decision
	// 2026-11-05). 200 options is the largest number measured and was
	// accepted; it is not a known Jev limit.
	JevEvidenceMaxOptions = 199
	// JevEvidenceTopP is P of the top-p selection.
	JevEvidenceTopP = 0.7
	// JevEvidenceMaxQuotes is the most sentences one line shows.
	JevEvidenceMaxQuotes = 5

	jevEvidenceNoneKey = "none"
	// jevEvidenceFormatLine is the first line of the request-2 text.
	jevEvidenceFormatLine = "Each sentence of the posting below starts on a new line with its label, for example #12 for sentence 12. Answer option k means sentence k."
	// jevEvidenceTolerance is the measurement's tolerance for the top-p
	// total and the probability sum.
	jevEvidenceTolerance   = 1e-9
	jevProbabilitiesMinSum = 0.98
	jevProbabilitiesMaxSum = 1.02
)

// JevEvidencePosting is one posting prepared for request 2.
type JevEvidencePosting struct {
	// Sentences is the posting's sentence split; sentence k is
	// Sentences[k-1], and the title is sentence 1.
	Sentences []string
	// State is the posting text of request 2: jevEvidenceFormatLine and a
	// line break, the fields of JevPostingText other than the title, a blank
	// line, then each sentence on its own line after its label #k and a
	// space, NFC-normalized and cut at jevMaxTextRunes like JevPostingText.
	State string
	// Options is the number of sentence options: the sentences whose label
	// is in State, at most JevEvidenceMaxOptions.
	Options int
	// splitDigest identifies the split, so that a cached sentence number
	// is never read against another split.
	splitDigest string
}

func jevSentenceLabel(k int) string { return "#" + strconv.Itoa(k) }

// NewJevEvidencePosting splits p into sentences and builds the text of
// request 2.
func NewJevEvidencePosting(p scraper.Posting) JevEvidencePosting {
	sentences := PostingSentences(p.Title, p.Description)
	var b strings.Builder
	b.WriteString(jevEvidenceFormatLine + "\n")
	b.WriteString("회사: ")
	b.WriteString(p.Company)
	if p.Location != "" {
		b.WriteString("\n근무지: ")
		b.WriteString(p.Location)
	}
	if p.CareerLevel != "" {
		b.WriteString("\n경력 구분: ")
		b.WriteString(p.CareerLevel)
	}
	if p.EducationName != "" {
		b.WriteString("\n학력: ")
		b.WriteString(p.EducationName)
	}
	b.WriteString("\n")
	// Every piece starts with a line break or follows a space, so the
	// normalized text is the normalized pieces put together, and labelEnd
	// counts in runes of the normalized text.
	runes := utf8.RuneCountInString(norm.NFC.String(b.String()))
	labelEnd := make([]int, len(sentences))
	for k, s := range sentences {
		piece := "\n" + jevSentenceLabel(k+1) + " "
		b.WriteString(piece)
		runes += utf8.RuneCountInString(piece)
		labelEnd[k] = runes
		b.WriteString(s)
		runes += utf8.RuneCountInString(norm.NFC.String(s))
	}
	state := cutRunes(norm.NFC.String(b.String()), jevMaxTextRunes)
	sent := utf8.RuneCountInString(state)
	options := 0
	for k, end := range labelEnd {
		if k < JevEvidenceMaxOptions && end <= sent {
			options = k + 1
		}
	}
	sum := sha256.Sum256(canonicalJSON(sentences))
	return JevEvidencePosting{Sentences: sentences, State: state, Options: options, splitDigest: hex.EncodeToString(sum[:])}
}

// JevEvidenceStatedLevel is the level of a condition rating that request 2
// states: the rounded score, except that a score that rounds to 2 states
// level 1 when it is below 2 and level 3 when it is above 2.
func JevEvidenceStatedLevel(score float64) int {
	level := min(max(int(math.Round(score)), 0), jevScoreLevels-1)
	switch {
	case level != 2:
		return level
	case score < 2:
		return 1
	case score > 2:
		return 3
	}
	return 2
}

// jevSentenceOptions returns option none, described none, and options 1 to
// n, each with an empty description.
func jevSentenceOptions(n int, none string) map[string]string {
	opts := make(map[string]string, n+1)
	opts[jevEvidenceNoneKey] = none
	for k := 1; k <= n; k++ {
		opts[strconv.Itoa(k)] = ""
	}
	return opts
}

// jevSentenceChoice returns a request-2 question: a choice question with the
// options of jevSentenceOptions, which the local check accepts.
func jevSentenceChoice(instructions string, n int, none string) JevQuestion {
	q := NewJevChoice(instructions, jevSentenceOptions(n, none))
	q.sentenceOptions = n
	return q
}

// JevConditionEvidenceQuestion asks which of n numbered sentences is the
// main reason for the rating of the condition text: the ninth run's variant
// G, stating the level text of JevConditionQuestion for
// JevEvidenceStatedLevel(score). Options are 1 to n and none.
func JevConditionEvidenceQuestion(text string, score float64, n int) JevQuestion {
	quoted := "'" + text + "'"
	levelText := JevConditionQuestion(text).Levels[JevEvidenceStatedLevel(score)]
	return jevSentenceChoice("This job posting was rated for "+quoted+" as: '"+levelText+
		"'. Which numbered sentence of this job posting is the main reason for that rating? Choose none if the rating rests only on what the posting does not say.",
		n, "No sentence gives a reason; the rating rests only on what the posting does not say about "+quoted)
}

// JevDealbreakerEvidenceQuestion asks which of n numbered sentences is the
// main reason for Jev's reading that the posting involves the dealbreaker
// entry (Jev "yes"). Options are 1 to n and none, for "no single sentence
// gives the reason". This question was not measured.
func JevDealbreakerEvidenceQuestion(entry string, n int) JevQuestion {
	quoted := "'" + entry + "'"
	return jevSentenceChoice("This job posting was judged to indicate that the job or workplace involves "+quoted+
		". Which numbered sentence of this job posting is the main reason for that judgement?",
		n, "No single sentence gives the reason for that judgement about "+quoted)
}

// digest is the cache digest of a request-2 question about this posting:
// the question's digest together with the digest of the split it numbers.
// An answer cached for the [문장 k] text of before is never read: its
// options were described [문장 k], so its question digest differs.
func (e JevEvidencePosting) digest(q JevQuestion) string {
	sum := sha256.Sum256([]byte(q.Digest() + "\x00" + e.splitDigest))
	return hex.EncodeToString(sum[:])
}

// ConditionQuestion returns the request-2 question about a condition line
// whose text was rated score, with request key key.
func (e JevEvidencePosting) ConditionQuestion(key, text string, score float64) JevKeyedQuestion {
	q := JevConditionEvidenceQuestion(text, score, e.Options)
	return JevKeyedQuestion{Key: key, Question: q, Digest: e.digest(q)}
}

// DealbreakerQuestion returns the request-2 question about a dealbreaker
// entry that Jev answered "yes", with request key key.
func (e JevEvidencePosting) DealbreakerQuestion(key, entry string) JevKeyedQuestion {
	q := JevDealbreakerEvidenceQuestion(entry, e.Options)
	return JevKeyedQuestion{Key: key, Question: q, Digest: e.digest(q)}
}

// JevEvidence is the evidence of one line: the quoted sentences in the
// selection order. No sentence means that none ranked first (or, with
// probabilities that are not usable, that the answer chose none).
type JevEvidence struct {
	Sentences []string
}

// sentenceNumber returns k for the option key "k" of a sentence option.
func (e JevEvidencePosting) sentenceNumber(key string) (int, bool) {
	k, err := strconv.Atoi(key)
	if err != nil || strconv.Itoa(k) != key || k < 1 || k > e.Options || k > len(e.Sentences) {
		return 0, false
	}
	return k, true
}

// Evidence reads one request-2 answer into the line's evidence. With usable
// probabilities: the options ordered by probability, highest first (on
// equal probability a sentence before none and a lower number before a
// higher one); no sentence when none is first; otherwise the sentences
// walked down that order while the total of the probabilities walked,
// none's included, is below JevEvidenceTopP, at most JevEvidenceMaxQuotes.
// A sentence is shown at any confidence. Without usable probabilities: the
// chosen option alone. ok is false for an answer that is not a choice of
// this posting's options.
func (e JevEvidencePosting) Evidence(a JevAnswer) (ev JevEvidence, ok bool) {
	if a.Type != JevChoice {
		return JevEvidence{}, false
	}
	if a.Choice != jevEvidenceNoneKey {
		if _, ok := e.sentenceNumber(a.Choice); !ok {
			return JevEvidence{}, false
		}
	}
	probs := a.Probabilities()
	if !JevProbabilitiesUsable(probs, jevSentenceOptions(e.Options, jevEvidenceNoneKey)) {
		if k, ok := e.sentenceNumber(a.Choice); ok {
			ev.Sentences = []string{e.Sentences[k-1]}
		}
		return ev, true
	}
	order := make([]string, 0, len(probs))
	for k := range probs {
		order = append(order, k)
	}
	sort.Slice(order, func(i, j int) bool {
		x, y := order[i], order[j]
		if px, py := probs[x], probs[y]; px != py {
			return px > py
		}
		if x == jevEvidenceNoneKey || y == jevEvidenceNoneKey {
			return y == jevEvidenceNoneKey
		}
		nx, _ := strconv.Atoi(x)
		ny, _ := strconv.Atoi(y)
		return nx < ny
	})
	if order[0] == jevEvidenceNoneKey {
		return ev, true
	}
	total := 0.0
	for _, key := range order {
		total += probs[key]
		if k, ok := e.sentenceNumber(key); ok {
			ev.Sentences = append(ev.Sentences, e.Sentences[k-1])
		}
		if total >= JevEvidenceTopP-jevEvidenceTolerance || len(ev.Sentences) == JevEvidenceMaxQuotes {
			break
		}
	}
	return ev, true
}

// JevProbabilitiesUsable reports whether the probabilities of a choice
// answer can be read: their keys are exactly the option keys, every value
// is from 0 to 1, and they add up to between 0.98 and 1.02.
func JevProbabilitiesUsable(probs map[string]float64, options map[string]string) bool {
	if len(probs) != len(options) || len(probs) == 0 {
		return false
	}
	sum := 0.0
	for k, v := range probs {
		if _, ok := options[k]; !ok || !inRange(v, 0, 1) {
			return false
		}
		sum += v
	}
	return sum >= jevProbabilitiesMinSum-jevEvidenceTolerance && sum <= jevProbabilitiesMaxSum+jevEvidenceTolerance
}

// wireProbabilities reads the probabilities field of a choice answer and
// returns it when it is usable for the options, else nil.
func wireProbabilities(raw json.RawMessage, options map[string]string) map[string]float64 {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return nil
	}
	probs := make(map[string]float64, len(fields))
	for k, v := range fields {
		v = bytes.TrimSpace(v)
		var f float64
		if string(v) == "null" || json.Unmarshal(v, &f) != nil {
			return nil
		}
		probs[k] = f
	}
	if !JevProbabilitiesUsable(probs, options) {
		return nil
	}
	return probs
}
