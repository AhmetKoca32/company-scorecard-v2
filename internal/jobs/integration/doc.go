// Package integration holds end-to-end tests of jobs over real HTTP and PostgreSQL, together with the
// quotes they come from and the scorecard. It sits outside the http layer on purpose: the architecture
// rules let http call only app, and these tests must build the whole stack.
package integration
