//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/identity/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// missingID is a well-formed id nobody has.
const missingID = "0190a0b0-9999-7000-8000-0000000000ff"

// otherOrg creates a second organization with one user per role and returns its id and the users' ids.
func (s *stack) otherOrg(t *testing.T, name, slug string) (string, map[domain.Role]string) {
	t.Helper()
	ctx := t.Context()
	org, err := s.seed.CreateOrganization(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := s.hasher.Hash(ctx, password)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[domain.Role]string{}
	for _, r := range domain.Roles {
		email := string(r) + "@" + slug + ".example.com"
		u := domain.User{OrganizationID: org, Email: email, Name: name + " " + string(r), PasswordHash: hash, Role: r}
		if err := s.seed.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		ids[r] = s.userID(t, email)
	}
	return org, ids
}

func (s *stack) userID(t *testing.T, email string) string {
	t.Helper()
	var id string
	if err := s.pool.QueryRow(t.Context(), `select id from users where email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (s *stack) get(t *testing.T, path, bearer string, hdr map[string]string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var b strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		b.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return resp.StatusCode, []byte(b.String())
}

type profile struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	Email string `json:"email"`
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// AC-2: a signed-in user sees the name and role of a user of their own organization.
func TestIntegrationProfileOfSameOrgUser(t *testing.T) {
	s := start(t)
	viewer, _ := s.login(t, "viewer@example.com")
	owner := s.userID(t, "owner@example.com")

	code, body := s.get(t, "/api/v1/users/"+owner, viewer.AccessToken, nil)
	var p profile
	if err := json.Unmarshal(body, &p); err != nil || code != http.StatusOK {
		t.Fatalf("%d %s (%v)", code, body, err)
	}
	if p.ID != owner || p.Name != "Acme owner" || p.Role != "owner" || p.Email != "" {
		t.Fatalf("profile = %+v", p)
	}
	if strings.Contains(string(body), "@") {
		t.Fatalf("the profile must not carry an e-mail address: %s", body)
	}
}

// AC-1: whatever the client says about organizations, the session's organization is the only one used.
func TestIntegrationClientOrgIsIgnored(t *testing.T) {
	s := start(t)
	orgB, idsB := s.otherOrg(t, "Beta", "beta")
	a, _ := s.login(t, "owner@example.com")
	ownA := s.userID(t, "viewer@example.com")

	claims := []struct {
		name, query string
		hdr         map[string]string
	}{
		{"header", "", map[string]string{"X-Organization-Id": orgB, "X-Tenant-Id": orgB, "Organization-Id": orgB}},
		{"query", "?organization_id=" + orgB + "&tenant_id=" + orgB, nil},
		{"both", "?org=" + orgB, map[string]string{"X-Tenant-Id": orgB}},
	}
	_, missingBody := s.get(t, "/api/v1/users/"+missingID, a.AccessToken, nil)
	for _, c := range claims {
		// A's own user is still A's, not looked up in B ...
		if code, body := s.get(t, "/api/v1/users/"+ownA+c.query, a.AccessToken, c.hdr); code != http.StatusOK || !strings.Contains(string(body), `"id":"`+ownA+`"`) {
			t.Fatalf("%s: A's own user must still be served: %d %s", c.name, code, body)
		}
		// ... and B's user stays invisible, whatever organization the request claims.
		code, body := s.get(t, "/api/v1/users/"+idsB[domain.RoleOwner]+c.query, a.AccessToken, c.hdr)
		if code != http.StatusNotFound || string(body) != string(missingBody) {
			t.Fatalf("%s: claiming organization B must not reveal B's user: %d %s", c.name, code, body)
		}
	}
}

// AC-3: another organization's user answers exactly as a missing one, down to the bytes.
func TestIntegrationForeignUserIs404LikeMissing(t *testing.T) {
	s := start(t)
	_, idsB := s.otherOrg(t, "Beta", "beta")
	a, _ := s.login(t, "owner@example.com")

	codeM, bodyM := s.get(t, "/api/v1/users/"+missingID, a.AccessToken, nil)
	if codeM != http.StatusNotFound {
		t.Fatalf("a missing id: %d", codeM)
	}
	for _, id := range []string{idsB[domain.RoleOwner], idsB[domain.RoleViewer], "not-a-uuid", "0190a0b0-9999-7000-8000-00000000zzzz"} {
		code, body := s.get(t, "/api/v1/users/"+id, a.AccessToken, nil)
		if code != codeM || string(body) != string(bodyM) {
			t.Fatalf("%q must answer exactly like a missing id:\n%d %s\nvs\n%d %s", id, code, body, codeM, bodyM)
		}
	}
}

// AC-8: an attempt on another organization's record is written (actor, target, time), the answer is
// the same as for a missing id, a missing id writes nothing, and a client that hangs up straight
// after the answer does not lose the event.
func TestIntegrationForeignAccessLogged(t *testing.T) {
	s := start(t)
	_, idsB := s.otherOrg(t, "Beta", "beta")
	a, _ := s.login(t, "owner@example.com")
	actor := s.userID(t, "owner@example.com")
	target := idsB[domain.RoleOwner]
	before := time.Now().Add(-time.Second)

	// A missing id first: it must write no event.
	s.get(t, "/api/v1/users/"+missingID, a.AccessToken, nil)

	// Then a foreign id from a client that closes the connection as soon as it has the status line.
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, s.srv.URL+"/api/v1/users/"+target, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+a.AccessToken)
	tr := &http.Transport{DisableKeepAlives: true}
	resp, err := (&http.Client{Transport: tr}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("foreign id: want 404, got %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
	tr.CloseIdleConnections()

	type row struct {
		tenant, actor, subject, ip string
		at                         time.Time
	}
	var got []row
	eventually(t, "the cross_tenant_access event", func() bool {
		rows, err := s.pool.Query(t.Context(), `select tenant_id::text, actor_id::text, subject, ip, occurred_at
			from event_log where kind = 'cross_tenant_access'`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got = nil
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.tenant, &r.actor, &r.subject, &r.ip, &r.at); err != nil {
				t.Fatal(err)
			}
			got = append(got, r)
		}
		return len(got) > 0
	})
	if len(got) != 1 {
		t.Fatalf("exactly the foreign attempt is an event (the missing id is not): %+v", got)
	}
	r := got[0]
	if r.tenant != s.org || r.actor != actor || r.subject != target || r.at.Before(before) || r.ip == "" {
		t.Fatalf("event = %+v; want tenant %s, actor %s, target %s", r, s.org, actor, target)
	}
}

// AC-9: the same isolation for every role, on the HTTP surface and straight in the database.
func TestIntegrationIsolationHoldsForEveryRole(t *testing.T) {
	s := start(t)
	orgB, idsB := s.otherOrg(t, "Beta", "beta")
	ownerA := s.userID(t, "owner@example.com")
	_, missingBody := func() (int, []byte) {
		a, _ := s.login(t, "owner@example.com")
		return s.get(t, "/api/v1/users/"+missingID, a.AccessToken, nil)
	}()

	for _, r := range domain.Roles {
		t.Run(string(r), func(t *testing.T) {
			sess, _ := s.login(t, string(r)+"@example.com")
			// own organization: readable
			if code, _ := s.get(t, "/api/v1/users/"+ownerA, sess.AccessToken, nil); code != http.StatusOK {
				t.Fatalf("own organization's user: %d", code)
			}
			// AC-1: a claimed organization changes nothing
			code, body := s.get(t, "/api/v1/users/"+idsB[domain.RoleOwner]+"?organization_id="+orgB, sess.AccessToken,
				map[string]string{"X-Organization-Id": orgB})
			if code != http.StatusNotFound || string(body) != string(missingBody) {
				t.Fatalf("claiming B as %s: %d %s", r, code, body)
			}
			// AC-3: every one of B's users, whatever their role, is a plain 404
			for br, bid := range idsB {
				if code, body := s.get(t, "/api/v1/users/"+bid, sess.AccessToken, nil); code != http.StatusNotFound || string(body) != string(missingBody) {
					t.Fatalf("B's %s as %s: %d %s", br, r, code, body)
				}
			}
			// AC-5: a query with no organization condition, run as the application under this role's session
			if sess.User.Organization.ID != s.org {
				t.Fatalf("session organization = %s", sess.User.Organization.ID)
			}
			var users, ofB int
			err := tenant.WithTx(t.Context(), s.rt, sess.User.Organization.ID, func(tx pgx.Tx) error {
				if err := tx.QueryRow(t.Context(), `select count(*) from users`).Scan(&users); err != nil {
					return err
				}
				return tx.QueryRow(t.Context(), `select count(*) from users where email like '%@beta.example.com'`).Scan(&ofB)
			})
			if err != nil {
				t.Fatal(err)
			}
			if users != len(domain.Roles) || ofB != 0 {
				t.Fatalf("an unfiltered users query as %s saw %d users, %d of them B's (want %d, 0)", r, users, ofB, len(domain.Roles))
			}
		})
	}
}
