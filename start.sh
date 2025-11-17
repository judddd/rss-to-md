#!/bin/bash

# RSS 转 Markdown 服务启动脚本

set -e

echo "=========================================="
echo "RSS 转 Markdown 服务"
echo "=========================================="

# 检查 Go 环境
if ! command -v go &> /dev/null; then
    echo "错误: 未找到 Go 环境，请先安装 Go 1.21+"
    exit 1
fi

# 检查配置文件
if [ ! -f "config.yaml" ]; then
    echo "警告: 未找到 config.yaml，将使用默认配置"
fi

# 下载依赖
echo "正在下载依赖..."
go mod download

# 启动服务
echo "正在启动服务..."
echo "访问地址: http://localhost:8080"
echo "按 Ctrl+C 停止服务"
echo ""

go run main.go

