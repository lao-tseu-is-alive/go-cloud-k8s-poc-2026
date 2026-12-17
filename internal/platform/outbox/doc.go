// Package outbox delivers the transactional outbox (GLD-028, GLD-116): the
// events core writes in outbox_event with every audit event, in the same
// transaction, reach the registered consumers at least once, through a worker
// on every replica (SKIP LOCKED claims, a pg_notify wake-up, retries, given-up
// events kept for an administrator to replay). It knows no subject: core is
// the producer (it fills subject_kind), the consumers read the current state.
package outbox
