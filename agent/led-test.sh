#!/bin/sh
# 15 秒磁盘读写压测：直读 /dev/sda（绕过缓存）+ 每轮向数据分区写 4MB 并 fsync。
# 只为看前面板那颗硬盘灯怎么闪，结束后删掉临时文件。
. /etc/homelab-agent.env
D="${HOMELAB_DATA_DIR:-/overlay}"
END=$(( $(date +%s) + 15 ))
i=0
echo "$(date +%T) start data=$D" >> /tmp/led-test.log
while [ "$(date +%s)" -lt "$END" ]; do
  i=$((i+1))
  skip=$(( 2000 + (i % 40) * 20 ))
  dd if=/dev/sda of=/dev/null bs=1M count=6 skip=$skip iflag=direct 2>/dev/null
  dd if=/dev/zero of="$D/.ledtest.bin" bs=1M count=4 conv=fsync 2>/dev/null
done
rm -f "$D/.ledtest.bin"
echo "$(date +%T) done loops=$i" >> /tmp/led-test.log
