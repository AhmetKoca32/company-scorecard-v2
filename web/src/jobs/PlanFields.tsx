import { useEffect, useRef, useState, type ReactNode } from "react";
import { templates, type Errors, type PlanLine, type Template } from "../api/jobs";
import { fullAmount } from "../money";
import Field from "../quotes/Field";
import { texts as quoteTexts } from "../quotes/labels";
import { amountError, everyMonth, lineName, monthName, planError, previewSays, templateNames, texts, tooManyLines, totalOff } from "./labels";
import { draftLines, inputOf, manualTotal, maxMonths, minMonths, monthAt, monthNo, spread, sum, type DraftLine, type PlanDraft, type Range } from "./plan";
import "./jobs.css";

interface Props {
  draft: PlanDraft;
  /** stale: değişiklikten sonra uyarısı kalkması gereken alanlar. */
  onChange: (draft: PlanDraft, stale: (field: string) => boolean) => void;
  /** Sözleşme tutarı (kuruş); henüz geçerli değilse null. */
  amount: number | null;
  /** İlk ayın aralığı. */
  range: Range;
  /** Reddedilen alanlar: "plan.count", "plan.lines.0.month". */
  errors: Errors;
  onAnnounce: (text: string) => void;
  /** Dağıtım seçiminin altına giren tutar alanı (teklifsiz iş). */
  children?: ReactNode;
  /** Önizlemenin üstündeki sözleşme tutarı satırı. */
  contract?: ReactNode;
}

const monthsOf = (range: Range, chosen: string) => {
  const months = Array.from({ length: range.to - range.from + 1 }, (_, i) => monthAt(range.from + i));
  // Aralık dışında kalmış seçim silinmez; uyarısı kaydederken görünür.
  return !chosen || months.includes(chosen) ? months : [...months, chosen].sort();
};

function MonthField({ id, label, value, range, blank, error, onChange }: { id: string; label: string; value: string; range: Range; blank?: boolean; error: string | undefined; onChange: (month: string) => void }) {
  return (
    <Field
      id={id}
      label={label}
      value={value}
      onChange={onChange}
      error={error}
      options={
        <>
          {blank && <option value="" />}
          {monthsOf(range, value).map((m) => (
            <option key={m} value={m}>
              {monthName(m)}
            </option>
          ))}
        </>
      }
    />
  );
}

