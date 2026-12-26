# RAG 离线评估数据集

> 配合 `internal/eval/command.go`、`internal/eval/metrics.go`、`internal/eval/types.go`、`internal/eval/report.go` 使用。
> 项目整体架构和代码阅读路线见根目录 `README.md`。

这套数据用于回答一个问题：**RAG 检索到底准不准**。它不影响线上用户，所有评测数据都写入独立的 `eval_user*` 命名空间。

## 1. 目录约定

```text
data/eval/
├── README.md                  # 本文件：标注规范 + 评估流程
├── dataset_example.json       # 5 条示例样本，对照学习标注格式
└── v<编号>/                   # 第 N 个实验的产物（./expr.sh N 生成）
    ├── manifest_v<编号>.json       # 题目清单 + 完整内容 + 参考答案 + ID
    ├── dataset_v<编号>.json        # 正式评估数据集（50 条）
    └── reports/               # 每次评估输出一对报告
        ├── eval_report_<timestamp>.json   # 程序可读的完整数据
        └── eval_report_<timestamp>.md     # 人类可读的 Markdown 摘要
```

实验数据由 `./expr.sh <编号>` 生成，落在 `data/eval/v<编号>/`。每个编号是一组独立实验（Milvus/BM25 命名空间为 `eval_user_v<编号>`），编号只代表第几次实验，与 Embedding 模型版本无关；生成物不入库（见 `.gitignore`）。

## 2. 数据流

```text
data/questions/*/*.md
        │  eval --prepare：LLM 解析 + Embedding
        ▼
Milvus（eval_user_v<编号>，持久化） + BM25（eval_user_v<编号>，进程内）
        │  同时导出
        ▼
v<编号>/manifest_v<编号>.json ──→ eval --gen-dataset ──→ v<编号>/dataset_v<编号>.json
                                                    │
                                                    ▼
                                      eval：逐条检索 + 算指标
                                                    │
                                                    ▼
                                      v<编号>/reports/*.json + *.md
```

`manifest_v<编号>.json` 既是“题目 ID 字典”，也是评估阶段 BM25 索引的来源；`dataset_v<编号>.json` 里的 `relevant_doc_ids` 必须引用 manifest 中的 ID。

## 3. 样本结构

每条样本对应 `internal/eval/types.go` 中的 `EvalSample`：

```json
{
  "id": "eval_001",
  "query": "Go goroutine 调度模型 GMP",
  "relevant_doc_ids": ["eval_go_005"],
  "topic": "Go",
  "difficulty": "easy",
  "note": "标注说明：什么算相关、什么不算"
}
```

| 字段 | 必填 | 说明 |
|---|---|---|
| `id` | 是 | 样本唯一 ID，建议 `eval_001` 这种带零填充的序号 |
| `query` | 是 | 模拟 Phase 1 输出的 `SearchQuery`，不是用户原始提问（见 §4） |
| `relevant_doc_ids` | 是 | 人工标注的相关题目 ID，必须来自 `manifest.json` |
| `topic` | 否 | 当前实际取值：`Go` / `MySQL` / `Redis` / `消息队列` / `分布式系统` |
| `difficulty` | 否 | `easy` / `medium` / `hard`，便于分组分析 |
| `note` | 否 | 标注理由，强烈建议填写 |

> 注意：manifest 里的 ID 形如 `eval_go_005`、`eval_mysql_001`，不是 `go_basic_001`。ID 由 `--prepare` 生成，引用错了会直接导致 Recall 为 0。

## 4. Query 怎么写：模拟 Phase 1 的 SearchQuery

RAG 流程是两阶段规划：

```text
用户简历/JD
  → Phase 1：LLM 规划出题方向 + 生成 SearchQuery
  → Phase 2：用 SearchQuery 做 RAG 检索
                 ↑
          评估的就是这一步
```

Phase 1 的检索词字段 `QuestionDirection.SearchQuery` 定义在 [internal/entity/question.go](../../internal/entity/question.go)，由 `internal/agent/question_planner.go` 生成，最终在 `internal/graph/question_plan.go` 阶段 3 被用于检索。

**Query 必须模拟 Phase 1 的输出**，而不是用户的原始提问。Phase 1 输出特点：

