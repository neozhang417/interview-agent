# InterviewAgent - AI 模拟面试系统

基于 Go + [Eino](https://github.com/cloudwego/eino) 构建的 AI 模拟面试系统。后端提供 WebSocket / HTTP 接口，支持多 Agent 协作、RAG 多路召回、动态难度调节、Agent 记忆、MCP 工具、Skill 技能系统，以及面试评估报告和复习规划。

> 阅读建议：如果你手上有方案设计文档，不要按章节编号一条条啃。先看「系统架构」，再按「运行时调用链」对照代码；每一章都落到具体文件和函数上，见 [方案设计 ↔ 代码对照](#方案设计--代码对照)。

## 系统架构

```
用户交互层
  ┌──────────────────────┐        ┌──────────────────────┐
  │ Web 前端 (React/Vite) │        │ CLI (chat/interview) │
  │  :5173               │        │  ./bin/interview-agent│
  └──────────┬───────────┘        └──────────┬───────────┘
             │ HTTP / WebSocket              │
             ▼                               ▼
接入层
  ┌──────────────────────────────────────────────────────┐
  │ server/handler                                     │
  │  /api/register  /api/login  /ws  /health             │
  │  JWT 鉴权 → WSSession → 消息分发                      │
  └──────────────────────────┬───────────────────────────┘
                             ▼
编排层
  ┌──────────────────────────────────────────────────────┐
  │ server/graph/orchestrator.go                       │
  │  Eino compose.Graph DAG                              │
  │  JD 分析 → 简历匹配 → 出题规划 → 模拟面试             │
  │       → 低分巩固 → 评估报告 → 复习规划                │
  └──────────────────────────┬───────────────────────────┘
                             ▼
能力层
  ┌──────────────┬──────────────┬──────────────┬──────────┐
  │ Agent        │ RAG          │ Memory       │ MCP/Skill│
  │ 7 个专职 Agent│ Milvus+BM25  │ Redis+MySQL  │ Playwright│
  │              │ RRF+Rerank   │ 短期+长期     │ GitHub   │
  └──────────────┴──────────────┴──────────────┴──────────┘
                             ▼
基础设施层（docker compose）
  ┌───────────┬───────────┬───────────┬───────────┬──────────┐
  │  Milvus   │   etcd    │   MinIO   │   Redis   │  MySQL   │
  │ 向量数据库  │ Milvus 依赖│ Milvus 依赖│ 会话缓存   │ 持久化    │
  └───────────┴───────────┴───────────┴───────────┴──────────┘
```

两个入口共用同一套能力层：

- `runWeb()`：生产/演示入口，启动 `:9090` 的 HTTP + WebSocket 服务。
- `runChat()` / `runInterview()`：本地 CLI 调试入口，不经过 HTTP 层。

## 核心能力

| 能力 | 实现要点 |
|---|---|
| 多 Agent 协作 | 7 个专职 Agent：Chat / JD 分析 / 简历匹配 / 出题规划 / 面试官 / 评估 / 复习规划；面试流程由 Eino Graph DAG 编排 |
| RAG 多路召回 | Milvus 向量检索 + BM25 关键词检索 → RRF 融合 → Rerank（默认 `gte-rerank-v2`，可切 LLM 或关闭） |
| RAG 质量评估 | Faithfulness / Relevance / Completeness 三维指标；`eval.go` 提供离线评估命令 |
| 动态难度调节 | 连续答对 ≥2 题升难度，连续答错 ≥2 题降难度；每个阶段从 medium 重新开始 |
| Agent 记忆 | 短期：Redis 滑动窗口；长期：MySQL 用户画像、薄弱点、面试记录；`CombinedStore` 组合读写 |
| MCP 集成 | Playwright MCP 抓取 JS 渲染的招聘页面；GitHub 搜索为复习计划推荐开源项目 |
| Skill 技能系统 | `quick_quiz`、`concept_tutor`、`project_highlight`、`tech_compare`，由 `SkillRegistry` 按意图匹配 |
| 用户认证 | 用户名/密码 + bcrypt 哈希 + JWT（HS256，7 天有效）；WebSocket 通过 `?token=` 鉴权 |
| 题库上传 | SHA-256 去重；同用户 + 同文件名 + 同内容跳过；同文件名不同内容覆盖旧题；Milvus/BM25 按 `user_id` 隔离 |

## 快速开始

### 1. 环境准备

| 工具 | 版本/说明 |
|---|---|
| Go | 1.26+（`go.mod` 当前为 `go 1.26.1`） |
| Node.js | 18+，用于 `npx @playwright/mcp` 网页抓取 |
| Docker Desktop | 已启动，包含 Compose 插件 |
| 通义千问 API Key | 在 [DashScope 控制台](https://dashscope.console.aliyun.com/) 创建，`sk-` 开头 |

```bash
go version
node --version
docker --version
docker compose version
```

### 2. 配置环境变量

```bash
cp .env.example .env
```

编辑 `.env`，至少填入：

```dotenv
DASHSCOPE_API_KEY=sk-你的真实key
```

其余地址保持默认即可，它们与 `docker-compose.yml` 的端口一一对应。`.env` 含密钥，不要提交到仓库。

### 3. 启动基础设施

```bash
docker compose up -d --wait
docker compose ps
```

首次启动需要拉取镜像，Milvus 启动较慢，耐心等 1~3 分钟。最终 5 个容器都应为 `running` / `healthy`。

如果当前 shell 没有 Docker 权限（`permission denied /var/run/docker.sock`）：

```bash
# 临时方案：用 docker 组执行
sg docker -c "docker compose up -d --wait"

# 永久方案：加入 docker 组后重新登录
sudo usermod -aG docker "$USER"
```

### 4. 编译并启动后端

```bash
go mod download
go build -o bin/interview-agent .
./bin/interview-agent web
```

也可以直接运行：

```bash
go run . web
```

启动成功后：

```text
[Web] 服务器启动: http://localhost:9090
[Web] 前端请访问: http://localhost:5173
```

验证健康检查：

```bash
curl http://localhost:9090/health
```

> 注意：编译必须使用 `.`（整个包），不要用 `main.go` 单文件编译。`eval.go` 也在 `main` 包里，只编译 `main.go` 会报 `undefined: runEval`。

### 5. 启动前端

前端是独立仓库（例如与本项目同级的 `interview-agent-web`）：

```bash
cd ../interview-agent-web
npm install
npm run dev
```

访问 http://localhost:5173。Vite 会把 `/api` 和 `/ws` 代理到 `http://localhost:9090`。

### 6. 使用流程

1. 注册 / 登录。
2. 可选：上传题库（PDF / TXT / MD / DOCX），系统解析、去重并写入 Milvus + BM25。
3. 输入 JD 和简历，开始面试。JD 支持 URL 抓取、文件上传、手动粘贴。
4. 面试结束后查看评估报告和复习规划。

> 招聘网站普遍有登录墙/反爬，URL 抓取失败时请改用文件上传或手动粘贴。

### CLI 模式

```bash
go run .                 # 默认聊天模式
go run . chat            # 聊天模式（显式）
go run . interview       # 直接进入命令行面试
go run . web             # Web 服务
go run . load-data <file> # 加载单个题库文件到 Milvus
go run . eval -h         # RAG 离线评估
```

## 项目结构

```text
interview-agent/
├── main.go                      # CLI 入口 + runWeb()
├── eval.go                      # RAG 离线评估子命令
├── common/                      # 公共逻辑（JSON/字符串/转换/HTTP 工具）
├── entity/                      # 数据模型（面试、记忆、用户画像）
├── dao/                         # MySQL 数据访问
├── redis/                       # Redis + 读穿缓存（CombinedStore）
├── cache/                       # 进程内缓存（预留 L1 + MemoryStore）
├── server/
│   ├── agent/                   # 7 个 Agent + 意图路由器
│   │   ├── prompts/             # 每份系统提示词一个 Markdown 文件
│   │   ├── prompts.go           # 嵌入提示词并渲染面试上下文
│   │   ├── chat_agent.go
│   │   ├── jd_analyzer.go
│   │   ├── resume_matcher.go
│   │   ├── question_planner.go  # 出题规划 + AdjustDifficulty
│   │   ├── interviewer.go       # 提问/评分/追问/流式输出
│   │   ├── evaluator.go
│   │   ├── review_planner.go
│   │   └── router.go
│   ├── auth/                    # bcrypt + JWT + HTTP handler
│   ├── config/                  # 环境变量 + ChatModel 工厂
│   ├── graph/                   # Eino Graph 编排、阶段调度、候选池
│   │   ├── orchestrator.go
│   │   ├── stage_scheduler.go
│   │   └── question_pool.go
│   ├── handler/                 # HTTP/WebSocket 服务与会话分发
│   │   ├── server.go
│   │   └── ws_handler.go
│   ├── loader/                  # PDF/DOCX/MD 解析、网页抓取、题库解析
│   ├── mcp/                     # Playwright 网页抓取、GitHub 搜索
│   ├── memory/                  # 短期/长期记忆 + Store 接口
│   ├── rag/                     # Embedding、Milvus、BM25、RRF、Rerank、评估
│   └── skill/                   # 4 个 Skill + 注册中心
├── data/
│   ├── questions/               # 5 个 Markdown 题库（Go/MySQL/Redis/MQ/分布式）
│   └── eval/                    # 评估数据集、manifest、报告
├── docker-compose.yml           # Milvus + etcd + MinIO + Redis + MySQL
├── .env.example
├── Makefile
├── start.sh                     # 本地一键启动（基础设施 + 后端）
└── README.md
```

## 修改 Agent 系统提示词

在 [server/agent/prompts/](server/agent/prompts/) 编辑对应的 `.md` 文件。文件正文会直接发给模型，请保留结构化输出的 JSON 字段名。出题规划分为两个阶段，`direction_planner.md` 规划考点，`question_assembler.md` 生成题目。

只有 [interviewer.md](server/agent/prompts/interviewer.md) 使用 Go 模板。提问、流式提问和追问共用这份模板。编辑时保留岗位、题号、总题数和难度变量，以及控制候选人画像显示的 `{{if .CandidateProfile}}…{{end}}`。

修改后运行 `go test ./server/agent` 检查提示词。提示词由 `go:embed` 编入程序，重新运行 `./start.sh` 会检测文件改动并重新编译。使用 Docker 时需重新构建镜像并启动新容器。

## 运行时调用链（推荐阅读顺序）

不要按目录树从左到右读。按一次真实请求的路径读，每一层只追三件事：**输入从哪来、调了哪个能力、输出写回哪里**。

### 第 1 站：启动装配

`main.go` `runWeb()`

这里把全部依赖手工组装起来（没有 DI 容器）：

```text
config.Load
  → NewChatModel
  → Redis / MySQL
  → RedisStore + MySQLStore → CombinedStore
  → Embedder → MilvusStore
  → BM25Manager
  → MCP: Playwright / GitHub
  → AuthService
  → ChatAgent + IntentRouter
  → SkillRegistry（注册 4 个 Skill）
  → handler.NewServer(...)
  → server.Start(":9090")
```

读完后你应该能回答：**系统有哪些外部依赖？每个依赖被注入到哪个组件？**

### 第 2 站：HTTP / WebSocket 接入

`server/handler/server.go:57` `Start()`

路由很少：

| 路由 | 作用 |
|---|---|
| `POST /api/register` | 注册，返回 JWT |
| `POST /api/login` | 登录，返回 JWT |
| `GET /ws?token=...` | WebSocket 主通道，JWT 校验在 `server.go:73` |
| `GET /health` | 健康检查 |

### 第 3 站：会话分发

`server/handler/ws_handler.go:69` `Run()`

按消息类型分发：

| 客户端消息 | 处理方法 |
|---|---|
| `chat` | `handleChat`（普通聊天 / Skill） |
| `start_interview` | `handleStartInterview` → `orchestrator.RunInterview` |
| `answer` | `handleAnswer`（把答案塞进 `answerCh`） |
| `upload_questions` | `handleUploadQuestions` |
| `quit_interview` | `handleQuitInterview` |

面试是“人在环”的阻塞交互：`handleStartInterview` 在 `:194` 创建 `answerCh`，编排层需要用户回答时从 channel 读取，前端发 `answer` 再写入 channel。

### 第 4 站：Graph 编排

`server/graph/orchestrator.go:143` `RunInterview()`

这里能一次看清整个面试主流程：

```text
START
  → jd_analysis      (nodeJDAnalysis,   :200)
  → resume_match     (nodeResumeMatch,  :223)
  → question_plan    (nodeQuestionPlan, :242)
  → interview        (nodeInterview,    :414)
  → [条件分支] 用户中途退出 → END
  → weak_review      (nodeWeakReview,   :569)
  → evaluation       (nodeEvaluation,   :648)
  → review_plan      (nodeReviewPlan,   :671)
  → END
```

Graph 的节点和边在 `:147-180`。注意 `interview` 之后是 `AddBranch`，不是普通边。

### 第 5 站：单个阶段怎么工作

挑这三个节点读即可覆盖大部分机制：

- `nodeQuestionPlan`：RAG 检索 + 出题规划；看它怎么把 JD/简历/题库拼成 prompt。
- `nodeInterview`：动态难度 + 短期记忆 + 逐题评分 + 追问。
- `nodeEvaluation`：汇总 QAHistory，生成报告并写长期记忆。

每个节点都围绕 `interviewCtx` 读写，回调 `InterviewCallbacks` 负责把阶段变化、题目、评分推给前端。

### 第 6 站：旁路能力

主线之外，按需读：

- `handleChat`（`ws_handler.go:102`）：普通聊天、意图路由、Skill 匹配。
- `handleUploadQuestions`（`ws_handler.go:280`）：文件 hash 去重、LLM 解析、Milvus/BM25 写入。
- `server/auth/*`：注册、登录、JWT 校验。
- `server/memory/*`：短期/长期记忆的读写接口与实现。

### 第一章（系统架构）怎么对照

方案设计第一章通常讲“分层 + 模块边界”，对应关系就是：

| 设计分层 | 代码位置 |
|---|---|
| 用户交互层 | `main.go`、`server/handler/` |
| Agent 编排层 | `server/graph/orchestrator.go` |
| 基础能力层 | `server/agent/`、`server/rag/`、`server/memory/`、`server/mcp/`、`server/skill/` |
| 基础设施层 | `docker-compose.yml`、`server/config/` |

把这一章和上面 6 站对上，第一章就读完了；剩下的章节再按下面的对照表深入。

## 方案设计 ↔ 代码对照

| # | 设计章节 | 主要代码 | 阅读重点 |
|---|---|---|---|
| 1 | 系统架构设计 | `main.go`、`handler/server.go`、`graph/orchestrator.go` | 分层、依赖装配、请求入口 |
| 2 | 多 Agent 协作设计 | `server/agent/*`、`orchestrator.go:147-180` | Agent 职责边界、Graph 节点/边、上下文传递 |
| 3 | RAG 多路召回方案 | `rag/retriever_vector.go`、`retriever_bm25.go`、`fusion.go`、`rerank.go` | 两路召回、RRF 公式、Rerank 策略 |
| 4 | RAG 检索评估体系 | `rag/evaluation*.go`、`eval.go`、`data/eval/` | 三维指标、数据集/manifest、离线评估流程 |
| 5 | Agent 记忆系统 | `server/memory/*` | 短期窗口、长期画像、Redis/MySQL 组合 |
| 6 | 动态难度调节与 MCP | `agent/question_planner.go:170`、`graph/stage_scheduler.go`、`server/mcp/*` | 连对/连错升降档、阶段重置、MCP 工具调用 |
| 7 | Skill 技能系统 | `server/skill/*`、`ws_handler.go:102` | 意图匹配、技能会话状态、超时/退出 |
| 8 | 用户认证系统 | `server/auth/*`、`handler/server.go:73` | bcrypt、JWT 签发/校验、WS token |
| 9 | 题库上传去重与隔离 | `ws_handler.go:280`、`rag/retriever_vector.go:231/241` | SHA-256 去重、覆盖更新、`user_id` 过滤 |

推荐顺序：**1 → 2 → 3 → 5 → 6 → 4 → 9 → 7 → 8**。

- 1、2、3、5 是主干：架构、协作、召回、记忆。
- 6 依赖 2 和 3，放在它们后面。
- 4 是 3 的评估闭环，可以在读完 3 后单独看。
- 9 是题库数据入口，7、8 是支线能力，最后看即可。

## Web API 与 WebSocket 协议

### HTTP

```http
POST /api/register
Content-Type: application/json

{"username":"alice","password":"123456"}
```

```json
{"token":"<jwt>","username":"alice"}
```

登录接口 `POST /api/login` 的请求/响应格式相同。失败时返回 `{"error":"..."}`。

### WebSocket

连接：`ws://localhost:9090/ws?token=<jwt>`

客户端消息：

```json
{"type":"chat","content":"你好"}
{"type":"start_interview","jd":"...","resume":"..."}
{"type":"answer","content":"我的回答"}
{"type":"upload_questions","filename":"go.md","data":"<base64>"}
{"type":"quit_interview"}
```

服务端消息类型：

| type | 含义 |
|---|---|
| `chat_reply` | 聊天回复 |
| `stage_change` | 阶段变化 |
| `question` | 面试题 |
| `score` | 单题评分/反馈 |
| `report` | 评估报告 |
| `review_plan` | 复习计划 |
| `upload_result` | 题库上传结果 |
| `interview_complete` | 面试结束 |
| `error` | 错误 |

JD/简历附件在 `chat` / `start_interview` 中用 `[FILE:filename]base64` 形式传递，后端 `resolveInput` / `ParseBase64File` 负责解码和解析；题库上传则使用 `upload_questions` 的 `filename` + `data` 字段。

## 配置项

| 变量 | 必填 | 默认值 | 说明 |
|---|---|---|---|
| `DASHSCOPE_API_KEY` | 是 | — | DashScope API Key |
| `LLM_MODEL` | 否 | `qwen-plus` | 对话模型 |
| `EMBEDDING_MODEL` | 否 | `text-embedding-v3` | 向量模型 |
| `RERANKER_TYPE` | 否 | `cross-encoder` | `cross-encoder` / `llm` / `none` |
| `RERANK_MODEL` | 否 | `gte-rerank-v2` | cross-encoder 重排模型 |
| `MILVUS_ADDR` | 否 | `localhost:19530` | Milvus 地址 |
| `REDIS_ADDR` | 否 | `localhost:6379` | Redis 地址 |
| `REDIS_PASSWORD` | 否 | 空 | Redis 密码 |
| `REDIS_DB` | 否 | `0` | Redis DB |
| `MYSQL_DSN` | 否 | 见 `.env.example` | MySQL DSN |
| `GITHUB_TOKEN` | 否 | 空 | GitHub 搜索，未配置时该工具降级/不可用 |
| `JWT_SECRET` | 否 | 默认值 | 生产环境必须替换为随机字符串 |

## 题库数据

`data/questions/` 下是 5 个 Markdown 题库：

```text
data/questions/
├── go_interview/go_interview.md
├── mysql_interview/mysql_interview.md
├── redis_interview/redis_interview.md
├── mq_interview/mq_interview.md
└── distributed_interview/distributed_interview.md
```

推荐通过前端“上传题库”写入，系统会自动解析、去重、按用户隔离。命令行加载单个文件：

```bash
go run . load-data data/questions/go_interview/go_interview.md
```

> 当前 `load-data` 不带文件参数时只扫描 `data/questions/*.json`，而仓库里的题库是嵌套的 Markdown 文件；因此请显式传入文件路径，或使用前端上传。

## 常用命令

```bash
make run            # CLI 聊天模式（go run .）
make web            # 启动 Web 后端（go run . web）
make build          # 编译到 bin/interview-agent
make test           # 运行全部测试
make infra-up       # 启动 Milvus + etcd + MinIO + Redis + MySQL
make infra-down     # 停止基础设施
make infra-status   # 查看容器状态
make clean          # 删除 bin/
```

也可以直接使用 Docker：

```bash
docker compose up -d --wait
docker compose ps
docker compose logs -f milvus
docker compose down
```

## 面试流程示意

```text
输入 JD + 简历
      │
      ▼
┌─────────────┐    ┌──────────────┐
│  JD 分析     │───▶│  简历匹配     │
└─────────────┘    └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  RAG 多路召回  │ ◀── Milvus 向量检索
                   │  RRF + Rerank │ ◀── BM25 关键词检索
                   └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  出题规划     │
                   └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  面试官       │ ◀── 动态难度调节
                   │  多轮对话     │ ◀── 短期记忆
                   └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  低分题目巩固  │
                   └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  评估报告     │
                   └──────┬───────┘
                          ▼
                   ┌──────────────┐
                   │  复习规划     │
                   └──────┬───────┘
                          ▼
              MySQL 面试记录 + Redis 缓存
              长期记忆：用户画像 + 薄弱点
```

## 常见问题

**Q: 启动时卡在 `[Milvus] 已连接`，或报 `collection 加载超时`？**

Milvus standalone 的已知问题：重启后内部节点 ID 变更，旧 collection 的加载元数据没有同步清理。清空 Milvus 数据后重启：

```bash
docker compose down
docker volume rm interview_agent_milvus_data
docker compose up -d --wait
```

> 这会清空 Milvus 中已上传的题库，需要重新上传；MySQL 和 Redis 数据不受影响。

**Q: `permission denied while trying to connect to the Docker daemon socket`？**

当前用户不在 `docker` 组，或加入后尚未重新登录：

```bash
sudo usermod -aG docker "$USER"
# 重新登录后生效；当前 shell 可临时用：
sg docker -c "docker compose ps"
```

**Q: `config: DASHSCOPE_API_KEY is required`？**

`.env` 不存在或 Key 未填：

```bash
cp .env.example .env
# 编辑 .env，填入 DASHSCOPE_API_KEY
```

**Q: 编译报 `undefined: runEval`？**

不要只编译 `main.go`，要用整个包：

```bash
go build -o bin/interview-agent .
# 或
go run . web
```

**Q: 大模型返回 JSON 解析失败？**

偶发的格式异常重试即可；频繁出现可换更强的模型：

```dotenv
LLM_MODEL=qwen-max
```

**Q: 端口被占用（3306 / 6379 / 19530 / 9090）？**

修改 `docker-compose.yml` 的端口映射，并同步修改 `.env` 中对应地址；后端端口在 `main.go` 的 `runWeb()` 里，默认 `:9090`。

**Q: 面试历史在哪里看？**

每次面试的评估报告和复习计划会写入 MySQL 的 `interview_records`，用户画像/薄弱点写入长期记忆表。当前 Web 端只提供面试过程中的报告推送，没有独立的历史列表接口；需要历史数据时可直接查询 MySQL，或后续在 `server/handler` 增加查询路由。

## 技术栈

| 类别 | 选型 | 用途 |
|---|---|---|
| 语言 | Go 1.26+ | 后端主语言 |
| AI 框架 | Eino 0.8.11（CloudWeGo） | Agent 编排 / Graph / RAG 组件 |
| 大模型 | 通义千问 DashScope | `qwen-plus` / `qwen-max` |
| Embedding | `text-embedding-v3` | 文本向量化 |
| Rerank | `gte-rerank-v2` | 跨编码器重排（可切 LLM / none） |
| 向量数据库 | Milvus 2.4.1 | 向量存储与 COSINE 检索 |
| 关键词检索 | 自实现 BM25 | 与向量检索做 RRF 融合 |
| 缓存 | Redis 7 | 会话缓存、短期记忆、文件 hash |
| 持久化 | MySQL 8.0 | 用户、长期记忆、面试记录 |
| 认证 | bcrypt + JWT HS256 | 注册/登录/WS 鉴权 |
| 实时通信 | gorilla/websocket | 前端 ↔ 后端双向消息 |
| 工具协议 | MCP（mark3labs/mcp-go） | Playwright 网页抓取、GitHub 搜索 |
| 容器化 | Docker Compose | 一键启动基础设施 |

## 安全说明

- `.env` 包含 API Key 和 JWT 密钥，权限建议 `600`，不要提交到版本库。
- 生产环境必须替换 `JWT_SECRET`，并使用 HTTPS/WSS。
- 题库按 `user_id` 隔离，但 Milvus/BM25 的过滤条件仍应在服务端强制拼接，不能信任前端传入的用户 ID。
- 上传文件会落到系统临时目录解析，解析后删除；如需长期保存原文件，应另行设计对象存储。
