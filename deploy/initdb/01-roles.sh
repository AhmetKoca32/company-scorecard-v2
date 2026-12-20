#!/bin/sh
# YALNIZ GELİŞTİRME. Çalışma zamanı rolünü (scorecard_app) yaratır; migrasyon 0002 ona yetki verir.
# Sahip rol (POSTGRES_USER=scorecard) şemayı ve migrasyonları taşır; scorecard_app sahip değildir ve
# RLS onu bağlar (docs/decisions/0004-rls-two-role-model.md). Bu betik yalnız BOŞ bir veri hacminde
# çalışır; hacim doluysa: `docker compose down -v` ya da rolü elle yarat:
#   CREATE ROLE scorecard_app LOGIN PASSWORD '...' NOSUPERUSER NOBYPASSRLS;
# Üretimde rolleri dağıtım adımı (DBA ya da IaC) yaratır, bu dosya oraya gitmez; sahip rol süper
# kullanıcı olmamalıdır. Parola örnektir; gerçek ortamda ortam değişkeniyle verilir.
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v app_password="${SCORECARD_APP_PASSWORD:-scorecard-app-dev}" <<'SQL'
create role scorecard_app login password :'app_password' nosuperuser nobypassrls;
SQL
