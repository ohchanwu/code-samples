package analytics

import (
	_ "embed"
	"encoding/json"
	"log"
	"regexp"
)

// The crawler-user-agents/ directory is a byte-for-byte copy of the
// MIT-licensed monperrus/crawler-user-agents list
// (https://github.com/monperrus/crawler-user-agents). UPSTREAM_COMMIT records
// the upstream commit and LICENSE carries the upstream license text.

//go:embed crawler-user-agents/crawler-user-agents.json
var crawlerUserAgentsJSON []byte

//go:embed crawler-user-agents/LICENSE
var crawlerUserAgentsLicense []byte

//go:embed crawler-user-agents/UPSTREAM_COMMIT
var crawlerUserAgentsUpstreamCommit []byte

// crawlerPatternSet holds the user-agent patterns compiled once when the
// package is initialized at process startup. Requests never compile patterns.
type crawlerPatternSet struct {
	compiled []*regexp.Regexp
	// skipped lists the patterns that Go's RE2 regular-expression engine cannot
	// compile. A test asserts the exact list so that none is dropped silently.
	skipped []string
}

var crawlerPatterns = mustLoadCrawlerPatterns(crawlerUserAgentsJSON)

func mustLoadCrawlerPatterns(data []byte) crawlerPatternSet {
	set, err := loadCrawlerPatterns(data)
	if err != nil {
		panic("analytics: embedded crawler-user-agents list is invalid: " + err.Error())
	}
	for _, pattern := range set.skipped {
		log.Printf("Warning: crawler user-agent pattern not supported by Go regexp: %q", pattern)
	}
	return set
}

func loadCrawlerPatterns(data []byte) (crawlerPatternSet, error) {
	var entries []struct {
		Pattern string `json:"pattern"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return crawlerPatternSet{}, err
	}
	set := crawlerPatternSet{compiled: make([]*regexp.Regexp, 0, len(entries))}
	for _, entry := range entries {
		compiled, err := regexp.Compile(entry.Pattern)
		if err != nil {
			set.skipped = append(set.skipped, entry.Pattern)
			continue
		}
		set.compiled = append(set.compiled, compiled)
	}
	return set, nil
}

// matchesCrawlerList reports whether the user agent matches any pattern in the
// embedded crawler-user-agents list. Patterns are case-sensitive, as upstream
// publishes them.
func matchesCrawlerList(userAgent string) bool {
	for _, pattern := range crawlerPatterns.compiled {
		if pattern.MatchString(userAgent) {
			return true
		}
	}
	return false
}

// IsAutomatedClient reports whether a user agent identifies an automated
// client: an empty user agent, a match in the embedded crawler-user-agents
// list, or a match in the existing IsScriptedClientUserAgent check. Browsers
// always send a user agent, so an empty value is treated as automated.
func IsAutomatedClient(userAgent string) bool {
	if userAgent == "" {
		return true
	}
	return IsScriptedClientUserAgent(userAgent) || matchesCrawlerList(userAgent)
}