- 是**关键词组合**而非完整问句，如 `"Go goroutine 调度模型 GMP"`；
- 包含**技术名词**和**子领域**，如 `"MySQL InnoDB 索引 B+树 聚簇索引"`；
- 长度通常 10-30 个汉字 + 几个英文术语。

不要写成：

- ❌ `"什么是 goroutine？"`（用户原始提问风格）
- ❌ `"Go"`（太宽泛）
- ❌ `"请详细解释 Go 语言中 goroutine 的调度模型，包括 GMP 三个组件的协作机制"`（太长太完整）

要写成：

- ✅ `"Go goroutine 调度模型 GMP"`
- ✅ `"MySQL 事务 ACID 原理 MVCC 实现"`
- ✅ `"分布式系统 CAP 定理 BASE 一致性"`

要查看 Phase 1 生成的实际检索词，可在调试器中启动 Web 后端，从前端发起面试，在 `internal/graph/question_plan.go` 的 `query := dir.SearchQuery` 处设置断点，查看 `dir.SearchQuery`。

> 当前 `dataset_v<编号>.json` 是 `--gen-dataset` 自动生成的，query 基本就是题目原文（例如 `"1.1 什么是分布式系统"`）。这种 query 和库内内容高度重合，指标会明显偏乐观，MRR 经常是 1.0。它适合做**流程自检/回归**，不适合作为真实用户检索效果的最终结论。要做有说服力的评测，请按本节规范人工改写 query。

## 5. 相关性怎么判定

只要满足以下**任一**条件，就标 `relevant`：

1. **题目本身就是 query 想问的**（最常见）
   - query: `"MySQL 事务 ACID MVCC 实现"`
   - relevant: `eval_mysql_002`（题目内容就是 ACID 和 MVCC）

2. **题目的 follow-up 涵盖 query**
   - query: `"MySQL 间隙锁 幻读"`
   - relevant: `eval_mysql_002`（follow-up 包含“幻读在 RR 隔离级别下是怎么解决的”）

3. **题目的参考答案完整回答了 query**
   - query: `"MySQL 半同步复制"`
   - relevant: `eval_mysql_004`（reference 涵盖了半同步复制）

**不要**因为下面这些理由就标 relevant：

- 题目跟 query 是同一个大领域（同样是 MySQL，但讲索引 vs 讲事务，不算）；
- 题目偶尔提到 query 里的某个词（如 `eval_mysql_001` 提到 “InnoDB” 但讲的是索引）；
- 题目跟 query “有点关系”（如 `"Go 内存模型"` 和 `"Go GC"`，不算）。

宁可标得严一些。评估的目的是发现**真正的检索失败**，标得太宽会让指标虚高。

## 6. 数据集规模建议

| 规模 | 用途 | 标注成本 |
|---|---|---|
| 5-10 条 | 跑通流程 / smoke test | 30 分钟 |
| 20-30 条 | MVP 评估，能反映明显问题 | 2 小时 |
| 50-100 条 | 上线前 baseline，能做 A/B 对比 | 半天-一天 |
| 200+ 条 | 长期监控，需要按 topic 分层抽样 | 1-2 天 |

建议起步规模：**50 条左右**，覆盖 5 个领域（Go / MySQL / Redis / 消息队列 / 分布式系统），每个领域 10 条左右，难度分布按 easy:medium:hard ≈ 3:5:2。

## 7. 快速上手：从零跑通 RAG 离线评估

### 前置条件

**1. Docker Desktop 已启动，Milvus 正常**

```bash
docker compose up -d --wait
docker compose ps
```

5 个容器都应为 `running` / `healthy`。如果当前 shell 没有 Docker 权限：

```bash
sg docker -c "docker compose up -d --wait"
```

**2. 配置 LLM API Key**

评估的 prepare 阶段需要调用 LLM 解析题库，评估阶段需要调用 Embedding / Rerank API。配置在项目根目录 `.env`，不是 `config.yaml`：

```bash
cp .env.example .env
# 编辑 .env，填入：
# DASHSCOPE_API_KEY=sk-...
```

**3. Go 环境**

```bash
go version   # 需要 Go 1.26+
```

### Step 1：准备评估环境

