// Package sqlkit is the SQL toolkit of the domains (GLD-116): the Querier and
// transaction helpers, the translation of PostgreSQL errors, capped and windowed
// pages with their page tokens, sorting by a whitelist of fields, prefix text
// search, date range filters and batch loading by ids. It knows no table of the
// domain: the queries it builds name only what their callers pass, apart from
// the immutable_unaccent function of the schema (TextMatchSQL).
package sqlkit
