// Package subdivision holds ISO 3166-2 country subdivisions (states, provinces, counties
// and the like) and finds them by code or by name in any language. The data comes from
// Unicode CLDR.
package subdivision

//go:generate sh -c "go run ./internal/cldrgen -release release-49 > subdivisions.tsv"

import (
	_ "embed"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

//go:embed subdivisions.tsv
var subdivisionsTSV string

// Subdivision is an ISO 3166-2 country subdivision.
type Subdivision struct {
	// Code is the full ISO 3166-2 code, such as "US-FL".
	Code string
	// Name is the English name, such as "Florida".
	Name string
}

// Country returns the ISO 3166-1 alpha-2 code of the subdivision's country: "US" for
// "US-FL".
func (s Subdivision) Country() string {
	country, _, _ := strings.Cut(s.Code, "-")
	return country
}

// LocalCode returns the code within its country: "FL" for "US-FL".
func (s Subdivision) LocalCode() string {
	_, local, _ := strings.Cut(s.Code, "-")
	return local
}

type countryIndex struct {
	list   []Subdivision
	byCode map[string]int
	// byName maps a folded name or alias to its subdivision, or to -1 when the name
	// belongs to more than one.
	byName map[string]int
}

// Name tiers, in the order a name is matched: a name in an earlier tier hides the same
// name in a later one.
const (
	tierEnglish = iota // English names and aliases
	tierNative         // names in the country's official languages
	tierOther          // names in other languages
	tiers
)

var (
	loadOnce  sync.Once
	byCountry map[string]*countryIndex
)

func load() {
	byCountry = map[string]*countryIndex{}
	// names[country][tier] maps a folded name to its subdivision, or to -1.
	names := map[string]*[tiers * 2]map[string]int{}
	addName := func(country string, tier int, name string, i int) {
		t := names[country]
		if t == nil {
			t = new([tiers * 2]map[string]int)
			names[country] = t
		}
		set := func(tier int, key string) {
			if key == "" {
				return
			}
			if t[tier] == nil {
				t[tier] = map[string]int{}
			}
			if prev, seen := t[tier][key]; seen && prev != i {
				t[tier][key] = -1
				return
			}
			t[tier][key] = i
		}
		set(tier, fold(name))
		// The name without its designator, such as "Cork" for "County Cork", is matched
		// after every full name.
		if bare := stripDesignator(name); bare != name {
			set(tiers+tier, fold(bare))
		}
	}
	add := func(code, name string, native, other []string) {
		country, local, ok := strings.Cut(code, "-")
		if !ok {
			return
		}
		idx := byCountry[country]
		if idx == nil {
			idx = &countryIndex{byCode: map[string]int{}}
			byCountry[country] = idx
		}
		if _, dup := idx.byCode[fold(local)]; dup {
			return
		}
		i := len(idx.list)
		idx.byCode[fold(local)] = i
		idx.byCode[fold(code)] = i
		idx.list = append(idx.list, Subdivision{Code: code, Name: name})
		addName(country, tierEnglish, name, i)
		for _, n := range native {
			addName(country, tierNative, n, i)
		}
		for _, n := range other {
			addName(country, tierOther, n, i)
		}
	}
	for _, line := range strings.Split(subdivisionsTSV, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		for len(f) < 4 {
			f = append(f, "")
		}
		add(f[0], f[1], splitNames(f[2]), splitNames(f[3]))
	}
	for _, s := range extra {
		add(s.Code, s.Name, nil, nil)
	}
	for code, aliasNames := range aliases {
		country, _, _ := strings.Cut(code, "-")
		if idx := byCountry[country]; idx != nil {
			if i, ok := idx.byCode[fold(code)]; ok {
				for _, n := range aliasNames {
					addName(country, tierEnglish, n, i)
				}
			}
		}
	}
	for country, idx := range byCountry {
		idx.byName = map[string]int{}
		for _, tier := range names[country] {
			for key, i := range tier {
				if _, taken := idx.byName[key]; !taken {
					idx.byName[key] = i
				}
			}
		}
	}
}

func splitNames(field string) []string {
	if field == "" {
		return nil
	}
	return strings.Split(field, "|")
}

// List returns the subdivisions of a country, by its ISO 3166-1 alpha-2 code,
// case-insensitive.
func List(country string) []Subdivision {
	loadOnce.Do(load)
	if idx := byCountry[strings.ToUpper(strings.TrimSpace(country))]; idx != nil {
		return append([]Subdivision(nil), idx.list...)
	}
	return nil
}

// Lookup finds a country's subdivision by its local code ("FL"), full code ("US-FL") or
// name, ignoring case, accents, spacing and punctuation, so "Québec", "quebec" and "QC"
// all find Quebec. A name is the English name ("Bavaria"), a name in any language CLDR
// has ("Bayern", "Bavière", "バイエルン"), or one of those without a designator such as
// "County" or "Provincia de" ("Cork" and "Co. Cork" for "County Cork").
//
// A code is matched first, then English names, names in the country's official
// languages, names in other languages, and names without their designator, in that
// order; within one of those, a name that more than one of the country's subdivisions
// share finds none. The country is an ISO 3166-1 alpha-2 code, case-insensitive.
func Lookup(country, codeOrName string) (Subdivision, bool) {
	loadOnce.Do(load)
	idx := byCountry[strings.ToUpper(strings.TrimSpace(country))]
	key := fold(codeOrName)
	if idx == nil || key == "" {
		return Subdivision{}, false
	}
	if i, ok := idx.byCode[key]; ok {
		return idx.list[i], true
	}
	if i, ok := idx.byName[key]; ok {
		return idx.at(i)
	}
	if i, ok := idx.byName[fold(stripDesignator(codeOrName))]; ok {
		return idx.at(i)
	}
	return Subdivision{}, false
}

func (idx *countryIndex) at(i int) (Subdivision, bool) {
	if i < 0 {
		return Subdivision{}, false
	}
	return idx.list[i], true
}

// fold reduces a code or name to lower-case letters and digits, without accents.
func fold(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}
