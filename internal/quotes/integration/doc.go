// Package integration holds end-to-end tests of customers and quotes over real HTTP and PostgreSQL,
// with the scorecard that shows their total. It sits outside the http layer on purpose: the
// architecture rules let http call only app, and these tests must build the whole stack.
package integration
