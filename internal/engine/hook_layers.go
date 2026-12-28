package engine

import (
	"fmt"
	"slices"
	"strings"
)

// mergeConfigLayer merges one config layer over the earlier ones. It is
// MergeMap, except that `hooks` lists combine instead of replacing each other.
func mergeConfigLayer(dst, src map[string]any) {
	earlier, _ := dst["hooks"].(map[string]any)
	later, _ := src["hooks"].(map[string]any)
	for event, value := range later {
		before, hadList := earlier[event].([]any)
		after, isList := value.([]any)
		if hadList && isList {
			later[event] = combineHookSteps(before, after, rawHookName, func(any) (any, bool) { return nil, false })
		}
	}
	MergeMap(dst, src)
}

func rawHookName(step any) string {
	fields, _ := step.(map[string]any)
	if fields["name"] == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(fields["name"]))
}

// combineHookSteps applies one later layer's steps to the earlier ones. A named
// step takes the place of the first earlier step with that name and removes the
// others; everything else is appended. Steps of one layer never replace each
// other. superseded says what stays in place of a replaced step, if anything.
func combineHookSteps[T any](earlier, later []T, name func(T) string, superseded func(T) (T, bool)) []T {
	out := slices.Clone(earlier)
	var appended []T
	placed := map[string]bool{}
	for _, step := range later {
		label := name(step)
		matches := func(old T) bool { return name(old) == label }
		if label == "" || placed[label] || !slices.ContainsFunc(out, matches) {
			appended = append(appended, step)
			continue
		}
		placed[label] = true
		next := make([]T, 0, len(out))
		inserted := false
		for _, old := range out {
			if !matches(old) {
				next = append(next, old)
				continue
			}
			if kept, ok := superseded(old); ok {
				next = append(next, kept)
			}
			if !inserted {
				next = append(next, step)
				inserted = true
			}
		}
		out = next
	}
	return append(out, appended...)
}
