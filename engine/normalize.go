package engine

import (
	"slices"

	"github.com/metatube-community/metatube-sdk-go/common/normalizer"
	"github.com/metatube-community/metatube-sdk-go/model"
	mt "github.com/metatube-community/metatube-sdk-go/provider"
)

// normalizeActorNameWith selects the most recognized stage name from
// the given name and aliases. All candidates are format-normalized
// (see common/normalizer) first, then the standard name is picked by
// the following rules, in order:
//
//  1. a candidate that a CanonicalNameResolver (the gfriends database)
//     recognizes wins — the resolver's canonical form is the standard name;
//  2. otherwise, a Japanese-script alias is preferred over a
//     Latin-only name (Japanese names are the de-facto standard in
//     this industry);
//  3. otherwise, the original name is kept.
//
// The replaced name is never lost: all remaining candidates are
// returned as aliases (the original name first), deduplicated.
func normalizeActorNameWith(resolvers []mt.CanonicalNameResolver, name string, aliases []string) (string, []string) {
	candidates := make([]string, 0, len(aliases)+1)
	for _, candidate := range append([]string{name}, aliases...) {
		if c := normalizer.NormalizeName(candidate); c != "" {
			candidates = append(candidates, c)
		}
	}
	if len(candidates) == 0 {
		return "", aliases
	}
	pick := candidates[0]
	if canonical, ok := resolveCanonicalNameWith(resolvers, candidates); ok {
		pick = canonical
	} else if !normalizer.ContainsJapanese(pick) {
		for _, candidate := range candidates[1:] {
			if normalizer.ContainsJapanese(candidate) {
				pick = candidate
				break
			}
		}
	}
	normalizedAliases := make([]string, 0, len(candidates)-1)
	for _, candidate := range candidates {
		if candidate != pick && !slices.Contains(normalizedAliases, candidate) {
			normalizedAliases = append(normalizedAliases, candidate)
		}
	}
	return pick, normalizedAliases
}

func resolveCanonicalNameWith(resolvers []mt.CanonicalNameResolver, candidates []string) (string, bool) {
	for _, candidate := range candidates {
		for _, resolver := range resolvers {
			if canonical, ok := resolver.ResolveCanonicalName(candidate); ok {
				return canonical, true
			}
		}
	}
	return "", false
}

// actorNameResolvers returns all registered actor providers that can
// resolve canonical stage names (currently gfriends only).
func (e *Engine) actorNameResolvers() []mt.CanonicalNameResolver {
	var resolvers []mt.CanonicalNameResolver
	for _, provider := range e.actorProviders.Iterator() {
		if resolver, ok := provider.(mt.CanonicalNameResolver); ok {
			resolvers = append(resolvers, resolver)
		}
	}
	return resolvers
}

// normalizeActorInfo normalizes info.Name/aliases in place.
// It is a no-op unless actor name normalization is enabled.
func (e *Engine) normalizeActorInfo(info *model.ActorInfo) {
	if !e.normalizeActorName {
		return
	}
	e.NormalizeActorInfo(info)
}

// normalizeActorSearchResult normalizes result.Name/aliases in place.
// It is a no-op unless actor name normalization is enabled.
func (e *Engine) normalizeActorSearchResult(result *model.ActorSearchResult) {
	if !e.normalizeActorName {
		return
	}
	e.NormalizeActorSearchResult(result)
}

// IsActorNameNormalizationEnabled reports whether the engine-wide
// actor name normalization flag (-actor-name-normalization) is enabled.
func (e *Engine) IsActorNameNormalizationEnabled() bool {
	return e.normalizeActorName
}

// NormalizeActorInfo normalizes info.Name/aliases in place,
// regardless of the engine-wide flag. It is safe for concurrent use
// and idempotent (normalizing an already-normalized info is a no-op).
// Callers (e.g. route handlers) use this to apply per-request
// normalization via the is_actor_name_normalization query parameter.
func (e *Engine) NormalizeActorInfo(info *model.ActorInfo) {
	if info == nil {
		return
	}
	info.Name, info.Aliases = normalizeActorNameWith(e.actorNameResolvers(), info.Name, info.Aliases)
}

// NormalizeActorSearchResult normalizes result.Name/aliases in place,
// regardless of the engine-wide flag. It is safe for concurrent use
// and idempotent (normalizing an already-normalized result is a no-op).
// Callers (e.g. route handlers) use this to apply per-request
// normalization via the is_actor_name_normalization query parameter.
func (e *Engine) NormalizeActorSearchResult(result *model.ActorSearchResult) {
	if result == nil {
		return
	}
	result.Name, result.Aliases = normalizeActorNameWith(e.actorNameResolvers(), result.Name, result.Aliases)
}
