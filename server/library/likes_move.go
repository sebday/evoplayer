package library

import (
	"encoding/json"
	"errors"
	"os"
)

// MoveLike rewrites a like from one file path to another.
// It reports whether dest is liked once the rewrite finishes.
func MoveLike(env Env, from, dest string) (bool, error) {
	if env.LikesFile == "" || from == "" || dest == "" {
		return false, nil
	}
	raw, err := os.ReadFile(env.LikesFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	likes := map[string]json.RawMessage{}
	if len(raw) > 0 && json.Unmarshal(raw, &likes) != nil {
		return false, nil
	}
	if from == dest {
		_, ok := likes[dest]
		return ok, nil
	}
	meta, ok := likes[from]
	if !ok {
		_, has := likes[dest]
		return has, nil
	}
	delete(likes, from)
	if _, exists := likes[dest]; !exists {
		likes[dest] = meta
	}
	if err := writeJSONAtomic(env.LikesFile, likes); err != nil {
		return false, err
	}
	InvalidateLikesCache(env.LikesFile)
	return true, nil
}
