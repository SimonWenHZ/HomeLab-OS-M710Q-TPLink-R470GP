#!/bin/sh
# 部署 homelab-os 到 M710Q（iStoreOS）。在 M710Q 上以 root 运行本脚本。
set -e

BASE=/mnt/sata1-4/Software/HomeLab-OS
SRC=$(cd "$(dirname "$0")" && pwd)

echo "[1/6] 停止旧服务"
if [ -x /etc/init.d/homelab-agent ]; then
  /etc/init.d/homelab-agent stop 2>/dev/null || true
fi

echo "[2/6] 备份旧二进制"
mkdir -p "$BASE"
if [ -f /usr/local/bin/homelab-agent ]; then
  cp -f /usr/local/bin/homelab-agent /usr/local/bin/homelab-agent.old
fi

echo "[3/6] 备份并替换 dist（只保留一份 dist.old）"
if [ -d "$BASE/dist" ]; then
  rm -rf "$BASE/dist.old"
  mv "$BASE/dist" "$BASE/dist.old"
fi
mkdir -p "$BASE/dist"
cp -R "$SRC/dist/." "$BASE/dist/"

echo "[4/6] 写入站点配置"
if [ -f "$BASE/site.json" ]; then
  cp -f "$BASE/site.json" "$BASE/site.json.bak"
fi
cp -f "$SRC/site.json" "$BASE/site.json"

echo "[5/6] 安装二进制与启动脚本"
install -m 0755 "$SRC/homelab-agent" /usr/local/bin/homelab-agent
install -m 0755 "$SRC/homelab-agent.init" /etc/init.d/homelab-agent

echo "[6/6] 启用并启动"
/etc/init.d/homelab-agent enable
/etc/init.d/homelab-agent start
sleep 3
echo "--- 进程"
ps | grep -v grep | grep homelab-agent || echo "未发现进程"
echo "--- 端口"
netstat -lntp 2>/dev/null | grep 4180 || true
echo "--- 健康检查"
curl -s -o /dev/null -w "http %{http_code}\n" http://127.0.0.1:4180/ || true
echo "done"
