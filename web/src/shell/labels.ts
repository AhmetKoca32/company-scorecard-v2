/** Bütün ekranlarda ortak metinler (spec 0004 ve 0005, "Metinler (birebir)"). */
export const common = {
  menu: "Ana menü",
  scorecard: "Karne",
  quotes: "Teklif Hattı",
  signOut: "Çıkış",
  errorBody: "Bir sorun oluştu. Lütfen tekrar deneyin. Sorun sürerse destek koduyla bize ulaşın.",
  supportCode: "Destek kodu:",
  retry: "Tekrar dene",
} as const;

const roles: Readonly<Record<string, string>> = {
  owner: "Sahip",
  sales: "Satış",
  finance: "Finans",
  viewer: "Görüntüleyici",
};

export const roleLabel = (role: string) => roles[role] ?? role;
