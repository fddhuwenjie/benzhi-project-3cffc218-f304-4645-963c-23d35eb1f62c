# ChronoEvidence Gate

ChronoEvidence Gate 面向考古年代测定实验室，提供样本交接基线、前处理和测量批次核验、污染偏差闭环、独立复核签发及证据归档的可追溯 HTTP JSON API。

## 构建、运行与测试

```bash
go test ./...
go run ./cmd/chronogate -self-check -addr=127.0.0.1:19081
go run ./cmd/chronogate -addr=127.0.0.1:19081
```

服务默认监听 `127.0.0.1:19081`，可通过 `-addr` 或 `PORT` 配置回环端口，数据目录可由 `CHRONOGATE_DATA` 指定。

主要端点包括 `POST /v1/cases`、`GET /v1/cases/{case_id}`、`POST /v1/cases/{case_id}/custody`、`pretreatment`、`measurement`、`deviations`、`approve`、`archive`，以及 `GET /events`、`GET /evidence` 和 `GET /integrity`。

## 扩展证据载荷

建档可提供 `responsibility_matrix`，其中 `sampling_handoff`、`pretreatment` 和 `measurement` 均为 `operators` 的非空子集。所有个案、样本和人员标识在建档时去除首尾空白并检查重复，创建人必须属于 `operators`。

多样本交接使用 `data.samples`（也接受数组或 `data.custodies`），必须精确覆盖建档样本。多样本前处理使用 `data.samples`、数组或 `data.pretreatments`；每项包含 `sample_id`、带 `name`、`started_at`、`ended_at`、`reagent_lots` 的步骤、`blank_control`、`mass_before` 和 `mass_after`。单样本原有载荷仍然可用。

测量批次可通过 `sample_replicates` 提交每个样本的原始重复值，并同时提供 `reference_results`、`certified_reference_value`、`instrument_run_summary`、`blank_result`、`uncertainty` 和可选 `tolerance`。服务端固化均值、极差、重复性、标准物质偏差、阈值和规则版本；门禁失败会在同一 revision 自动生成开放阻塞偏差。

自动偏差通过原 `deviations` 入口按 `deviation_id` 依次补录 `containment`、`root_cause` 和 `corrective_action`。复测需提供新的 `instrument_run_id`、覆盖全部受影响样本的 `sample_replicates` 及标准物质原始值；每次失败或成功尝试都会保留。`reject` 复核必须提供结构化 `findings`，之后的 `approve` 必须以 `resolution_references` 覆盖最近一轮全部事项并引用当前证据 revision。

归档会持久化确定性证据清单。完整性查询返回交接、前处理、测量、偏差、复核和事件链各章节的预期摘要、实际摘要与校验结果；恢复时发现异常的个案会被隔离并拒绝写入。
