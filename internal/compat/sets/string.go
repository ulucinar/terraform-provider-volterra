// Package sets contains the string-set type required by generated provider
// registration code.
package sets

// String is a set of strings.
type String map[string]struct{}

// NewString returns a set containing values.
func NewString(values ...string) String {
	set := make(String, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

// Has reports whether value belongs to the set.
func (s String) Has(value string) bool {
	_, ok := s[value]
	return ok
}
