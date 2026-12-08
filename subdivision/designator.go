package subdivision

import (
	"strings"
	"unicode"
)

// designators are words naming a kind of subdivision, folded, in the languages whose
// names CLDR most often gives with one: "Provincia de Madrid", "County Cork",
// "województwo mazowieckie", "Stockholms län".
var designators = setOf(
	// province
	"province", "provincia", "provinz", "provincie", "provins", "provinsen", "provincija",
	"prowincja", "provinca", "provinsi", "probintzia", "provincial", "provinciale",
	// region
	"region", "regione", "regiao", "regio", "regiune", "regija", "regionen",
	// county
	"county", "co", "contae", "comte", "condado", "contea", "comtat", "hrabstwo",
	"comitatul", "megye", "lan", "fylke", "maakond", "zupanija", "judetul", "judet",
	"swydd", "sir", "shire",
	// district
	"district", "distrito", "distretto", "distrikt", "districte", "dystrykt", "bezirk",
	"kreis", "landkreis", "okres", "okrug", "rayon", "raion",
	// voivodeship
	"voivodeship", "wojewodztwo", "woiwodschaft", "voivodato", "voivodie", "vojvodstvo",
	"vojvodstvi", "vaivadija", "vojevodiste",
	// autonomous community, community
	"autonomous", "community", "comunidad", "comunidade", "comunitat", "communaute",
	"gemeinschaft", "autonome", "autonoma", "autonomo", "erkidegoa",
	// canton, state, land
	"canton", "kanton", "cantone", "state", "estado", "stato", "etat", "bundesland",
	"freistaat",
	// department, prefecture, governorate, oblast, municipality, city
	"department", "departement", "departamento", "dipartimento", "prefecture",
	"governorate", "oblast", "oblasti", "municipality", "municipio", "comune",
	"commune", "gemeinde", "city", "ciudad", "citta", "ville", "stadt", "kraj",
)

// connectors join a designator to the name: "Provincia de Madrid", "City of London".
var connectors = setOf("of", "the", "de", "del", "della", "di", "du", "des", "la",
	"le", "da", "do", "dos", "das", "y", "and", "et", "a")

func setOf(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// stripDesignator returns a name without the designator words at its start or end, and
// without a closing parenthesis: "Madrid" for "Provincia de Madrid", "Cork" for
// "Co. Cork" or "Cork (hrabstwo)", "mazowieckie" for "województwo mazowieckie". A name
// with no designator, or with nothing but designators, is returned as it is.
func stripDesignator(name string) string {
	name = strings.TrimSpace(name)
	if open := strings.LastIndex(name, "("); open > 0 && strings.HasSuffix(name, ")") {
		name = strings.TrimSpace(name[:open])
	}
	words := strings.FieldsFunc(name, func(r rune) bool {
		return unicode.IsSpace(r) || r == ','
	})
	start, end := 0, len(words)
	// The leading words: designators, connectors after a designator, and an elided
	// connector on the first word of the name, as in "Província d’Anvers".
	for stripped := false; start < end; start++ {
		w := fold(words[start])
		if designators[w] {
			stripped = true
			continue
		}
		if stripped && connectors[w] {
			continue
		}
		if stripped {
			if _, rest, ok := cutElision(words[start]); ok {
				words[start] = rest
			}
		}
		break
	}
	for end > start+1 && designators[fold(words[end-1])] {
		end--
	}
	if start == end {
		return name
	}
	return strings.Join(words[start:end], " ")
}

// cutElision splits an elided connector off a word: "d’" and "Anvers" from "d’Anvers".
func cutElision(word string) (prefix, rest string, ok bool) {
	for _, apos := range []string{"’", "'"} {
		if p, r, found := strings.Cut(word, apos); found && len([]rune(p)) == 1 && r != "" {
			return p + apos, r, true
		}
	}
	return "", word, false
}
