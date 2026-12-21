// Package releaselisting walks this repository's GitHub release
// listing: the latest-published-tag selection the nightly
// released-tag scan (tools/check-pins) and the OLM digest-map
// coverage guard (test/integration) both select through, so the two
// can never select different releases. The listing names the
// PUBLISHED releases, never the Git tags, which exist before their
// release is published. Fetching — transport, retry, authentication
// — and what a failure means (advisory for the nightly, hard for the
// guard) stay with the caller.
package releaselisting

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"

	"golang.org/x/mod/semver"
)

const (
	releasesAPI = "https://api.github.com/repos/stackrox/kind-ocp/releases"

	// 100 is the API's per-page maximum; the page bound keeps a
	// runaway listing finite. A listing still full at the bound
	// cannot prove the latest, so the walk treats it as an error,
	// never a record to guess from.
	perPage    = 100
	pagesBound = 5
)

// plainReleaseTag matches the v-prefixed plain semver a published
// release tag carries, the form the repository's VERSION file spells;
// semver.IsValid then rejects the zero-padded spellings the regex
// alone would admit (v00.4.4), so one version cannot win by spelling.
var plainReleaseTag = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

// The flags are pointers so their absence is detectable: reading an
// omitted flag as false would fabricate a published release.
type listedRelease struct {
	TagName    string `json:"tag_name"`
	Draft      *bool  `json:"draft"`
	Prerelease *bool  `json:"prerelease"`
}

// PageURL spells listing page N's URL — the walk's own request
// target, exported so a caller's transport fixtures key the URL the
// walk requests.
func PageURL(page int) string {
	return fmt.Sprintf("%s?per_page=%d&page=%d", releasesAPI, perPage, page)
}

// LatestPublishedTag returns the tag of the repository's LATEST
// PUBLISHED release — the highest plain vX.Y.Z tag_name among the
// published releases — or "" when none carries one; fetch serves one
// listing page's bytes. The published listing — never the Git tags,
// and never the latest-release endpoint, whose order proves nothing
// about the semantic maximum — is the record. The walk assumes
// nothing about the listing's order: the best tag is tracked by
// version and returned after the final page. Comparison is
// golang.org/x/mod semver: numeric per component, never lexicographic
// (v0.10.0 outranks v0.9.0) and never through int (a component past
// int's range still compares). A null listing, an entry without the
// fields the selection reads, and a page still full at the bound are
// errors: a truncated or malformed listing cannot prove the latest.
func LatestPublishedTag(ctx context.Context, fetch func(ctx context.Context, rawURL string) ([]byte, error)) (string, error) {
	latest := ""
	for page := 1; page <= pagesBound; page++ {
		body, err := fetch(ctx, PageURL(page))
		if err != nil {
			return "", err
		}
		// The JSON literal null decodes into a nil slice without an
		// error and would end the walk early, so a nil slice is
		// refused too.
		var listed []listedRelease
		if err := json.Unmarshal(body, &listed); err != nil || listed == nil {
			return "", fmt.Errorf("the release listing page is not a JSON array")
		}
		for _, release := range listed {
			if release.TagName == "" || release.Draft == nil || release.Prerelease == nil {
				return "", fmt.Errorf("the release listing carries an entry without the fields the latest-release selection reads (tag_name, draft, prerelease)")
			}
			if *release.Draft || *release.Prerelease || !plainReleaseTag.MatchString(release.TagName) || !semver.IsValid(release.TagName) {
				continue
			}
			if latest == "" || semver.Compare(release.TagName, latest) > 0 {
				latest = release.TagName
			}
		}
		if len(listed) < perPage {
			return latest, nil
		}
	}
	return "", fmt.Errorf("the release listing is longer than %d pages of %d releases: a truncated listing cannot prove the latest", pagesBound, perPage)
}
