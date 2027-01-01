package infra

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/app"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/jobs/domain"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/eventlog"
	"github.com/AhmetKoca32/company-scorecard-v2/internal/platform/tenant"
)

// Postgres implements app.Store and app.Transactions. Every statement runs inside tenant.WithTx and names
// the organization itself too: row-level security is the second line, not the only one.
type Postgres struct{ pool tenant.Beginner }

// NewPostgres binds the store to a pool of the runtime role.
func NewPostgres(p tenant.Beginner) *Postgres { return &Postgres{pool: p} }

// Atomically runs fn in one transaction, which this store and the quotes module's join.
func (p *Postgres) Atomically(ctx context.Context, orgID string, fn func(context.Context) error) error {
	return tenant.Atomically(ctx, p.pool, orgID, fn)
}

func noRow(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return app.ErrNoRow
	}
	return err
}

// Open stores the job, its number, its plan and the event in one transaction. An error on any of them, a
// repeated request included, undoes them all, so no number is spent on nothing. The database checks at
// the end that the lines add up to the contract amount.
func (p *Postgres) Open(ctx context.Context, n app.NewJob) (app.Job, error) {
	org, user := n.Actor.OrganizationID, n.Actor.UserID
	j := app.Job{ID: n.ID, CustomerID: n.CustomerID, Title: n.Title, Amount: n.Amount, Status: domain.StatusActive, PlanNo: 1, OpenedBy: user, CreatedAt: n.At}
	var quoteID, rev, responsible any
	subject := ""
	if q := n.Quote; q != nil {
		j.QuoteID, j.QuoteRev = q.ID, q.Rev
		quoteID, rev, responsible = q.ID, q.Rev, q.ResponsibleID
		subject = fmt.Sprintf(" %s R%d", q.Number, q.Rev)
	}
	err := tenant.WithTx(ctx, p.pool, org, func(tx pgx.Tx) error {
		// The row lock this takes puts concurrent openings of one organization in line.
		if err := tx.QueryRow(ctx, `insert into job_counters (organization_id, last_seq) values ($1, 1)
			on conflict (organization_id) do update set last_seq = job_counters.last_seq + 1
			returning last_seq`, org).Scan(&j.Seq); err != nil {
			return fmt.Errorf("jobs: number: %w", err)
		}
		tag, err := tx.Exec(ctx, `insert into jobs
			(id, organization_id, seq, customer_id, title, quote_id, quote_rev, responsible_id, amount_kurus, created_by, request_key, created_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
			on conflict (organization_id, created_by, request_key) do nothing`,
			n.ID, org, j.Seq, n.CustomerID, n.Title, quoteID, rev, responsible, int64(n.Amount), user, n.RequestKey, n.At)
		if err != nil {
			return fmt.Errorf("jobs: open: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		if err := addPlan(ctx, tx, org, n.ID, 1, n.Plan); err != nil {
			return err
		}
		return eventlog.AppendTx(ctx, tx, eventlog.Entry{OccurredAt: n.At, TenantID: org, ActorID: user, Kind: EventJobOpened, Subject: j.Number() + subject})
	})
	return j, err
}

func addPlan(ctx context.Context, tx pgx.Tx, org, jobID string, planNo int, plan app.Plan) error {
	if _, err := tx.Exec(ctx, `insert into job_plans (organization_id, job_id, plan_no, template) values ($1, $2, $3, $4)`,
		org, jobID, planNo, string(plan.Template)); err != nil {
		return fmt.Errorf("jobs: plan: %w", err)
	}
	months, amounts := make([]time.Time, len(plan.Lines)), make([]int64, len(plan.Lines))
	for i, l := range plan.Lines {
		months[i], amounts[i] = l.Month.First(), int64(l.Amount)
	}
	if _, err := tx.Exec(ctx, `insert into revenue_lines (organization_id, job_id, plan_no, line_no, month, amount_kurus)
		select $1, $2, $3, l.no, l.month, l.amount from unnest($4::date[], $5::bigint[]) with ordinality as l(month, amount, no)`,
		org, jobID, planNo, months, amounts); err != nil {
		return fmt.Errorf("jobs: lines: %w", err)
	}
	return nil
}

// jobColumns are what scanJob reads.
const jobColumns = `j.id, j.seq, j.customer_id, j.title, coalesce(j.quote_id::text, ''), coalesce(j.quote_rev, 0), j.amount_kurus, j.status,
	j.plan_no, j.version, j.created_by, j.created_at`

const jobSelect = `select ` + jobColumns + ` from jobs j where j.organization_id = $1 and `

func scanJob(r pgx.Row, more ...any) (app.Job, error) {
	var j app.Job
	var amount int64
	var status string
	err := r.Scan(append([]any{&j.ID, &j.Seq, &j.CustomerID, &j.Title, &j.QuoteID, &j.QuoteRev, &amount, &status,
		&j.PlanNo, &j.Version, &j.OpenedBy, &j.CreatedAt}, more...)...)
	j.Amount, j.Status = domain.Money(amount), domain.JobStatus(status)
	return j, noRow(err)
}

func (p *Postgres) oneJob(ctx context.Context, orgID, where string, args ...any) (app.Job, error) {
	var j app.Job
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) (err error) {
		j, err = scanJob(tx.QueryRow(ctx, jobSelect+where, append([]any{orgID}, args...)...))
		return err
	})
	return j, err
}

