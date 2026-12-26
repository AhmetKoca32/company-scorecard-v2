/** Logo ve ürün adı; iki ekranda da aynıdır (spec 0006, CB-3). Logo süstür, adı metin taşır. */
export default function Brand() {
  return (
    <div className="brand">
      <svg aria-hidden="true" width="26" height="26" viewBox="0 0 26 26">
        <rect width="6" height="12" x="0" y="14" rx="1.5" />
        <rect width="6" height="19" x="10" y="7" rx="1.5" />
        <rect width="6" height="26" x="20" y="0" rx="1.5" />
      </svg>
      <span>Şirket Karnesi</span>
    </div>
  );
}
