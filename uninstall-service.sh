#!/bin/bash
# iOS软件源管理系统 systemd 服务卸载脚本
# 使用方法：bash uninstall-service.sh [服务名]
# 示例：bash uninstall-service.sh go-source
SERVICE_NAME=${1:-go-source}
UNIT_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

echo "服务名称: $SERVICE_NAME"

if [ ! -f "$UNIT_FILE" ]; then
    echo "提示: 未找到 $UNIT_FILE，跳过"
    exit 0
fi
# 只卸载本程序生成的服务，避免误删系统服务
if ! grep -q "# managed-by: go-source" "$UNIT_FILE"; then
    echo "错误: $UNIT_FILE 不是本程序注册的服务，已取消"
    exit 1
fi
if [ "$(id -u)" != "0" ]; then
    echo "错误: 请使用 root 运行"
    exit 1
fi

systemctl stop "$SERVICE_NAME" 2>/dev/null
systemctl disable "$SERVICE_NAME" 2>/dev/null
rm -f "$UNIT_FILE"
systemctl daemon-reload
systemctl reset-failed 2>/dev/null

echo ""
echo "服务卸载完成！"
echo "校验: systemctl status $SERVICE_NAME（应提示 Unit could not be found）"
