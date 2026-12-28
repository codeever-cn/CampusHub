#!/usr/bin/env bash
# 只为使用 systemd 和本机 PostgreSQL 的 Debian/Ubuntu 新装环境创建服务。
set -euo pipefail
umask 077
cd -- "$(dirname -- "$0")"
if [[ $EUID != 0 || $(uname -m) != x86_64 ]]; then echo '需要 Linux x86_64 和 root 权限' >&2; exit 1; fi
for app in runuser useradd psql createdb createuser openssl systemctl curl; do command -v "$app" >/dev/null; done
if [[ ! -d /run/systemd/system || ! -d /var/run/postgresql ]]; then echo '请检查 systemd 和本机 PostgreSQL' >&2; exit 1; fi
if env | grep -qE '^(PG[A-Z_]+|CAMPUSHUB_[A-Z_]+)='; then echo '请先清除旧数据库及应用环境变量' >&2; exit 1; fi
for file in campushub database.sh campushub.service; do [[ -s $file && ! -L $file ]] || exit 1; done
for path in /etc/campushub /opt/campushub /etc/systemd/system/campushub.service; do
  if [[ -e $path || -L $path ]]; then echo '目标已存在，禁止重复初始化' >&2; exit 1; fi
done
if id campushub >/dev/null 2>&1 || getent group campushub >/dev/null; then echo '服务用户或组已存在，请核对现有部署' >&2; exit 1; fi
# 服务器端使用本机套接字 peer，不保存数据库口令。检查当前实例，拒绝接管任何同名库或角色。
taken=$(runuser -u postgres -- psql -X -w -At -v ON_ERROR_STOP=1 -d postgres -c "select exists(select from pg_database where datname='campushub') or exists(select from pg_roles where rolname='campushub')")
[[ $taken == f ]] || { echo '数据库或角色已存在，停止初始化' >&2; exit 1; }
if (: </dev/tcp/127.0.0.1/18080) 2>/dev/null; then echo '18080 已占用' >&2; exit 1; fi
read -r -s -p '设置 wtc 临时密码，至少 8 位且包含大小写英文字母和数字（最多 72 字节） ' pw
echo
if [[ ! $pw =~ [a-z] || ! $pw =~ [A-Z] || ! $pw =~ [0-9] || ${#pw} -lt 8 || $(printf %s "$pw" | wc -c) -gt 72 ]]; then echo '密码格式不符' >&2; exit 1; fi
useradd --system --user-group --no-create-home --home-dir /opt/campushub --shell /usr/sbin/nologin campushub
install -d -o root -g campushub -m 0750 /opt/campushub /etc/campushub
install -o root -g campushub -m 0750 campushub /opt/campushub/campushub
install -o root -g campushub -m 0750 database.sh /opt/campushub/database.sh
install -o root -g root -m 0644 campushub.service /etc/systemd/system/campushub.service
install -o root -g campushub -m 0640 /dev/null /etc/campushub/campushub.local
key=$(openssl rand -hex 32)
[[ ${#key} == 64 ]]
printf '{"dsn":"host=/var/run/postgresql user=campushub dbname=campushub sslmode=disable connect_timeout=5","school":"demo","rosterKey":"%s"}\n' "$key" > /etc/campushub/campushub.local
unset key
printf 'CAMPUSHUB_LISTEN=127.0.0.1:18080\n' > /etc/campushub/runtime.env
cd /
runuser -u postgres -- createuser -w --no-superuser --no-createdb --no-createrole campushub
runuser -u postgres -- createdb -w --owner=campushub --template=template0 --encoding=UTF8 campushub
cd /opt/campushub
export CAMPUSHUB_CONFIG=/etc/campushub/campushub.local
runuser -u campushub -- ./campushub migrate
CAMPUSHUB_ADMIN=wtc CAMPUSHUB_ADMIN_PASSWORD="$pw" runuser -u campushub -- ./campushub create-school-admin
unset pw
systemctl daemon-reload
systemctl enable --now campushub.service
curl --fail --retry 6 --retry-connrefused --retry-delay 1 --max-time 4 http://127.0.0.1:18080/readyz
echo
echo '已启动本机回环服务。请妥善备份 /etc/campushub/campushub.local，并通过 HTTPS 或 SSH 转发访问。'
