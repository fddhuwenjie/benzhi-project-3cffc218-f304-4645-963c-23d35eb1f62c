# BENZHI_README

## 项目说明
- 项目：benzhi-project-3cffc218-f304-4645-963c-23d35eb1f62c
- 项目用途：ChronoEvidence Gate 为考古年代测定实验室提供样本交接、前处理、测量门禁、污染偏差闭环、独立复核和证据归档的一体化可追溯服务。
- Go 工具链：`golang:1.22`
- 前端工具链：无

## 项目描述
- 项目名称：ChronoEvidence Gate
- 项目介绍：面向考古年代测定实验室的样本污染证据审定服务，将样本接收、前处理取证、测量批次核验、污染偏差闭环、独立复核和结论封存组织为一条可追溯的资格签发流程。
- 项目概述：面向考古年代测定实验室的样本污染证据审定服务，将样本接收、前处理取证、测量批次核验、污染偏差闭环、独立复核和结论封存组织为一条可追溯的资格签发流程。
- 核心工作流：年代测定个案从草案建档开始，冻结样本来源与交接基线，完成前处理证据登记和测量批次核验；发现污染疑点时进入偏差处置并以复测证据关闭，随后由未参与执行的审核员独立复核，签发可发布结论并生成不可变证据清单，状态依次由 draft 推进到 baseline_locked、pretreatment_verified、measurement_verified、deviation_resolved、approved 和 archived。
- 对外接口：仅提供版本化 HTTP JSON API，包含个案命令、当前状态查询、证据清单和审计校验端点；服务支持 -addr=127.0.0.1:<port>，也可读取 PORT 并绑定 127.0.0.1:<PORT>，默认监听 127.0.0.1:19081，禁止默认绑定 0.0.0.0、8080、80 或 3000。

## 标准构建、运行和测试命令
进入容器后执行：
cd '/app' && GOTOOLCHAIN=local go build ./...

cd /app && GOTOOLCHAIN=local go run ./cmd/chronogate -self-check -addr=127.0.0.1:19081

cd '/app' && GOTOOLCHAIN=local go test ./...

## Docker 构建和进入容器
chmod +x build_benzhi_docker.sh

./build_benzhi_docker.sh benzhi-project-3cffc218-f304-4645-963c-23d35eb1f62c-amd64 linux/amd64

./build_benzhi_docker.sh benzhi-project-3cffc218-f304-4645-963c-23d35eb1f62c-arm64 linux/arm64

docker run -it benzhi-project-3cffc218-f304-4645-963c-23d35eb1f62c-amd64:latest

## 题目验证命令
1. 预期退出码 0：`go test ./...`
2. 预期退出码 0：`go run ./cmd/chronogate -self-check -addr=127.0.0.1:19081`
