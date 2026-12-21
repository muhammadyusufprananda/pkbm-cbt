package attempts

import (
	"hash/fnv"
	"math/rand/v2"

	"github.com/google/uuid"
)

type OptionPayload struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// StudentQuestion intentionally omits any correct answer key or grading field.
type StudentQuestion struct {
	QuestionID uuid.UUID       `json:"question_id"`
	OrderNo    int             `json:"order_no"`
	Prompt     string          `json:"prompt"`
	MediaURL   *string         `json:"media_url"`
	Points     float64         `json:"points"`
	Options    []OptionPayload `json:"options"`
}

func ShuffleQuestionsAndOptions(seed int64, items []StudentQuestion, shuffleQuestions, shuffleOptions bool) []StudentQuestion {
	out := make([]StudentQuestion, len(items))
	for i, q := range items {
		optsCopy := make([]OptionPayload, len(q.Options))
		copy(optsCopy, q.Options)
		q.Options = optsCopy
		out[i] = q
	}

	if shuffleQuestions && len(out) > 1 {
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)^0x9e3779b97f4a7c15))
		rng.Shuffle(len(out), func(i, j int) {
			out[i], out[j] = out[j], out[i]
		})
		for i := range out {
			out[i].OrderNo = i + 1
		}
	}

	if shuffleOptions {
		for i := range out {
			if len(out[i].Options) <= 1 {
				continue
			}
			h := fnv.New64a()
			_, _ = h.Write(out[i].QuestionID[:])
			optRng := rand.New(rand.NewPCG(uint64(seed), h.Sum64()))
			opts := out[i].Options
			optRng.Shuffle(len(opts), func(a, b int) {
				opts[a], opts[b] = opts[b], opts[a]
			})
		}
	}

	return out
}