```bash
go run . eval --prepare -user eval_user_v<编号> -manifest data/eval/v<编号>/manifest_v<编号>.json
```

它会：

1. 扫描 `data/questions/*/*.md`；
2. 用 LLM 把 Markdown 解析成结构化题目；
3. 写入 Milvus（默认 `eval_user`，可用 `-user` 指定命名空间；`expr.sh` 会传 `eval_user_v<编号>`）和进程内 BM25（BM25 不持久化，评估阶段会从 manifest 重建）；
4. 导出 `data/eval/v<编号>/manifest_v<编号>.json`。

**预计耗时**：5-15 分钟，取决于 LLM 响应速度。

**成功标志**（数字以实际输出为准）：

```text
[Prepare] 找到 5 个 MD 题库文件
[Prepare] ✓ distributed_interview.md: 40 道题写入 Milvus
[Prepare] ✓ go_interview.md: 113 道题写入 Milvus
[Prepare] ✓ mq_interview.md: 45 道题写入 Milvus
[Prepare] ✓ mysql_interview.md: 66 道题写入 Milvus
[Prepare] ✓ redis_interview.md: 48 道题写入 Milvus

======== Prepare 完成 ========
题目总数:   312
  distributed: 40 道
  go: 113 道
  mq: 45 道
  mysql: 66 道
  redis: 48 道
Manifest:   data/eval/v<编号>/manifest_v<编号>.json
```

**注意事项**：

- `--prepare` 会先删除当前 `-user`（默认 `eval_user`）命名空间的旧数据，再重新写入；不会影响真实用户题库或其他评估命名空间。
- 多个实验可给 `--prepare`、评估命令传不同的 `-user` 隔离 Milvus/BM25 数据，例如 `-user eval_user_v<编号>`；同一份实验的 `--prepare` 与评估必须使用同一个 `-user`，且 `-manifest` 要与该命名空间的数据对应。所有命名空间共用同一个 collection，Embedding 模型和维度必须一致。
- 某段解析失败通常会自动跳过，题目数量可能少于预期；可以重跑。
- 重新 `--prepare` 后如果题目顺序/数量变化，manifest 的 ID 可能变化，旧 `dataset_v<编号>.json` 需要重新生成或重新标注。
- 卡在“找到 5 个 MD 题库文件”不动，优先检查 Docker/Milvus：`docker compose ps`。

### Step 2：自动生成评估数据集

```bash
go run . eval --gen-dataset -manifest data/eval/v<编号>/manifest_v<编号>.json -dataset data/eval/v<编号>/dataset_v<编号>.json
```

默认生成 50 条样本，覆盖 5 个 topic。可以调整数量：

```bash
go run . eval --gen-dataset -manifest data/eval/v<编号>/manifest_v<编号>.json -dataset data/eval/v<编号>/dataset_v<编号>.json -sample-count 100
```

**预计耗时**：几秒钟，纯本地计算，不调用 LLM。

**成功标志**：生成/覆盖 `data/eval/v<编号>/dataset_v<编号>.json`。

> 自动生成适合快速跑通流程。要得到可信的评测结论，建议基于 manifest 人工挑选 query 并标注 `relevant_doc_ids`，可以参考 `dataset_example.json`。

### Step 3：执行评估，生成报告

```bash
go run . eval -user eval_user_v<编号> \
    -manifest data/eval/v<编号>/manifest_v<编号>.json \
    -dataset data/eval/v<编号>/dataset_v<编号>.json \
    -out data/eval/v<编号>/reports \
    -note "baseline"
```

**预计耗时**：约 1 分钟（50 条样本，每条执行 Milvus + BM25 检索和 Rerank）。

Rerank 策略来自 `.env` 的 `RERANKER_TYPE`，默认 `cross-encoder`。临时关闭 Rerank 做对比：

```bash
go run . eval -user eval_user_v<编号> -manifest data/eval/v<编号>/manifest_v<编号>.json \
  -dataset data/eval/v<编号>/dataset_v<编号>.json -out data/eval/v<编号>/reports -skip-rerank -note "no-rerank"
```

**成功标志**：

```text
data/eval/v<编号>/reports/
├── eval_report_20260513_170013.json
└── eval_report_20260513_170013.md
```

查看 Markdown 报告：

