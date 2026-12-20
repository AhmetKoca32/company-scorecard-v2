//go:build integration

package pg

import (
	"testing"
)

// CreateTenantFixture creates fx_items, a tenant-owned table that exists only in tests (spec 0003:
// no business table is added to the production schema). It carries the same policy expression the
// production tables use, public.app_tenant_id(), and gives the runtime role every privilege, so
// what it proves about row-level security is the policy and not a missing grant. Run it after the
// migrations (the function comes from migration 0002).
func (i *Instance) CreateTenantFixture(t *testing.T) {
	t.Helper()
	i.adminExec(t, t.Context(), `
		create table fx_items (id uuid primary key, organization_id uuid not null, label text not null);
		alter table fx_items enable row level security;
		create policy fx_tenant on fx_items
		  using (organization_id = public.app_tenant_id())
		  with check (organization_id = public.app_tenant_id());
		grant select, insert, update, delete on fx_items to `+appRole)
}
