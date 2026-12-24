package lettertemplate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/apperr"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// maxThings bounds the things a letter lists.
const maxThings = 500

// thingTypeTree is the type of the things in the list trees[].
const thingTypeTree = "TREE"

// caseRow is the case of a letter and its author.
type caseRow struct {
	// CaseTypeID is compared with the template's.
	CaseTypeID uuid.UUID `db:"case_type_id"`
	// Title is the title of the case.
	Title string `db:"title"`
	// Reference is its business reference, empty without one.
	Reference string `db:"reference"`
	// Description is its description.
	Description string `db:"description"`
	// OpenedAt is its opening time.
	OpenedAt time.Time `db:"opened_at"`
	// Author is the display name of the operator.
	Author string `db:"author"`
}

// actorRow is the actor holding a role on the case.
type actorRow struct {
	// ID is the actor.
	ID uuid.UUID `db:"id"`
	// Name is its display name.
	Name string `db:"name"`
	// Candidates counts the readable actors holding the role.
	Candidates int64 `db:"candidates"`
	// Street is the street of its principal address.
	Street string `db:"street"`
	// HouseNumber is the number in the street.
	HouseNumber string `db:"house_number"`
	// Complement is the second address line.
	Complement string `db:"complement"`
	// PostalCode is the postal code.
	PostalCode string `db:"postal_code"`
	// Locality is the locality.
	Locality string `db:"locality"`
	// CountryCode is the ISO country code.
	CountryCode string `db:"country_code"`
}

// unitRow is the unit managing the case.
type unitRow struct {
	// ID is the unit.
	ID uuid.UUID `db:"id"`
	// Name is its label.
	Name string `db:"name"`
	// Abbreviation is its short name.
	Abbreviation string `db:"abbreviation"`
	// Email is its address.
	Email string `db:"email"`
	// Candidates counts the readable managing units.
	Candidates int64 `db:"candidates"`
}

// thingRow is a thing the case concerns.
type thingRow struct {
	// ID is the thing.
	ID uuid.UUID `db:"id"`
	// Name is its name.
	Name string `db:"name"`
	// TypeCode is the code of its type.
	TypeCode string `db:"type_code"`
	// TypeLabel is the label of its type.
	TypeLabel string `db:"type_label"`
	// Description is its description.
	Description string `db:"description"`
	// Reference is its external identifier.
	Reference string `db:"reference"`
	// ParcelNumber is the number of a parcel, empty for another thing.
	ParcelNumber string `db:"parcel_number"`
	// Egrid is the federal identifier of a parcel.
	Egrid string `db:"egrid"`
}

// collector reads the values of one letter, only those its fields need: each
// actor, unit or thing read is recorded in the access log of the operator, who
// never gets one it may not read. A letter using any field of the things reads
// all those of the case, whatever their type.
type collector struct {
	tx       pgx.Tx
	viewer   rights.Viewer
	caseID   uuid.UUID
	template *Template
	now      time.Time
	values   Values
	// refused is why the case cannot have this letter; nothing more is read.
	// It is not an error of the transaction, which keeps the log of the reads.
	refused error
}

// collect reads the values of the fields of a template, until a refusal.
func collect(ctx context.Context, tx pgx.Tx, in GenerateInput, t *Template, now time.Time) (*collector, error) {
	viewer, err := rights.ViewerTx(ctx, tx, in.OperatorID)
	if err != nil {
		return nil, err
	}
	c := &collector{tx: tx, viewer: viewer, caseID: in.CaseID, template: t, now: now,
		values: Values{Texts: map[string]string{}, Lists: map[string][]map[string]string{}}}
	for _, read := range []func(context.Context) error{c.readCase, c.readActors, c.readUnit, c.readThings} {
		if err := read(ctx); err != nil {
			return nil, err
		}
		if c.refused != nil {
			break
		}
	}
	return c, nil
}

// needs reports whether a field of the letter starts with one of the prefixes.
func (c *collector) needs(prefixes ...string) bool {
	return slices.ContainsFunc(c.template.Current.FieldCodes, func(code string) bool {
		return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(code, prefix) })
	})
}

