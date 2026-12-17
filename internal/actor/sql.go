package actor

import (
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/core"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/platform/sqlkit"
	"github.com/lao-tseu-is-alive/go-cloud-k8s-poc-2026/internal/rights"
)

// SQL fragments for the actor repository. Column projections are the single
// source of truth for pgx named scanning (columns map to `db` tags).
//
// Queries use pgx v5 named parameters (@name) bound through pgx.NamedArgs at the
// call sites, matching the document repository style.

const actorColumns = `
a.id, a.actor_kind, a.display_name, a.name_for_search, a.is_active, a.publication_code,
a.legal_name, a.organization_category_id, a.org_complement, a.is_ch_register, a.ch_register_ref,
a.salutation, a.last_name, a.first_name,
a.created_at, a.created_by, a.updated_at`

const insertActorSQL = `
INSERT INTO actor AS a (
    id, actor_kind, display_name, name_for_search, is_active, publication_code,
    legal_name, organization_category_id, org_complement, is_ch_register, ch_register_ref,
    salutation, last_name, first_name, created_by
) VALUES (
    @id, @actor_kind, @display_name, @name_for_search, @is_active, @publication_code,
    @legal_name, @organization_category_id, @org_complement, @is_ch_register, @ch_register_ref,
    @salutation, @last_name, @first_name, @created_by
)
RETURNING ` + actorColumns + `;`

const getActorSQL = `
SELECT ` + actorColumns + `
FROM actor a
WHERE a.id = @id;`

// updateActorSQL applies a partial update: each column is only replaced when its
// matching @set_* flag is true, otherwise the current value is kept via COALESCE
// on the flag. name_for_search is recomputed from the (possibly new) display_name.
const updateActorSQL = `
UPDATE actor a
SET display_name             = CASE WHEN @set_display_name THEN @display_name ELSE a.display_name END,
    name_for_search          = CASE WHEN @set_display_name THEN @name_for_search ELSE a.name_for_search END,
    is_active                = CASE WHEN @set_is_active THEN @is_active ELSE a.is_active END,
    publication_code         = CASE WHEN @set_publication_code THEN @publication_code ELSE a.publication_code END,
    legal_name               = CASE WHEN @set_legal_name THEN @legal_name ELSE a.legal_name END,
    organization_category_id = CASE WHEN @set_category THEN @organization_category_id ELSE a.organization_category_id END,
    org_complement           = CASE WHEN @set_org_complement THEN @org_complement ELSE a.org_complement END,
    is_ch_register           = CASE WHEN @set_is_ch_register THEN @is_ch_register ELSE a.is_ch_register END,
    ch_register_ref          = CASE WHEN @set_ch_register_ref THEN @ch_register_ref ELSE a.ch_register_ref END,
    salutation               = CASE WHEN @set_salutation THEN @salutation::smallint ELSE a.salutation END,
    last_name                = CASE WHEN @set_last_name THEN @last_name::text ELSE a.last_name END,
    first_name               = CASE WHEN @set_first_name THEN @first_name::text ELSE a.first_name END
WHERE a.id = @id
RETURNING ` + actorColumns + `;`

// actorKindSQL reads the kind of an actor (an update checks its fields against it).
const actorKindSQL = `SELECT actor_kind FROM actor WHERE id = @id;`

// --- actor_contact -----------------------------------------------------------

const contactColumns = `id, actor_id, contact_type, value, is_primary, label, created_at`

const insertContactSQL = `
INSERT INTO actor_contact (actor_id, contact_type, value, is_primary, label)
VALUES (@actor_id, @contact_type, @value, @is_primary, @label);`

const listContactsByActorsSQL = `
SELECT ` + contactColumns + `
FROM actor_contact
WHERE actor_id = ANY(@ids::uuid[]) AND ended_at IS NULL
ORDER BY actor_id, contact_type, created_at, id;`

// endContactsSQL ends replaced contacts (non-destructive replace, GLD-007).
const endContactsSQL = `
UPDATE actor_contact
SET ended_at = now(), ended_by = @operator_id
WHERE id = ANY(@ids::uuid[]) AND ended_at IS NULL;`

// --- organization_category ---------------------------------------------------

const categoryColumns = `id, code, label, is_active`

const getCategoryByCodeSQL = `
SELECT ` + categoryColumns + `
FROM organization_category
WHERE code = @code;`

