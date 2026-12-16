// Package dbrun starts a process on its PostgreSQL database (GLD-114): the
// connection string from DATABASE_URL or the DB_* variables, the verified
// transport rule (GLD-108), the pgx pool and the bounded wait for a database
// that is not accepting connections yet. The schema itself (migrations, the
// check of a process that never migrates) belongs to the core module.
package dbrun
