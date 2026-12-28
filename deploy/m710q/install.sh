#!/bin/sh
# HomeLab-OS 部署（OpenWrt / iStoreOS，M710Q）。在目标设备上以 root 运行。
#
# 落点约定：
#   - 程序部件装 overlay：/overlay/homelab-os/dist + /usr/local/bin/homelab-agent
#   - 数据（指标库 / 配置库 / 状态 JSON）放到**按文件系统属性探测**出来的数据分区
#     不看设备名（sd / mmcblk / nvme 一律不看），只看 fstype + 可写 + 剩余空间最大，
#     所以 TF 卡、NVMe、SATA 都能装。
#   - 所有落盘文件名固定，不带日期、不带 hash。
#
# 环境变量：
#   HOMELAB_PASSWORD  必填，管理口令（写进 auth.json）
#   HOMELAB_PORT      可选，默认 4180
#   HOMELAB_DATA_ROOT 可选，强制指定数据分区挂载点（默认自动探测）
set -e

SRC=$(cd "$(dirname "$0")" && pwd)
PORT="${HOMELAB_PORT:-4180}"
PASSWORD="${HOMELAB_PASSWORD:-}"
BIN=/usr/local/bin/homelab-agent
ENVF=/etc/homelab-agent.env
APP_DIR=/overlay/homelab-os
STATIC_DIR=$APP_DIR/dist

[ -n "$PASSWORD" ] || { echo "错误：必须设置 HOMELAB_PASSWORD" >&2; exit 1; }
[ -f "$SRC/homelab-agent" ] || { echo "错误：$SRC 下缺少 homelab-agent 二进制" >&2; exit 1; }
[ -d "$SRC/dist" ] || { echo "错误：$SRC 下缺少 dist 目录" >&2; exit 1; }

# ---- 探测数据分区：只按 fstype，不认设备名 ----
pick_data_root() {
  best=""
  bestkb=0
  while read -r _dev mnt fstype _opts _rest; do
    case "$fstype" in
      ext4|ext3|ext2|f2fs|xfs|btrfs|exfat|vfat) ;;
      *) continue ;;
    esac
    # 根、overlay、内存/虚拟文件系统所在的挂载点都不算数据盘
    case "$mnt" in
      /|/overlay|/rom|/tmp|/var|/dev|/proc|/sys|/run|/boot) continue ;;
    esac
    [ -w "$mnt" ] || continue
    kb=$(df -k "$mnt" 2>/dev/null | awk 'NR==2{print $4}')
    [ -n "$kb" ] || continue
    [ "$kb" -gt "$bestkb" ] 2>/dev/null || continue
    best="$mnt"
    bestkb="$kb"
  done < /proc/mounts
  echo "$best"
}

DATA_ROOT="${HOMELAB_DATA_ROOT:-$(pick_data_root)}"
if [ -z "$DATA_ROOT" ]; then
  DATA_ROOT=/overlay
  echo "警告：未探测到独立数据分区，库将落在 $DATA_ROOT（overlay 写满会掉盘、升级即丢）" >&2
fi
DATA_DIR="$DATA_ROOT/Software/HomeLab-OS"

echo "[1/7] 停止旧服务"
if [ -x /etc/init.d/homelab-agent ]; then
  /etc/init.d/homelab-agent stop 2>/dev/null || true
fi

echo "[2/7] 部署前端到 overlay"
echo "  数据目录: $DATA_DIR"
echo "  静态目录: $STATIC_DIR"
mkdir -p "$APP_DIR" "$DATA_DIR"
# 户型图是唯一需要跨版本保留的资产（GK41 有，M710Q 没有），先暂存
KEEP_FP=""
if [ -f "$DATA_DIR/dist/floorplan-layout.json" ]; then
  KEEP_FP=$DATA_DIR/dist/floorplan-layout.json
elif [ -f "$STATIC_DIR/floorplan-layout.json" ]; then
  KEEP_FP=$STATIC_DIR/floorplan-layout.json
fi
if [ -n "$KEEP_FP" ]; then
  cp -f "$KEEP_FP" /tmp/homelab-floorplan-layout.json
  echo "  暂存户型图: $KEEP_FP"
fi
# 回滚点只留一份 dist.old，不留 dist.bak
rm -rf "$APP_DIR/dist.old"
if [ -d "$STATIC_DIR" ]; then
  mv "$STATIC_DIR" "$APP_DIR/dist.old"
fi
mkdir -p "$STATIC_DIR"
cp -R "$SRC/dist/." "$STATIC_DIR/"
if [ -f /tmp/homelab-floorplan-layout.json ]; then
  cp -f /tmp/homelab-floorplan-layout.json "$STATIC_DIR/floorplan-layout.json"
  chown 1234:1234 "$STATIC_DIR/floorplan-layout.json" 2>/dev/null || true
  rm -f /tmp/homelab-floorplan-layout.json
fi

