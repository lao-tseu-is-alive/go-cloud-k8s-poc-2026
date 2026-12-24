package lettertemplate

import (
	"slices"
	"strings"
)

// Field is a value of a case a letter may hold. A list is written "trees[]"
// and its columns "trees[].name"; a list is never placed itself, its columns are.
type Field struct {
	// Code is the stable identifier, also the tag of the Word content control.
	Code string
	// Label is the name employees see, in French like the reference data.
	Label string
	// List is true for a list, whose columns follow it.
	List bool
	// Required refuses the letter when the case has no value for it; a list
	// without element only gives a notice.
	Required bool
	// Sample is an invented example.
	Sample string
}

// ListCode returns the list a column belongs to ("trees[]" for
// "trees[].name"), or "" for a field that is not a column.
func (f Field) ListCode() string { return listOf(f.Code) }

// listMark ends the code of a list.
const listMark = "[]"

// listOf is Field.ListCode of a code.
func listOf(code string) string {
	list, column, found := strings.Cut(code, listMark)
	if !found || column == "" {
		return ""
	}
	return list + listMark
}

// Codes of the fields read from the case and its surroundings.
const (
	fieldDate          = "letter.date"
	fieldAuthor        = "letter.author"
	fieldCaseTitle     = "case.title"
	fieldCaseReference = "case.reference"
	fieldCaseText      = "case.description"
	fieldCaseOpenedOn  = "case.opened_on"
	fieldThingNames    = "case.thing_names"
	fieldParcelNumbers = "case.parcel_numbers"

	prefixRequester = "requester."
	prefixOwner     = "owner."
	prefixManager   = "manager."

	partName       = "name"
	partAddress    = "address"
	partStreet     = "street"
	partComplement = "address_complement"
	partLocality   = "locality"
	partShortName  = "abbreviation"
	partEmail      = "email"

	listThings  = "things[]"
	listTrees   = "trees[]"
	listParcels = "parcels[]"

	columnNumber      = ".number"
	columnName        = ".name"
	columnType        = ".type"
	columnDescription = ".description"
	columnReference   = ".reference"
	columnParcel      = ".parcel_number"
	columnEgrid       = ".egrid"
)

// catalogue lists every field, in the order they are offered.
var catalogue = slices.Concat(
	[]Field{
		{Code: fieldDate, Label: "Date de la lettre", Required: true, Sample: "15 mars 2030"},
		{Code: fieldAuthor, Label: "Auteur de la lettre", Required: true, Sample: "Dominique Fictif"},
		{Code: fieldCaseTitle, Label: "Affaire : titre", Required: true, Sample: "Abattage d'un tilleul"},
		{Code: fieldCaseReference, Label: "Affaire : référence", Required: true, Sample: "900001"},
		{Code: fieldCaseText, Label: "Affaire : description", Sample: "Arbre dépérissant"},
		{Code: fieldCaseOpenedOn, Label: "Affaire : date d'ouverture", Required: true, Sample: "1er mars 2030"},
		{Code: fieldThingNames, Label: "Affaire : objets concernés", Required: true, Sample: "Parc des Mouettes"},
		{Code: fieldParcelNumbers, Label: "Affaire : numéros des parcelles", Required: true, Sample: "9999"},
	},
	actorFields(prefixRequester, "Requérant", "Camille Exemple"),
	actorFields(prefixOwner, "Propriétaire", "Commune de Goéland-sur-Lac"),
	[]Field{
		{Code: prefixManager + partName, Label: "Unité gestionnaire : nom", Required: true, Sample: "Service des parcs"},
		{Code: prefixManager + partShortName, Label: "Unité gestionnaire : sigle", Sample: "PARCS"},
		{Code: prefixManager + partEmail, Label: "Unité gestionnaire : e-mail", Sample: "parcs@example.org"},
	},
	thingFields(listTrees, "Arbres", "Tilleul à petites feuilles"),
	thingFields(listParcels, "Parcelles", "Parcelle 9999",
		Field{Code: columnParcel, Label: "numéro de parcelle", Required: true, Sample: "9999"},
		Field{Code: columnEgrid, Label: "EGRID", Sample: "CH000000000000"}),
	thingFields(listThings, "Objets", "Parc des Mouettes"),
)

// actorFields are the fields of an actor of the case.
func actorFields(prefix, label, sample string) []Field {
	return []Field{
		{Code: prefix + partName, Label: label + " : nom", Required: true, Sample: sample},
		{Code: prefix + partAddress, Label: label + " : adresse complète", Required: true, Sample: "Rue des Exemples 1\n1000 Goéland-sur-Lac"},
		{Code: prefix + partStreet, Label: label + " : rue et numéro", Required: true, Sample: "Rue des Exemples 1"},
		{Code: prefix + partComplement, Label: label + " : complément d'adresse", Sample: "p.a. Agence Exemple"},
		{Code: prefix + partLocality, Label: label + " : code postal et localité", Required: true, Sample: "1000 Goéland-sur-Lac"},
	}
}

// thingFields are a list of things and its columns, extra ones added at the end.
func thingFields(list, label, sample string, extra ...Field) []Field {
	columns := append([]Field{
		{Code: columnNumber, Label: "numéro d'ordre", Required: true, Sample: "1"},
		{Code: columnName, Label: "nom", Required: true, Sample: sample},
		{Code: columnType, Label: "type", Required: true, Sample: "Arbre"},
		{Code: columnDescription, Label: "description", Sample: "À l'entrée du parc"},
		{Code: columnReference, Label: "identifiant", Sample: "900101"},
	}, extra...)
	fields := []Field{{Code: list, Label: label, List: true}}
	for _, c := range columns {
		c.Code, c.Label = list+c.Code, label+" : "+c.Label
		fields = append(fields, c)
	}
	return fields
}

// Catalogue returns the fields a letter may hold.
func Catalogue() []Field { return slices.Clone(catalogue) }

// findField returns a field of the catalogue.
func findField(code string) (Field, bool) {
	i := slices.IndexFunc(catalogue, func(f Field) bool { return f.Code == code })
	if i < 0 {
		return Field{}, false
	}
	return catalogue[i], true
}

// isField reports whether a tag is the code of a field that can be placed.
func isField(tag string) bool {
	f, ok := findField(tag)
	return ok && !f.List
}
