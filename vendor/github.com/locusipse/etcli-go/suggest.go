package etcli

// editDistance is the Levenshtein distance between a and b, counted in
// bytes as etcli-zig counts it.
func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 0; i < len(a); i++ {
		current[0] = i + 1
		for j := 0; j < len(b); j++ {
			cost := 1
			if a[i] == b[j] {
				cost = 0
			}
			current[j+1] = min(previous[j+1]+1, current[j]+1, previous[j]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

// maxSuggestionDistance is the largest edit distance that still suggests a
// candidate, as in etcli-zig.
const maxSuggestionDistance = 2

// suggester picks the candidate nearest to a token: at most
// maxSuggestionDistance edits away, and the first of those at the least
// distance.
type suggester struct {
	token string
	best  string
	score int
	found bool
}

func newSuggester(token string) *suggester {
	return &suggester{token: token, score: maxSuggestionDistance + 1}
}

// offer considers one candidate.
func (s *suggester) offer(candidate string) {
	if d := editDistance(s.token, candidate); d < s.score {
		s.best, s.score, s.found = candidate, d, true
	}
}

// result returns the chosen candidate, or "" when none is near enough.
func (s *suggester) result() string {
	if !s.found {
		return ""
	}
	return s.best
}

// suggestCommand names the child of cmd nearest to token, aliases included.
func suggestCommand(cmd *Cmd, token string) string {
	s := newSuggester(token)
	for i := range cmd.Cmds {
		c := &cmd.Cmds[i]
		s.offer(c.Name)
		for _, alias := range c.Aliases {
			s.offer(alias)
		}
	}
	return s.result()
}

// suggestFlag names the flag nearest to token, comparing the text before an
// equals sign against each long name, alias and -x form.
func suggestFlag(flags []Flag, token string) string {
	name := token
	for i := 0; i < len(token); i++ {
		if token[i] == '=' {
			name = token[:i]
			break
		}
	}
	s := newSuggester(name)
	for i := range flags {
		f := &flags[i]
		s.offer(f.Long)
		for _, alias := range f.Aliases {
			s.offer(alias)
		}
		if f.Short != 0 {
			s.offer("-" + string(f.Short))
		}
	}
	return s.result()
}

// nearestChoice names the choice nearest to raw.
func nearestChoice(choices []string, raw string) string {
	s := newSuggester(raw)
	for _, c := range choices {
		s.offer(c)
	}
	return s.result()
}