// ByRequest finds the job a user's earlier request opened.
func (p *Postgres) ByRequest(ctx context.Context, a app.Actor, key string) (app.Job, error) {
	return p.oneJob(ctx, a.OrganizationID, `j.created_by = $2 and j.request_key = $3`, a.UserID, key)
}

// Job finds one job in any state.
func (p *Postgres) Job(ctx context.Context, orgID, responsibleID, id string) (app.Job, error) {
	if responsibleID != "" {
		return p.oneJob(ctx, orgID, `j.id = $2 and j.responsible_id = $3`, id, responsibleID)
	}
	return p.oneJob(ctx, orgID, `j.id = $2`, id)
}

// LockJob reads one job and holds its row until the transaction ends.
func (p *Postgres) LockJob(ctx context.Context, orgID, id string) (app.Job, error) {
	return p.oneJob(ctx, orgID, `j.id = $2 for update of j`, id)
}

// ActiveOf finds the active job of a quote; the index jobs_one_active_per_quote allows one.
func (p *Postgres) ActiveOf(ctx context.Context, orgID, quoteID string) (app.Job, error) {
	return p.oneJob(ctx, orgID, `j.quote_id = $2 and j.status = 'active'`, quoteID)
}

// CancelledBy finds the job of a quote that a user's request cancelled.
func (p *Postgres) CancelledBy(ctx context.Context, a app.Actor, quoteID, key string) (app.Job, error) {
	return p.oneJob(ctx, a.OrganizationID, `j.quote_id = $2 and exists (select 1 from job_changes ch
		where ch.organization_id = j.organization_id and ch.job_id = j.id and ch.operation = 'cancel' and ch.actor_id = $3 and ch.request_key = $4)`,
		quoteID, a.UserID, key)
}

// Plan reads one plan in the order of its lines' months.
func (p *Postgres) Plan(ctx context.Context, orgID, jobID string, planNo int) (app.Plan, error) {
	var plan app.Plan
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		var template string
		if err := tx.QueryRow(ctx, `select template from job_plans where organization_id = $1 and job_id = $2 and plan_no = $3`, orgID, jobID, planNo).Scan(&template); err != nil {
			return noRow(err)
		}
		plan.Template = domain.Template(template)
		rows, err := tx.Query(ctx, `select month, amount_kurus from revenue_lines
			where organization_id = $1 and job_id = $2 and plan_no = $3 order by month, line_no`, orgID, jobID, planNo)
		if err != nil {
			return err
		}
		plan.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (app.Line, error) {
			var month time.Time
			var amount int64
			err := row.Scan(&month, &amount)
			return lineOf(month, amount), err
		})
		return err
	})
	return plan, err
}

func lineOf(month time.Time, amount int64) app.Line {
	return app.Line{Month: domain.MonthOf(month, time.UTC), Amount: domain.Money(amount)}
}

