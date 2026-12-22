#!/bin/bash
# 官方镜像启动前按需安装 analysis-ik（版本须与 ES 一致）。
# 插件目录挂到 volume 后只装一次；已存在则跳过。
set -euo pipefail

PLUGIN_DIR=/usr/share/elasticsearch/plugins/analysis-ik
if [ ! -d "$PLUGIN_DIR" ]; then
  echo "installing analysis-ik 8.15.3 ..."
  elasticsearch-plugin install --batch \
    https://release.infinilabs.com/analysis-ik/stable/elasticsearch-analysis-ik-8.15.3.zip
fi

exec /usr/local/bin/docker-entrypoint.sh "$@"