```bash
cat data/eval/v<编号>/reports/eval_report_*.md
```

报告包含：

- 配置快照（Embedding 模型、TopK、BM25 参数、Reranker 类型、实验备注）；
- 整体 `Recall@10`、`Recall@20`、`MRR`；
- 按 topic 分组指标；
- 按 difficulty 分组指标；
- Worst-10 异常样本（按 `Recall@10` 升序）。

### 分实验脚本

使用 `expr.sh` 可以把每个实验的所有产物放到独立目录，并用独立 `user_id` 隔离 Milvus/BM25 索引：

```bash
./expr.sh <编号>                 # prepare -> gen-dataset -> eval，产物在 data/eval/v<编号>/
./expr.sh <编号> prepare         # 只重建第 N 个实验的索引和 manifest_v<编号>.json
./expr.sh <编号> dataset         # 只生成 dataset_v<编号>.json
./expr.sh <编号> eval            # 只跑评估，报告在 data/eval/v<编号>/reports/
```

脚本使用 `eval_user_v<编号>` 作为评估命名空间，不会清空其他实验的数据；`RERANKER_TYPE` 按 `.env` 或命令行环境变量生效，备注默认是 `v<编号>`，可用 `NOTE="..." ./expr.sh <编号> eval` 覆盖。

### 完整流程一键执行

```bash
# 1. 启动基础设施
docker compose up -d --wait

# 2. 准备 → 生成数据集 → 评估（按实验编号写到 data/eval/v<编号>/）
./expr.sh <编号>

# 3. 查看报告
cat data/eval/v<编号>/reports/eval_report_*.md
```

## 8. 怎么做 A/B 对比

核心思路：**同一份数据集，只改一个变量，跑两次，对比两份报告**。

```bash
# A: 基线（按 .env 的 Reranker 配置）
go run . eval -user eval_user_v<编号> -manifest data/eval/v<编号>/manifest_v<编号>.json \
  -dataset data/eval/v<编号>/dataset_v<编号>.json -out data/eval/v<编号>/reports -note "with-rerank"

# B: 关闭 Rerank
go run . eval -user eval_user_v<编号> -manifest data/eval/v<编号>/manifest_v<编号>.json \
  -dataset data/eval/v<编号>/dataset_v<编号>.json -out data/eval/v<编号>/reports -skip-rerank -note "no-rerank"
```

对比时重点看：

- `Config`：两次实验的参数差异（Embedding、TopK、BM25 k1/b、RerankerType、Note）；
- `Overall`：Recall@10 / Recall@20 / MRR 的整体变化；
- `WorstSamples`：哪些 query 在改动后排名变好/变差。

如果要调 TopK 做实验，改 `internal/eval/execute.go` 里的 `evalTopK`，它同时用于向量检索、BM25、重排和报告配置（当前为 20）。注意线上检索的 TopK 是 10，评估用 20 是为了避免 Rerank 截断压低 Recall@20，两者不要混为一谈。

## 9. 常见问题

**Q: `manifest 为空，请先运行 eval --prepare`？**

先执行 `./expr.sh <编号> prepare`，确认对应的 `data/eval/v<编号>/manifest_v<编号>.json` 已生成且非空。

**Q: Recall 全是 0？**

优先检查 `relevant_doc_ids` 是否来自当前 `manifest.json`。重新 `--prepare` 后 ID 可能变化，旧数据集会全部对不上。

**Q: MRR 一直是 1.0，指标是不是太好了？**

当前 `dataset_v<编号>.json` 是自动生成的，query 基本等于题目原文，第一名命中很常见。这是数据构造导致的乐观偏差，不代表真实用户 query 的效果。

**Q: 评估会污染我的题库吗？**

不会。评测使用 `eval_user*` 命名空间（`expr.sh` 按实验编号使用 `eval_user_v<编号>`），`--prepare` 只删除当前 `-user` 下的数据，不碰真实用户和其他实验。

**Q: 为什么评估要用 20 路召回，线上是 10？**

评估阶段把 `VectorTopK` / `BM25TopK` / `RerankTopN` 设为 20，是为了完整观察 Recall@20，并避免 Rerank 过早截断。线上检索的 TopK 是 10，改评估参数时不要直接套到线上。