/** Dört şablon, alanları ve önizleme. Hesap plan.ts'tedir; saklanan satırları sunucu yeniden hesaplar. */
export default function PlanFields({ draft, onChange, amount, range, errors, onAnnounce, children, contract }: Props) {
  const { template, start, count, end, lines } = draft;
  const result = spread(inputOf(draft), amount, range);
  const total = manualTotal(lines);
  const off = template === "manual" && amount !== null && total !== null && total !== amount ? totalOff(total, amount) : "";
  const tooMany = errors["plan.lines"] === "too_many";
  const refusedTotal = off !== "" && errors["plan.lines"] !== undefined && !tooMany;

  const says = result.lines ? previewSays(result.lines, amount ?? 0) : off;
  const said = useRef("");
  useEffect(() => {
    if (said.current === says) return;
    said.current = says;
    onAnnounce(says);
  }, [says, onAnnounce]);

  // Eklenen satırın ya da silinenin komşusunun ayına gidilir.
  const [target, setTarget] = useState<{ id: number } | null>(null);
  useEffect(() => {
    if (target) document.getElementById(`p-month-${target.id}`)?.focus();
  }, [target]);

  function choose(next: Template) {
    if (next === template) return;
    let ready = lines;
    if (next === "manual") {
      if (result.lines) ready = draftLines(result.lines);
      else if (lines.length === 0) ready = [{ id: 0, month: start, amount: "" }];
    }
    onChange({ ...draft, template: next, lines: ready }, (f) => f.startsWith("plan"));
  }
  function setLines(next: DraftLine[], stale: (field: string) => boolean) {
    onChange({ ...draft, lines: next }, (f) => f === "plan.lines" || stale(f));
  }
  const edit = (i: number, over: Partial<DraftLine>, stale: (field: string) => boolean) => setLines(lines.map((l, at) => (at === i ? { ...l, ...over } : l)), stale);

  const months = lines.map((l) => monthNo(l.month));
  // Çok erken bir ay kendi aralığıyla uyarılır, ötekilerin aralığını kaydırmaz.
  const first = Math.min(...months.filter((m) => m >= range.from));
  const all: Range = { from: range.from, to: range.to + maxMonths - 1 };

  function add() {
    const id = Math.max(-1, ...lines.map((l) => l.id)) + 1;
    const month = monthAt(lines.length > 0 ? Math.min(Math.max(...months) + 1, all.to) : range.from);
    setLines([...lines, { id, month, amount: "" }], () => false);
    setTarget({ id });
  }
  function remove(i: number) {
    // Satır numaraları kayar: bütün satır uyarıları kalkar.
    setLines(lines.filter((_, at) => at !== i), (f) => f.startsWith("plan.lines"));
    const next = lines[i + 1] ?? lines[i - 1];
    if (next) setTarget({ id: next.id });
  }

  const startNo = start ? monthNo(start) : range.from;
  return (
    <>
      <fieldset className="q-outcomes">
        <legend>{texts.spread}</legend>
        <div className="q-choices j-templates">
          {templates.map((t) => (
            <label key={t} className={t === template ? "q-picked" : undefined}>
              <input type="radio" name="template" value={t} checked={t === template} onChange={() => choose(t)} />
              {templateNames[t]}
            </label>
          ))}
        </div>
      </fieldset>
      {children}
      {template === "manual" ? (
        <div className="j-lines">
          {lines.map((l, i) => {
            const at = `plan.lines.${i}`;
            return (
              <div key={l.id} className="j-line" role="group" aria-label={lineName(i)}>
                <MonthField
                  id={`p-month-${l.id}`}
                  label={texts.month}
                  value={l.month}
                  range={all}
                  // Satır sınırı aşıldıysa uyarı ilk fazla satırdadır: odak oraya gider, ekran okuyucu söyler.
                  error={
                    tooMany && i === maxMonths
                      ? tooManyLines
                      : planError(errors, `${at}.month`, (months[i] ?? 0) <= first ? range : { from: first, to: first + maxMonths - 1 })
                  }
                  // Ay değişince ötekilerin "zaten var" uyarısı da eskir.
                  onChange={(month) => edit(i, { month }, (f) => f.endsWith(".month"))}
                />
                <LineAmount
                  id={`p-amount-${l.id}`}
                  value={l.amount}
                  error={errors[`${at}.amount_kurus`] === undefined ? undefined : amountError}
                  off={refusedTotal}
                  onChange={(v) => edit(i, { amount: v }, (f) => f === `${at}.amount_kurus`)}
                />
                {lines.length > 1 && (
                  <button type="button" className="sc-button j-remove" onClick={() => remove(i)}>
                    {texts.removeMonth}
                  </button>
                )}
              </div>
            );
          })}
          <div>
            <button type="button" className="sc-button" onClick={add}>
              {texts.addMonth}
            </button>
          </div>
        </div>
      ) : (
        <div className="q-row">
          <MonthField
            id="p-start"
            label={template === "single" ? texts.month : texts.start}
            value={start}
            range={range}
            error={planError(errors, "plan.start", range)}
            onChange={(v) => onChange({ ...draft, start: v }, (f) => f === "plan.start" || f === "plan.end")}
          />
          {template === "installments" && (
            <Field
              id="p-count"
              label={texts.count}
              hint={texts.countHint}
              inputMode="numeric"
              value={count}
              onChange={(v) => onChange({ ...draft, count: v }, (f) => f === "plan.count")}
              error={planError(errors, "plan.count", range)}
            />
          )}
          {template === "monthly" && (
            <MonthField
              id="p-end"
              label={texts.end}
              value={end}
              blank
              range={{ from: startNo + minMonths - 1, to: startNo + maxMonths - 1 }}
              error={planError(errors, "plan.end", range)}
              onChange={(v) => onChange({ ...draft, end: v }, (f) => f === "plan.end")}
            />
          )}
        </div>
      )}
      {contract}
      {off && (
        <p id="p-total" className={`msg ${refusedTotal ? "msg-error" : "msg-notice"}`}>
          {off}
        </p>
      )}
      {result.lines && <Preview template={template} lines={result.lines} />}
    </>
  );
}

/** Elle dağıtımda satırın tutarı. off: toplam tutmadığı için reddedildi; nedeni satırların altındaki kutudadır. */
function LineAmount({ id, value, error, off, onChange }: { id: string; value: string; error: string | undefined; off: boolean; onChange: (v: string) => void }) {
  return (
    <div className="field">
      <label htmlFor={id}>{quoteTexts.amount}</label>
      <input
        id={id}
        value={value}
        type="text"
        inputMode="numeric"
        autoComplete="off"
        aria-invalid={error || off ? true : undefined}
        aria-describedby={error ? `${id}-not` : off ? "p-total" : undefined}
        onChange={(e) => onChange(e.target.value)}
      />
      {error && (
        <div id={`${id}-not`} className="q-error">
          {error}
        </div>
      )}
    </div>
  );
}

/** Aylık tekrarlıda ardışık eşit satırlar tek satırda toplanır. */
function runs(lines: PlanLine[]): PlanLine[][] {
  const out: PlanLine[][] = [];
  for (const l of lines) {
    const last = out.at(-1);
    if (last && last[0]?.amount_kurus === l.amount_kurus) last.push(l);
    else out.push([l]);
  }
  return out;
}

function Preview({ template, lines }: { template: Template; lines: PlanLine[] }) {
  const rows = template === "monthly" ? runs(lines) : lines.map((l) => [l]);
  return (
    <section className="j-preview" aria-labelledby="p-preview">
      <h3 id="p-preview">{texts.preview}</h3>
      <dl>
        {rows.map((row) => (
          <div key={row[0]?.month}>
            <dt>{everyMonth(row)}</dt>
            <dd>{fullAmount(row[0]?.amount_kurus ?? 0)}</dd>
          </div>
        ))}
        <div>
          <dt>{texts.sum}</dt>
          <dd>{fullAmount(sum(lines.map((l) => l.amount_kurus)))}</dd>
        </div>
      </dl>
    </section>
  );
}
