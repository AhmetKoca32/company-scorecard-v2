import { useEffect, useRef, useState } from "react";
import { loadJobs, type JobList, type JobRow } from "../api/jobs";
import { dayPassed } from "../api/quotes";
import { fullAmount } from "../money";
import { texts as quoteTexts } from "../quotes/labels";
import { Empty, Loading } from "../quotes/QuotesPage";
import { common } from "../shell/labels";
import { cancelledHref, focusMain, goWith, jobHref, jobsHref } from "../shell/route";
import Shell, { LoadError } from "../shell/Shell";
import { activeCount, columns, jobDiffers, jobOpened, lineCount, shortSpan, texts } from "./labels";
import MonthsChart from "./MonthsChart";
import NewJobForm, { type NewJobHandle } from "./NewJobForm";
import "../quotes/quotes.css";
import "./jobs.css";

type State = { kind: "loading" } | { kind: "error"; requestId: string } | { kind: "ok"; list: JobList; askedAt: number };

interface Props {
  /** "İptal edilen" görünümü. */
  cancelled: boolean;
  onSignOut: () => void;
  onExpired: () => void;
}

/** İşler ve Gelir: işlerin listesi, toplamı ve altı aylık planı; "+ Yeni iş" aynı ekranda formu açar. */
export default function JobsPage({ cancelled, onSignOut, onExpired }: Props) {
  const [state, setState] = useState<State>({ kind: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [formOpen, setFormOpen] = useState(false);
  const [formSays, setFormSays] = useState("");
  const [notice, setNotice] = useState("");
  const formHandle = useRef<NewJobHandle>(null);
  const expired = useRef(onExpired);
  useEffect(() => {
    expired.current = onExpired;
  }, [onExpired]);

  useEffect(() => {
    let live = true;
    const askedAt = Date.now();
    void loadJobs(cancelled ? "cancelled" : "active").then((r) => {
      if (!live) return;
      if (r.kind === "expired") expired.current();
      else setState(r.kind === "ok" ? { ...r, askedAt } : r);
    });
    return () => {
      live = false;
    };
  }, [cancelled, attempt]);

  function reload() {
    setState({ kind: "loading" });
    setAttempt((n) => n + 1);
    focusMain("isler");
  }
  function show(form: boolean) {
    setNotice("");
    setFormSays("");
    setFormOpen(form);
    focusMain("isler");
  }
  function openForm() {
    show(true);
    // Gece açık kalan sekme: form dünün aylarıyla açılmaz, liste gelince kendiliğinden açılır.
    if (state.kind === "ok" && dayPassed(state.askedAt, state.list)) reload();
  }

  const list = state.kind === "ok" ? state.list : null;
  const mayOpen = !cancelled && list?.may_open;
  const form = formOpen && mayOpen;
  const announcement = form ? formSays : notice || (state.kind === "loading" ? texts.loading : "");
  return (
    <Shell screen="isler" who={list} announcement={announcement} onSignOut={onSignOut} onHome={() => formHandle.current?.leave()}>
      {form ? (
        <>
          <div className="sc-band q-band">
            <h1>{texts.newJob}</h1>
          </div>
          <NewJobForm
            ref={formHandle}
            today={list.today}
            onSaved={(job, differs) => {
              if (!differs) {
                goWith(jobHref(job.id), jobOpened(job.number));
                return;
              }
              show(false);
              setNotice(jobDiffers(job.number));
              reload();
            }}
            onCancel={(stale) => {
              show(false);
              if (stale) reload();
            }}
            onExpired={onExpired}
            onAnnounce={setFormSays}
          />
        </>
      ) : (
        <>
          <div className="sc-band q-band">
            {list && (
              <>
                <div className="q-top">
                  <h1>{common.jobs}</h1>
                  {mayOpen && (
                    <button type="button" className="sc-button q-open" onClick={openForm}>
                      {texts.open}
                    </button>
                  )}
                </div>
                <Views cancelled={cancelled} />
                {!cancelled && list.jobs.length > 0 && <Summary list={list} />}
              </>
            )}
          </div>
          <div className="q-body">
            {notice && <p className="msg msg-notice">{notice}</p>}
            {state.kind === "loading" && <Loading title={common.jobs} text={texts.loading} />}
            {state.kind === "error" && <LoadError title={texts.error} requestId={state.requestId} onRetry={reload} />}
            {list && (list.jobs.length > 0 ? <Table jobs={list.jobs} /> : <NoJobs cancelled={cancelled} mayOpen={list.may_open} />)}
          </div>
        </>
      )}
    </Shell>
  );
}

function NoJobs({ cancelled, mayOpen }: { cancelled: boolean; mayOpen: boolean }) {
  if (cancelled) return <Empty title={texts.noneCancelled} hint="" />;
  return <Empty title={texts.empty} hint={mayOpen ? texts.emptyHint : texts.emptyHintReader} />;
}

function Views({ cancelled }: { cancelled: boolean }) {
  return (
    <nav className="q-views" aria-label={quoteTexts.views}>
      <a href={jobsHref} aria-current={cancelled ? undefined : "page"}>
        {texts.activeView}
      </a>
      <a href={cancelledHref} aria-current={cancelled ? "page" : undefined}>
        {texts.cancelledView}
      </a>
    </nav>
  );
}

function Summary({ list }: { list: JobList }) {
  const sum = fullAmount(list.total_kurus); // yüz milyon ve üstü masaüstünde küçük yazılır
  return (
    <div className="q-summary">
      <div className="q-total">
        <p className="sc-sub">{list.own_only ? texts.ownTotal : texts.total}</p>
        <p className={sum.length > 11 ? "q-sum q-long" : "q-sum"}>{sum}</p>
        <p className="sc-sub">{activeCount(list.jobs.length)}</p>
      </div>
      <MonthsChart months={list.months} />
    </div>
  );
}

function Table({ jobs }: { jobs: JobRow[] }) {
  return (
    // Dar ekranda tablo kendi içinde kayar; klavyeyle de kaydırılabilsin diye odaklanır.
    <div className="sc-card q-table j-table" role="region" aria-label={common.jobs} tabIndex={0}>
      <table>
        <thead>
          <tr>
            {columns.map((c) => (
              <th key={c} scope="col">
                {c}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {jobs.map((j) => (
            <tr key={j.id}>
              <td>
                <a className="q-name" href={jobHref(j.id)}>
                  {j.title}
                </a>
                <div className="sc-sub q-small">{j.number}</div>
              </td>
              <td>{j.customer}</td>
              <td>{fullAmount(j.amount_kurus)}</td>
              <td>
                {shortSpan(j.first_month, j.last_month)}
                <div className="sc-sub q-small">{lineCount(j.lines)}</div>
              </td>
              <td>{j.quote?.number ?? texts.direct}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
