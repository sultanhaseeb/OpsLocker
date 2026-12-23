package vault

import (
	"errors"
	"slices"
	"strings"
)

const (
	maxTags    = 12 // for each item
	maxTagName = 24
)

// cleanTags checks the tags that the user typed. A tag that another item already
// has keeps the spelling from there, so "zurich" and "Zurich" are one tag.
func (b *body) cleanTags(tags []string, id string) ([]string, error) {
	var out []string
	same := func(tag string) func(string) bool {
		return func(t string) bool { return strings.EqualFold(t, tag) }
	}
	for _, t := range tags {
		t, err := CleanName(t, maxTagName)
		if err != nil {
			return nil, errors.New("a tag needs 1 to 24 letters, numbers or symbols")
		}
		for _, it := range b.Items {
			if i := slices.IndexFunc(it.Tags, same(t)); i >= 0 && it.ID != id {
				t = it.Tags[i]
				break
			}
		}
		if !slices.ContainsFunc(out, same(t)) {
			out = append(out, t)
		}
	}
	if len(out) > maxTags {
		return nil, errors.New("use at most 12 tags")
	}
	return out, nil
}
