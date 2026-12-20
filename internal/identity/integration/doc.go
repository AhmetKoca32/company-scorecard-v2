// Package integration holds end-to-end tests of the identity module over real HTTP and PostgreSQL.
// It sits outside the http layer on purpose: the architecture rules let http call only app, and
// these tests must build the whole stack.
package integration