const getCategoriesByIDsSQL = `
SELECT ` + categoryColumns + `
FROM organization_category
WHERE id = ANY(@ids::uuid[]);`

const listCategoriesSQL = `
SELECT ` + categoryColumns + `
FROM organization_category
WHERE (NOT @only_active OR is_active = true)
ORDER BY label, code;`

// --- search ------------------------------------------------------------------

// actorSortFields are the sortable columns of the actor list (GLD-055).
var actorSortFields = map[string]sqlkit.SortField{
	"my_activity":  core.MyActivitySortField("a.id"),
	"display_name": {Expr: "a.display_name"},
	"actor_kind":   {Expr: "a.actor_kind"},
	"is_active":    {Expr: "a.is_active"},
	"created_at":   {Expr: "a.created_at"},
	"category":     {Nullable: true, Expr: "oc.label", Join: "LEFT JOIN organization_category oc ON oc.id = a.organization_category_id"},
}

// defaultActorSort is the order of the actor list without order_by: by name.
var defaultActorSort = sqlkit.Sort{Field: "display_name"}

// searchActorsSQL performs accent-insensitive name search over the generated
// search_vector plus kind / category / status / creation filters. The query term
// is folded through immutable_unaccent (migration 0005) to match the
// accent-folded vector.
var searchActorsSQL = sqlkit.SortedQueries(actorSortFields, func(f sqlkit.SortField, desc bool) string {
	return sqlkit.CappedPageSQL(`
SELECT a.id AS id, `+f.Expr+` AS sort_key
FROM actor a
`+f.Join+`
`+core.MetadataLateralSQL("a.id")+`
WHERE (@query = '' OR `+sqlkit.TextMatchSQL("a.search_vector")+`)
  AND (@actor_kind = 0 OR a.actor_kind = @actor_kind)
  AND (@category_code = '' OR a.organization_category_id = (SELECT id FROM organization_category WHERE code = @category_code))
  AND (NOT @only_active OR a.is_active = true)
  AND (@include_deleted OR rm.deleted_at IS NULL)
  AND `+core.RecordFilterSQL("a")+`
  AND `+rights.ReadableSQL("a.id", "rm"), actorColumns, "actor", "a", f.Order(desc))
})

// --- address / actor_address ---------------------------------------------------

const insertAddressSQL = `
INSERT INTO address (street, house_number, address_line2, postal_code, locality, country_code, created_by)
VALUES (@street, @house_number, @address_line2, @postal_code, @locality, @country_code, @created_by)
RETURNING id;`

const insertActorAddressSQL = `
INSERT INTO actor_address (actor_id, address_id, address_type, is_principal, label, created_by)
VALUES (@actor_id, @address_id, @address_type, @is_principal, @label, @created_by);`

// endActorAddressesSQL ends replaced address links (non-destructive replace).
const endActorAddressesSQL = `
UPDATE actor_address
SET ended_at = now(), ended_by = @operator_id
WHERE id = ANY(@ids::uuid[]) AND ended_at IS NULL;`

const listAddressesByActorsSQL = `
SELECT aa.id, aa.actor_id, aa.address_id, aa.address_type, aa.is_principal, aa.label, aa.created_at,
       ad.street, ad.house_number, ad.address_line2, ad.postal_code, ad.locality, ad.country_code
FROM actor_address aa
JOIN address ad ON ad.id = aa.address_id
WHERE aa.actor_id = ANY(@ids::uuid[]) AND aa.ended_at IS NULL
ORDER BY aa.actor_id, aa.is_principal DESC, aa.created_at, aa.id;`

// --- organization_category administration (GLD-040) ---------------------------------------------

const insertOrganizationCategorySQL = `
INSERT INTO organization_category (code, label)
VALUES (@code, @label)
RETURNING ` + categoryColumns + `;`

const getOrganizationCategoryForUpdateSQL = `
SELECT ` + categoryColumns + `
FROM organization_category
WHERE code = @code
FOR UPDATE;`

// updateOrganizationCategorySQL replaces the fields given (NULL keeps the current value); the
// code is immutable.
const updateOrganizationCategorySQL = `
UPDATE organization_category
SET label = coalesce(@label::text, label),
    is_active = coalesce(@is_active::boolean, is_active)
WHERE code = @code
RETURNING ` + categoryColumns + `;`
