#!/usr/bin/env bash
# 使用本机 PostgreSQL 客户端的 PGHOST、PGUSER 和 PGPASSFILE 设置。
set -euo pipefail
umask 077
if [[ $# != 3 || ! $2 =~ ^[a-z][a-z0-9_]{0,62}$ || $3 != *.dump ]]; then
  echo '用法：bash database.sh backup|restore 数据库名 文件.dump' >&2; exit 1
fi
db=$2
file=$3
case $1 in
  backup)
    [[ ! -e $file && ! -e $file.sha256 && ! -L $file && ! -L $file.sha256 ]] || { echo '禁止覆盖备份' >&2; exit 1; }
    [[ $(psql -X -w -At -v ON_ERROR_STOP=1 -d "$db" -c 'select current_database() from schema_migrations having count(*)>0') == "$db" ]]
    tmp=$(mktemp "$file.XXXXXXXX")
    pg_dump -w -Fc --no-owner --no-privileges --dbname "$db" --file "$tmp"
    list=$(pg_restore --list "$tmp")
    for table in roster accounts schema_migrations ledger; do [[ $list == *"TABLE DATA public $table "* ]]; done
    ln -- "$tmp" "$file"
    unlink -- "$tmp"
    (set -C; sha256sum < "$file" | cut -d' ' -f1 > "$file.sha256")
    echo '备份已通过目录检查'
    ;;
  restore)
    [[ $db =~ ^campushub_restore_[a-z0-9_]+$ ]] || { echo '仅支持恢复到新库 campushub_restore_…' >&2; exit 1; }
    [[ $(sha256sum < "$file" | cut -d' ' -f1) == "$(tr -d '\r\n' < "$file.sha256" | tr 'A-F' 'a-f')" ]] || { echo '校验失败' >&2; exit 1; }
    createdb -w --template=template0 --encoding=UTF8 "$db"
    pg_restore -w --exit-on-error --single-transaction --no-owner --no-privileges --dbname "$db" "$file"
    psql -X -w -v ON_ERROR_STOP=1 -d "$db" -c 'select current_database(),max(version) as schema,(select count(*) from accounts) as accounts,(select count(*) from roster) as roster,(select count(*) from orders) as orders,(select count(*) from ledger) as entries from schema_migrations'
    ;;
  *) exit 1 ;;
esac