echo "[3/7] 全新安装：清掉旧库、旧缓存与旧备份"
# 库
rm -f "$DATA_DIR"/homelab-metrics.db "$DATA_DIR"/homelab-metrics.db-wal "$DATA_DIR"/homelab-metrics.db-shm
rm -f "$DATA_DIR"/homelab-config.db "$DATA_DIR"/homelab-config.db-wal "$DATA_DIR"/homelab-config.db-shm
# 口令与通知（登录口令在第 6 步重建）
rm -f "$DATA_DIR"/auth.json "$DATA_DIR"/notify.json "$DATA_DIR"/.homelab-initialized
# 旧前端与旧二进制副本：程序现在只在 /overlay/homelab-os/dist + /usr/local/bin/homelab-agent
rm -rf "$DATA_DIR"/dist "$DATA_DIR"/dist.old
rm -f "$DATA_DIR"/homelab-agent
# 旧备份（一律不留）
rm -f "$DATA_DIR"/site.json.bak "$DATA_DIR"/site.json.bak-*
rm -f "$DATA_DIR"/*.bak "$DATA_DIR"/*.old
# 测速历史与运行期缓存（启动后自动重建）
rm -f "$DATA_DIR"/speed-history.json "$DATA_DIR"/speedtest.json
rm -f "$DATA_DIR"/health-hours.json "$DATA_DIR"/port-history.json "$DATA_DIR"/rate-cache.json
rm -f "$DATA_DIR"/usage-cache.json "$DATA_DIR"/home-geo.json "$DATA_DIR"/control-devices.json
rm -f "$DATA_DIR"/wan-health.json "$DATA_DIR"/wan-series.ndjson "$DATA_DIR"/wan-isp.json
rm -rf "$DATA_DIR"/config-snapshots "$DATA_DIR"/traffic-hourly "$DATA_DIR"/wan-addresses
# 保留：site.json（站点声明）、ip-vendors.json（OUI 厂商库）、audit/（审计日志）、ssh/

echo "[4/7] 站点声明 site.json"
if [ -f "$DATA_DIR/site.json" ]; then
  echo "  保留现有 site.json（站点声明：机箱/AP/存储挂载，属已确认配置，不当历史数据清）"
  # 指标库已清空，流量统计起点必须跟着重置，否则面板会把「统计起点」显示成旧日期
  if grep -q '"trafficStatsSince"' "$DATA_DIR/site.json"; then
    # 用参数展开拼 +08:00，避免依赖 busybox sed 的 -E/-r 差异
    NOW=$(date +%Y-%m-%dT%H:%M:%S%z)
    NOW="${NOW%??}:${NOW#${NOW%??}}"
    sed -i "s|\"trafficStatsSince\": \"[^\"]*\"|\"trafficStatsSince\": \"$NOW\"|" "$DATA_DIR/site.json"
    echo "  trafficStatsSince 重置为 $NOW"
  fi
else
  cp -f "$SRC/site.example.json" "$DATA_DIR/site.json"
  echo "  已按 site.example.json 生成，需按实际设备核对 AP 与存储挂载"
fi

echo "[5/7] 安装二进制与启动参数"
# 用 cp + chmod 代替 install(1)：iStoreOS 的 busybox 不带 install
cp -f "$SRC/homelab-agent" "$BIN"
chmod 0755 "$BIN"

# HTTPS 监听：只在本机确实有 ACME 证书时才挂（443/80 被 uhttpd 占着，面板走独立端口）。
# 不认设备名、不写死域名——扫 /etc/acme/<域名>/fullchain.cer 与同名 key。
TLS_CERT=""
TLS_KEY=""
TLS_PORT=""
for c in /etc/acme/*/fullchain.cer; do
  [ -f "$c" ] || continue
  d="${c%/*}"
  k="$d/$(basename "$d").key"
  [ -f "$k" ] || continue
  TLS_CERT="$c"
  TLS_KEY="$k"
  TLS_PORT="${HOMELAB_TLS_PORT:-4181}"
  break
done

# 保留旧 env 里本脚本不管的附加项（如 MIHOMO_SECRET），自己管的行全部重写
KEEP_ENV=""
if [ -f "$ENVF" ]; then
  KEEP_ENV=$(grep -v -E '^HOMELAB_(PORT|STATIC_DIR|DATA_DIR|TLS_PORT|TLS_CERT|TLS_KEY)=' "$ENVF" 2>/dev/null || true)
fi

{
  echo "# HomeLab-OS 运行参数（install.sh 生成；改完执行 /etc/init.d/homelab-agent restart）"
  echo "HOMELAB_PORT=$PORT"
  echo "HOMELAB_STATIC_DIR=$STATIC_DIR"
  echo "HOMELAB_DATA_DIR=$DATA_DIR"
  if [ -n "$TLS_CERT" ]; then
    echo "# HTTPS 入口（证书由 ACME 续期，agent 会重读，不用重启）"
    echo "HOMELAB_TLS_PORT=$TLS_PORT"
    echo "HOMELAB_TLS_CERT=$TLS_CERT"
    echo "HOMELAB_TLS_KEY=$TLS_KEY"
  fi
  [ -n "$KEEP_ENV" ] && echo "$KEEP_ENV"
} > "$ENVF"
chmod 600 "$ENVF"
if [ -n "$TLS_CERT" ]; then
  echo "  HTTPS 监听: 0.0.0.0:$TLS_PORT  证书: $TLS_CERT"
else
  echo "  未发现 ACME 证书，只开 HTTP"
fi
cp -f "$SRC/homelab-agent.init" /etc/init.d/homelab-agent
chmod 0755 /etc/init.d/homelab-agent

echo "[6/7] 新建管理口令"
if [ -f "$DATA_DIR/auth.json" ]; then
  echo "  auth.json 已存在，跳过"
else
  printf '%s\n' "$PASSWORD" | "$BIN" --init-auth -out "$DATA_DIR/auth.json"
  echo "  已生成 $DATA_DIR/auth.json"
fi

echo "[7/7] 启用并启动"
/etc/init.d/homelab-agent enable
/etc/init.d/homelab-agent start
sleep 3
echo "--- 进程"
ps | grep -v grep | grep homelab-agent || echo "未发现进程"
echo "--- 端口"
netstat -lntp 2>/dev/null | grep ":$PORT" || true
echo "--- 健康检查"
curl -s -o /dev/null -w "http %{http_code}\n" "http://127.0.0.1:$PORT/" || true
echo "--- 落盘核对"
ls -l "$DATA_DIR" 2>/dev/null || true
echo "done"