// Collected looks for a collected line in any plan of the job.
func (p *Postgres) Collected(ctx context.Context, orgID, jobID string) (bool, error) {
	var found bool
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select exists (select 1 from revenue_lines where organization_id = $1 and job_id = $2 and status = 'collected')`,
			orgID, jobID).Scan(&found)
	})
	return found, err
}

// eventKinds name the event of an operation.
var eventKinds = map[domain.Operation]string{domain.OpReplan: EventJobReplanned, domain.OpCancel: EventJobCancelled}

// Change stores a change in one transaction: the plan if there is one, the job's state and version, the
// change and its event. The update finds the job only at the version it was read with, so of two changes
// made on one version only the first is stored.
func (p *Postgres) Change(ctx context.Context, c app.NewChange) error {
	org, user := c.Actor.OrganizationID, c.Actor.UserID
	status, planNo, version := domain.StatusActive, c.Job.PlanNo, c.Job.Version+1
	if c.Operation == domain.OpCancel {
		status = domain.StatusCancelled
	} else {
		planNo++
	}
	return tenant.WithTx(ctx, p.pool, org, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update jobs set status = $4, plan_no = $5, version = $6
			where organization_id = $1 and id = $2 and version = $3`, org, c.Job.ID, c.Job.Version, string(status), planNo, version)
		if err != nil {
			return fmt.Errorf("jobs: status: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		if c.Operation == domain.OpReplan {
			if err := addPlan(ctx, tx, org, c.Job.ID, planNo, c.Plan); err != nil {
				return err
			}
		}
		tag, err = tx.Exec(ctx, `insert into job_changes
			(organization_id, job_id, version, operation, plan_no, reason, actor_id, request_key, created_at)
			values ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9)
			on conflict (job_id, actor_id, request_key) do nothing`,
			org, c.Job.ID, version, string(c.Operation), planNo, c.Reason, user, c.RequestKey, c.At)
		if err != nil {
			return fmt.Errorf("jobs: change: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return app.ErrTaken
		}
		subject := c.Job.Number()
		if c.QuoteNumber != "" {
			subject += " " + c.QuoteNumber
		}
		return eventlog.AppendTx(ctx, tx, eventlog.Entry{OccurredAt: c.At, TenantID: org, ActorID: user, Kind: eventKinds[c.Operation], Subject: subject})
	})
}

func (p *Postgres) oneChange(ctx context.Context, orgID, jobID, rest string, args ...any) (app.Change, error) {
	var c app.Change
	var op string
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		return noRow(tx.QueryRow(ctx, `select version, operation, plan_no, coalesce(reason, ''), actor_id, created_at from job_changes
			where organization_id = $1 and job_id = $2 `+rest, append([]any{orgID, jobID}, args...)...).
			Scan(&c.Version, &op, &c.PlanNo, &c.Reason, &c.ActorID, &c.At))
	})
	c.Operation = domain.Operation(op)
	return c, err
}

// ChangeByRequest finds the change a user's earlier request made.
func (p *Postgres) ChangeByRequest(ctx context.Context, a app.Actor, jobID, key string) (app.Change, error) {
	return p.oneChange(ctx, a.OrganizationID, jobID, `and actor_id = $3 and request_key = $4`, a.UserID, key)
}

// LastChange finds the job's last change.
func (p *Postgres) LastChange(ctx context.Context, orgID, jobID string) (app.Change, error) {
	return p.oneChange(ctx, orgID, jobID, `order by version desc limit 1`)
}

// List reads the jobs and their plans with one statement, so that the total, the months and the rows are
// of the same moment. The number breaks a tie of the instant.
func (p *Postgres) List(ctx context.Context, orgID, responsibleID string, status app.JobStatus, from, to app.Month) ([]app.ListedJob, error) {
	out := []app.ListedJob{}
	err := tenant.WithTx(ctx, p.pool, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select `+jobColumns+`, l.first, l.last, l.lines, l.months, l.amounts from jobs j
			join lateral (select min(month) as first, max(month) as last, count(*) as lines,
					coalesce(array_agg(month order by line_no) filter (where month between $4 and $5), '{}') as months,
					coalesce(array_agg(amount_kurus order by line_no) filter (where month between $4 and $5), '{}') as amounts
				from revenue_lines v where v.organization_id = j.organization_id and v.job_id = j.id and v.plan_no = j.plan_no) l on true
			where j.organization_id = $1 and j.status = $2 and ($3 = '' or j.responsible_id::text = $3)
			order by j.created_at desc, j.seq desc`, orgID, string(status), responsibleID, from.First(), to.First())
		if err != nil {
			return err
		}
		out, err = pgx.AppendRows(out, rows, func(row pgx.CollectableRow) (l app.ListedJob, err error) {
			var first, last time.Time
			var months []time.Time
			var amounts []int64
			if l.Job, err = scanJob(row, &first, &last, &l.Lines, &months, &amounts); err != nil {
				return l, err
			}
			l.First, l.Last = domain.MonthOf(first, time.UTC), domain.MonthOf(last, time.UTC)
			for i, m := range months {
				l.Near = append(l.Near, lineOf(m, amounts[i]))
			}
			return l, nil
		})
		return err
	})
	return out, err
}
