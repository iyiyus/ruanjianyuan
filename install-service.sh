#!/bin/bash
# iOS软件源管理系统 systemd 服务注册脚本（开机自启 + 崩溃自动拉起）
# 使用方法：bash install-service.sh [程序目录] [服务名]
# 示例：bash install-service.sh /www/wwwroot/go-source go-source
SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
DEPLOY_DIR=${1:-$SCRIPT_DIR}
SERVICE_NAME=${2:-go-source}
DEPLOY_DIR=$(cd "$DEPLOY_DIR" 2>/dev/null && pwd)

if [ -z "$DEPLOY_DIR" ]; then
    echo "错误: 程序目录不存在"
    exit 1
fi
if ! [[ "$SERVICE_NAME" =~ ^[A-Za-z0-9][A-Za-z0-9_.@-]{0,63}$ ]]; then
    echo "错误: 服务名只能包含字母、数字、下划线、点、@ 和中划线"
    exit 1
fi
if [ "$(id -u)" != "0" ]; then
    echo "错误: 请使用 root 运行"
    exit 1
fi

# 自动查找二进制：source（Release 包）/ go-source-linux / go-source，兼容放在 backend 子目录
SERVER_BIN=""
for dir in "$DEPLOY_DIR" "$DEPLOY_DIR/backend"; do
    for name in source go-source-linux go-source; do
        if [ -f "$dir/$name" ]; then
            SERVER_BIN="$dir/$name"
            break 2
        fi
    done
done
if [ -z "$SERVER_BIN" ]; then
    echo "错误: 在 $DEPLOY_DIR 下未找到 source、go-source-linux 或 go-source，请先上传后端二进制文件"
    exit 1
fi
WORK_DIR=$(dirname "$SERVER_BIN")
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

# 任一 unit 目录存在非本程序生成的同名服务，拒绝覆盖（防止顶替 cron、sshd 等系统服务）
for unit_dir in /etc/systemd/system /run/systemd/system /lib/systemd/system /usr/lib/systemd/system; do
    f="$unit_dir/${SERVICE_NAME}.service"
    if [ -f "$f" ] && ! grep -q "# managed-by: go-source" "$f"; then
        echo "错误: 已存在同名系统服务 $f，请换一个服务名"
        exit 1
    fi
done
if [ -e "/etc/init.d/${SERVICE_NAME}" ]; then
    echo "错误: 已存在同名 SysV 服务 /etc/init.d/${SERVICE_NAME}，请换一个服务名"
    exit 1
fi
for p in $(systemctl show -p FragmentPath -p SourcePath --value "${SERVICE_NAME}.service" 2>/dev/null); do
    if [ "$p" != "$UNIT_FILE" ]; then
        echo "错误: 已存在同名系统服务 $p，请换一个服务名"
        exit 1
    fi
done

echo "程序目录: $WORK_DIR"
echo "服务名称: $SERVICE_NAME"
echo "二进制路径: $SERVER_BIN"

chmod +x "$SERVER_BIN"

cat > "$UNIT_FILE" << EOF
# managed-by: go-source
[Unit]
Description=iOS软件源管理系统 (${SERVICE_NAME})
After=network.target mysql.service mysqld.service mariadb.service

[Service]
Type=simple
WorkingDirectory=${WORK_DIR}
ExecStart="${SERVER_BIN}"
Restart=always
RestartSec=5
EnvironmentFile=-${WORK_DIR}/.env

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable "$SERVICE_NAME"
systemctl restart "$SERVICE_NAME"

echo ""
echo "服务注册完成！"
echo "查看状态: systemctl status $SERVICE_NAME"
echo "查看日志: journalctl -u $SERVICE_NAME -f"