// row reads the only row of a query; none is a nil row.
func row[T any](ctx context.Context, c *collector, query string, args pgx.NamedArgs) (*T, error) {
	args["case_id"] = c.caseID
	rows, err := c.tx.Query(ctx, query, c.viewer.AddTo(args))
	if err != nil {
		return nil, fmt.Errorf("letter values: %w", err)
	}
	value, err := pgx.CollectExactlyOneRow(rows, pgx.RowToAddrOfStructByName[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("letter values: %w", err)
	}
	return value, nil
}

// logRead records the read of a subject used by the letter.
func (c *collector) logRead(ctx context.Context, id uuid.UUID) error {
	_, err := rights.AuditedAccessTx(ctx, c.tx, c.viewer.UserID, id, rights.LevelRead, rights.AccessRead)
	return err
}

// readCase reads the case, always needed for its type, which must be the
// template's.
func (c *collector) readCase(ctx context.Context) error {
	k, err := row[caseRow](ctx, c, caseValuesSQL, pgx.NamedArgs{"operator_id": c.viewer.UserID})
	if err != nil {
		return err
	}
	if k == nil {
		return fmt.Errorf("%w: case %s", apperr.ErrNotFound, c.caseID)
	}
	if k.CaseTypeID != c.template.CaseTypeID {
		c.refused = fmt.Errorf("%w: the template %q is for the cases of type %s", apperr.ErrInvalidInput, c.template.Name, c.template.CaseTypeCode)
	}
	c.values.Texts[fieldDate] = frenchDate(c.now)
	c.values.Texts[fieldAuthor] = k.Author
	c.values.Texts[fieldCaseTitle] = k.Title
	c.values.Texts[fieldCaseReference] = k.Reference
	c.values.Texts[fieldCaseText] = k.Description
	c.values.Texts[fieldCaseOpenedOn] = frenchDate(k.OpenedAt)
	return c.logRead(ctx, c.caseID)
}

// readActors reads the requester and the owner.
func (c *collector) readActors(ctx context.Context) error {
	for prefix, role := range map[string]string{prefixRequester: "CASE_HAS_ACTOR_REQUESTER", prefixOwner: "CASE_HAS_ACTOR_OWNER"} {
		if !c.needs(prefix) {
			continue
		}
		a, err := row[actorRow](ctx, c, actorValuesSQL, pgx.NamedArgs{"role": role})
		if err != nil {
			return err
		}
		if a == nil {
			continue
		}
		if err := c.logRead(ctx, a.ID); err != nil {
			return err
		}
		c.set(prefix, a.Candidates, actorTexts(a))
	}
	return nil
}

// actorTexts are the values of an actor, by the end of their field code.
func actorTexts(a *actorRow) map[string]string {
	street := strings.TrimSpace(a.Street + " " + a.HouseNumber)
	locality := strings.TrimSpace(a.PostalCode + " " + a.Locality)
	if locality != "" && a.CountryCode != "" && a.CountryCode != "CH" {
		locality = a.CountryCode + "-" + locality
	}
	lines := slices.DeleteFunc([]string{a.Complement, street, locality}, func(l string) bool { return l == "" })
	return map[string]string{
		partName: a.Name, partAddress: strings.Join(lines, "\n"), partStreet: street, partComplement: a.Complement, partLocality: locality,
	}
}

// readUnit reads the managing unit.
func (c *collector) readUnit(ctx context.Context) error {
	if !c.needs(prefixManager) {
		return nil
	}
	u, err := row[unitRow](ctx, c, unitValuesSQL, pgx.NamedArgs{})
	if err != nil || u == nil {
		return err
	}
	if err := c.logRead(ctx, u.ID); err != nil {
		return err
	}
	c.set(prefixManager, u.Candidates, map[string]string{partName: u.Name, partShortName: u.Abbreviation, partEmail: u.Email})
	return nil
}

// set stores values under a prefix and notes when others were possible.
func (c *collector) set(prefix string, candidates int64, texts map[string]string) {
	for part, text := range texts {
		c.values.Texts[prefix+part] = text
		if candidates > 1 {
			c.values.Several = append(c.values.Several, prefix+part)
		}
	}
}

// readThings reads the things the case concerns into the lists and the two
// fields joining their names and parcel numbers.
func (c *collector) readThings(ctx context.Context) error {
	if !c.needs(listThings, listTrees, listParcels, fieldThingNames, fieldParcelNumbers) {
		return nil
	}
	rows, err := c.tx.Query(ctx, thingValuesSQL, c.viewer.AddTo(pgx.NamedArgs{"case_id": c.caseID, "limit": maxThings + 1}))
	if err != nil {
		return fmt.Errorf("letter values: %w", err)
	}
	things, err := pgx.CollectRows(rows, pgx.RowToAddrOfStructByName[thingRow])
	if err != nil {
		return fmt.Errorf("letter values: %w", err)
	}
	if len(things) > maxThings {
		c.refused = fmt.Errorf("%w: a letter lists at most %d things", apperr.ErrInvalidState, maxThings)
		return nil
	}
	var names, parcels []string
	for _, t := range things {
		if err := c.logRead(ctx, t.ID); err != nil {
			return err
		}
		names = append(names, t.Name)
		c.addThing(listThings, t)
		if t.TypeCode == thingTypeTree {
			c.addThing(listTrees, t)
		}
		if t.ParcelNumber != "" {
			parcels = append(parcels, t.ParcelNumber)
			c.addThing(listParcels, t)
		}
	}
	c.values.Texts[fieldThingNames] = strings.Join(names, ", ")
	c.values.Texts[fieldParcelNumbers] = strings.Join(parcels, ", ")
	return nil
}

// addThing adds a thing at the end of a list.
func (c *collector) addThing(list string, t *thingRow) {
	c.values.Lists[list] = append(c.values.Lists[list], map[string]string{
		list + columnNumber: strconv.Itoa(len(c.values.Lists[list]) + 1), list + columnName: t.Name, list + columnType: t.TypeLabel,
		list + columnDescription: t.Description, list + columnReference: t.Reference,
		list + columnParcel: t.ParcelNumber, list + columnEgrid: t.Egrid,
	})
}

var (
	frenchMonths = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

	// zurich is the time zone of the dates of a letter.
	zurich = func() *time.Location {
		loc, err := time.LoadLocation("Europe/Zurich")
		if err != nil {
			return time.FixedZone("CET", 3600)
		}
		return loc
	}()
)

// frenchDate writes a day as a French letter does: "1er mars 2030".
func frenchDate(t time.Time) string {
	t = t.In(zurich)
	day := strconv.Itoa(t.Day())
	if t.Day() == 1 {
		day = "1er"
	}
	return fmt.Sprintf("%s %s %d", day, frenchMonths[t.Month()-1], t.Year())
}

// readValues reads the values of a letter in one transaction, kept even when
// the letter is then refused: the reads happened, and are logged (but the
// things of a case with too many of them, none of which is used).
func (s *Service) readValues(ctx context.Context, in GenerateInput, t *Template) (Values, error) {
	var c *collector
	err := sqlkit.InTx(ctx, s.pool, "read letter values", func(tx pgx.Tx) error {
		if err := checkCase(ctx, tx, in); err != nil {
			return err
		}
		var err error
		c, err = collect(ctx, tx, in, t, time.Now())
		return err
	})
	if err != nil {
		return Values{}, err
	}
	return c.values, c.refused
}
