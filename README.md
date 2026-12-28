# InterviewAgent - AI 模拟面试系统

基于 Go + [Eino](https://github.com/cloudwego/eino) 构建的 AI 模拟面试系统。后端提供 WebSocket / HTTP 接口，支持多 Agent 协作、RAG 多路召回、动态难度调节、Agent 记忆、MCP 工具、Skill 技能系统，以及面试评估报告和复习规划。

> 阅读建议：如果你手上有方案设计文档，不要按章节编号一条条啃。先看「系统架构」，再按「运行时调用链」对照代码；每一章都落到具体文件和函数上，见 [方案设计 ↔ 代码对照](#方案设计--代码对照)。

## 系统架构

```
用户交互层
  ┌──────────────────────────────────────────────────────┐
  │ Web 前端 (React/Vite)  :5173                         │
  └──────────────────────────┬───────────────────────────┘
                             │ HTTP / WebSocket
                             ▼
接入层
  ┌──────────────────────────────────────────────────────┐
  │ internal/handler                                     │
  │  /api/register  /api/login  /ws  /health             │
  │  JWT 鉴权 → WSSession → 消息分发                      │
  └──────────────────────────┬───────────────────────────┘
                             ▼
编排层
  ┌──────────────────────────────────────────────────────┐
  │ internal/graph/orchestrator.go                       │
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

聊天和模拟面试统一通过 Web 前端进行。后端默认在 `:9090` 提供 HTTP 和 WebSocket 服务。

## 核心能力

| 能力 | 实现要点 |
|---|---|
| 多 Agent 协作 | 7 个专职 Agent：Chat / JD 分析 / 简历匹配 / 出题规划 / 面试官 / 评估 / 复习规划；面试流程由 Eino Graph DAG 编排 |
| RAG 多路召回 | Milvus 向量检索 + BM25 关键词检索 → RRF 融合 → Rerank（默认 `gte-rerank-v2`，可切 LLM 或关闭） |
| RAG 质量评估 | Faithfulness / Relevance / Completeness 三维指标；`internal/eval/` 另提供 Recall@K、MRR 离线评估 |
| 动态难度调节 | 连续答对 ≥2 题升难度，连续答错 ≥2 题降难度；每个阶段从 medium 重新开始 |
| Agent 记忆 | 本场问答和动态画像保存在内存，长期画像和面试记录保存在 MySQL，Redis 缓存用户画像 |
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

请核对 `MYSQL_DSN` 中的数据库、端口与本地 Compose 配置一致，并保留 `parseTime=true`。`.env` 含密钥，不要提交到仓库。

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

首次部署或数据库缺表时，先在项目根目录执行一次初始化。已有四张表的环境直接启动后端即可。

```bash
make db-init
```

该命令使用本地 Compose 中的 `mysql` 服务和 `MYSQL_DATABASE`。使用外部 MySQL 时，请先创建目标库，再用有建表权限的账号执行 `mysql -h 主机 -P 端口 -u 用户名 -p 数据库名 < sql/init.sql`。

[sql/init.sql](sql/init.sql) 只创建缺失的表，重复运行会保留现有数据，不会升级已有表结构。服务启动只检查表是否存在。首次使用 `start.sh` 前也需要完成数据库初始化。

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

启动时，默认文本日志会显示服务地址。

```text
level=INFO msg="启动 Web 服务" component=web addr=:9090 url=http://localhost:9090 frontend=http://localhost:5173
```

验证健康检查：

```bash
curl http://localhost:9090/health
```

> 根目录 `main.go` 将命令行参数交给 `internal/app.Run`。`make run`、`make web` 和 `go run . eval -h` 共用这个入口。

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

### 启动与离线命令

```bash
go run .                  # 默认启动 Web 服务，等同于 go run . web
go run . load-data <file> # 加载单个题库文件到 Milvus
go run . eval -h          # 查看 RAG 离线评估参数（路径由参数传入，-user 默认 eval_user）
```

## 项目结构

```text
interview-agent/
├── main.go                      # 保留 go run . 入口
├── common/                      # JSON、字符串、转换和 HTTP 工具
├── internal/
│   ├── app/                     # 命令分发、依赖装配、Web 启动、题库导入
│   ├── const/                   # Go 常量（包名 consts）
│   │   ├── interview.go         # 难度、会话状态和题型
│   │   ├── defaults.go          # 默认用户、题库分段和长期记忆参数
│   │   └── rag.go               # 检索、向量存储和重排序参数
│   ├── prompts/                 # 按模块管理 Markdown 提示词
│   │   ├── prompts.go           # 嵌入并加载提示词
│   │   ├── agent/               # Agent 系统消息和用户消息模板
│   │   ├── loader/              # 题库解析和 JD 提取
│   │   ├── rag/                 # 检索重排和质量评估
│   │   └── skill/               # 专项练习与辅导
│   ├── entity/                  # 按业务主题拆分的共享模型
│   ├── eval/                    # 离线评估命令、数据集、指标和报告
│   ├── dao/                     # MySQL 连接、用户、画像、面试记录及会话数据访问
│   ├── cache/                   # Redis 画像、会话、题库文件哈希、页面和面试锁
│   ├── agent/                   # 7 个 Agent
│   │   ├── prompts.go           # 渲染面试官的动态上下文
│   │   ├── chat_agent.go
│   │   ├── jd_analyzer.go
│   │   ├── resume_matcher.go
│   │   ├── question_planner.go  # 出题规划 + AdjustDifficulty
│   │   ├── interviewer.go       # 提问/评分/追问/流式输出
│   │   ├── evaluator.go
│   │   └── review_planner.go
│   ├── auth/                    # bcrypt + JWT + HTTP handler
│   ├── config/                  # 环境变量、ChatModel 和 Milvus 初始化
│   ├── graph/                   # Eino Graph 编排、阶段调度、候选池
│   │   ├── orchestrator.go      # 创建 Graph 并连接节点
│   │   ├── preparation.go       # JD 分析、简历匹配
│   │   ├── question_plan.go     # 召回和出题规划
│   │   ├── interview.go         # 提问、追问、评分
│   │   ├── review.go            # 巩固、报告和复习计划
│   │   ├── stage_scheduler.go
│   │   └── question_pool.go
│   ├── handler/                 # HTTP/WebSocket 服务与会话分发
│   │   ├── server.go
│   │   ├── types.go             # WebSocket 客户端和服务端消息
│   │   ├── ws_handler.go        # 连接与消息分发
│   │   ├── chat.go
│   │   ├── interview.go
│   │   └── upload.go
│   ├── loader/                  # PDF/DOCX/MD 解析、网页抓取、题库解析
│   ├── mcp/                     # Playwright 网页抓取、GitHub 搜索
│   ├── memory/                  # 短期及长期记忆、画像缓存策略
│   ├── rag/                     # Embedding、Milvus、BM25、RRF、Rerank
│   └── skill/                   # 4 个 Skill + 注册中心
├── sql/init.sql                 # 首次部署时初始化 MySQL 表
├── data/
│   ├── questions/               # 5 个 Markdown 题库（Go/MySQL/Redis/MQ/分布式）
│   └── eval/                    # 评估数据集、manifest、报告
├── docker-compose.yml           # 本地基础设施配置（Git 忽略）
├── .env.example
├── Makefile
├── start.sh                     # 本地一键启动（基础设施 + 后端）
└── README.md
```

### 结构体放在哪里

先看哪些模块需要理解这份数据的业务含义。多个节点共用的执行细节仍归编排层管理。

| 用途 | 放置位置 | 示例 |
|---|---|---|
| 面试节点或不同模块共同使用的业务数据 | [internal/entity/](internal/entity/)，按业务主题分文件，统一用 `entity.Xxx` 引用 | [interview.go](internal/entity/interview.go) 中的 `InterviewState` 和 `AnswerScore`，以及 [question.go](internal/entity/question.go) 中的 `BankQuestion` |
| 模块独有的数据格式和协议 | 对应包的 `types.go` | [eval/types.go](internal/eval/types.go) 中的检索评估报告 `EvalReport` 和 [handler/types.go](internal/handler/types.go) 中的 `ServerMsg` |
| 组件、配置、回调和私有辅助类型 | 与使用它们的实现放在一起 | [graph/orchestrator.go](internal/graph/orchestrator.go) 中的 `OrchestratorConfig`、`InterviewCallbacks` 和 `interviewCtx` |

例如，`agent` 生成单题评分 `entity.AnswerScore`，`graph` 用它判断是否追问，并通过 `OnScore` 通知 `handler`。只有 `handler` 负责把评分转换成发给前端的 `ServerMsg`。

## 修改提示词

在 [internal/prompts/](internal/prompts/) 下按模块编辑 Markdown 文件，每份提示词一个文件。[prompts.go](internal/prompts/prompts.go) 用 `go:embed` 将它们编入程序，启动时统一换行并去掉首尾空白。拼接片段需要的额外换行由加载代码保留。

- 系统消息和用户消息分别维护。例如 [jd_analyzer.md](internal/prompts/agent/jd_analyzer.md) 定义分析规则，[analyze_jd.md](internal/prompts/agent/analyze_jd.md) 负责插入待分析的 JD。
- 使用 `fmt.Sprintf` 的模板（如 [question_parser.md](internal/prompts/loader/question_parser.md)）要保留 `%s`、`%d`、`%.0f` 等占位符的类型和顺序，正文中的百分号写成 `%%`。结构化输出要保留 JSON 字段名。
- [interviewer.md](internal/prompts/agent/interviewer.md) 使用 Go 的 `text/template`，提问、流式提问和追问共用此模板。请保留岗位、题号、总题数、难度变量和控制候选人画像展示的条件判断。

新增提示词时，在对应模块创建 `.md` 并在 `prompts.go` 注册。修改后运行 `go test ./internal/prompts ./internal/agent`，再重新构建程序或 Docker 镜像使变更生效。

## 运行时调用链（推荐阅读顺序）

不要按目录树从左到右读。按一次真实请求的路径读，每一层只追三件事：**输入从哪来、调了哪个能力、输出写回哪里**。

### 第 1 站：启动装配

从 [main.go](main.go) 进入 [internal/app/app.go](internal/app/app.go) 的 `Run`。无参数或指定 `web` 时，`startWeb` 初始化模型、Redis、MySQL、Milvus、BM25 和可选的 MCP 工具，并在服务退出时释放连接。

- [web.go](internal/app/web.go) 中的 `runWeb` 添加认证、聊天和 4 个 Skill，随后启动 HTTP 和 WebSocket 服务。
- `load-data` 和 `eval` 按需加载依赖。`eval --gen-dataset` 只读取本地清单，无需启动数据库或调用模型。

[memory](internal/memory/long_term.go) 负责画像的读写顺序。读取时先查 [缓存](internal/cache/profile.go)，未命中或读取异常时查 [MySQL](internal/dao/profile.go) 并回填。更新时先写 MySQL，成功后更新缓存。完整报告和复习计划由 [InterviewDAO](internal/dao/interview.go) 保存。页面及面试锁独立放在 [cache/lock.go](internal/cache/lock.go)。

### 第 2 站：HTTP / WebSocket 接入

`internal/handler/server.go` 中的 `routes()`

路由很少：

| 路由 | 作用 |
|---|---|
| `POST /api/register` | 注册，返回 JWT |
| `POST /api/login` | 登录，返回 JWT |
| `GET /ws?token=...` | WebSocket 主通道，JWT 校验在 `handleWebSocket` |
| `GET /health` | 健康检查 |

### 第 3 站：会话分发

`internal/handler/ws_handler.go` 中的 `WSSession.Run()`

按消息类型分发：

| 客户端消息 | 处理方法 |
|---|---|
| `chat` | `handleChat`（普通聊天 / Skill） |
| `start_interview` | `handleStartInterview` → `orchestrator.RunInterview` |
| `answer` | `handleAnswer`（每道题接收一次回答） |
| `upload_questions` | `handleUploadQuestions` |
| `quit_interview` | `handleQuitInterview` |

每条连接同时只允许一场面试。`internal/handler/interview.go` 为每场面试创建独立的回答通道。`quit_interview` 在已有回答时保留报告流程，断线时取消等待和模型调用。客户端收到 `interview_complete` 后可再次发起面试。

### 第 4 站：Graph 编排

`internal/graph/orchestrator.go` 中的 `RunInterview()`

这里能一次看清整个面试主流程：

```text
START
  → jd_analysis      (nodeJDAnalysis)
  → resume_match     (nodeResumeMatch)
  → question_plan    (nodeQuestionPlan)
  → interview        (nodeInterview)
  → [条件分支] 未答题即退出 → END
  → weak_review      (nodeWeakReview)
  → evaluation       (nodeEvaluation)
  → review_plan      (nodeReviewPlan)
  → END
```

`afterInterview` 根据已完成的问答决定下一步。提前退出且已有回答时，继续评估已答部分。

### 第 5 站：单个阶段怎么工作

挑这三个节点读即可覆盖大部分机制：

- `nodeQuestionPlan`：RAG 检索 + 出题规划；看它怎么把 JD/简历/题库拼成 prompt。
- `nodeInterview`：动态难度 + 短期记忆 + 逐题评分 + 追问。
- `nodeEvaluation`：汇总 QAHistory 生成报告，随后由 `nodeReviewPlan` 保存面试记录。

每个节点都围绕 `interviewCtx` 读写，回调 `InterviewCallbacks` 负责把阶段变化、题目、评分推给前端。

每道题在规划时确定一个主考点 `Topic`，题库原题和模型生成题都沿用该名称。比如一道题考查 `MVCC`，即使带有 `MySQL` 和 `数据库` 两个技能标签，也只用主回答的分数更新一次 `MVCC`。技能标签用于匹配岗位，追问不重复计分。

评分模型在同一次调用中提取命中要点、遗漏要点和候选人主动说明的经历（`new_facts`）。本场画像 `CandidateProfile` 按考点保留最近一次主回答得分和要点，补充经历仅用于本场提问。追问可以补充经历和已答出的要点。下次规划时，长期画像中仍未掌握的要点会用于针对性出题。

某考点首次低于 60 分时，系统用当次得分建立薄弱记录。之后按指数加权移动平均（EWMA）更新，`新分 = 0.7 × 上次加权分 + 0.3 × 本次得分`，加权分达到 80 时移除。答错次数仍按单次得分低于 60 统计。超过 30 天未考察的记录不参与后续加权。

报告的 `topics` 记录实际答过的考点。下次规划最多参考 30 个名称，优先采用与岗位相关的薄弱点，再从近期面试补充。程序忽略大小写和空白差异，其他同义表达由规划模型根据提示复用。旧版技能级薄弱点仍可指导选题，系统不会自动把它们拆成具体考点。

### 第 6 站：旁路能力

主线之外，按需读：

- `handleChat`（`internal/handler/chat.go`）：普通聊天、Skill 匹配和会话管理。
- `handleUploadQuestions`（`internal/handler/upload.go`）：文件 hash 去重、LLM 解析、Milvus/BM25 写入。
- `internal/auth/*`：注册、登录、JWT 校验。
- `internal/memory/*`：短期/长期记忆的读写接口与实现。

### 第一章（系统架构）怎么对照

方案设计第一章通常讲“分层 + 模块边界”，对应关系就是：

| 设计分层 | 代码位置 |
|---|---|
| 用户交互层 | `main.go`、`internal/handler/` |
| Agent 编排层 | `internal/graph/orchestrator.go` |
| 基础能力层 | `internal/agent/`、`internal/rag/`、`internal/memory/`、`internal/mcp/`、`internal/skill/` |
| 基础设施层 | `docker-compose.yml`、`internal/config/` |

把这一章和上面 6 站对上，第一章就读完了；剩下的章节再按下面的对照表深入。

## 方案设计 ↔ 代码对照

| # | 设计章节 | 主要代码 | 阅读重点 |
|---|---|---|---|
| 1 | 系统架构设计 | `internal/app/`、`internal/handler/server.go`、`internal/graph/orchestrator.go` | 分层、依赖装配、请求入口 |
| 2 | 多 Agent 协作设计 | `internal/agent/*`、`internal/graph/orchestrator.go` | Agent 职责边界、Graph 节点/边、上下文传递 |
| 3 | RAG 多路召回方案 | `internal/rag/retriever_vector.go`、`retriever_bm25.go`、`fusion.go`、`rerank.go` | 两路召回、RRF 公式、Rerank 策略 |
| 4 | RAG 检索评估体系 | `internal/eval/`、`data/eval/` | 三维指标、数据集/manifest、离线评估流程 |
| 5 | Agent 记忆系统 | `internal/memory/*` | 短期窗口、长期画像、Redis/MySQL 组合 |
| 6 | 动态难度调节与 MCP | `internal/agent/question_planner.go`、`internal/graph/stage_scheduler.go`、`internal/mcp/*` | 连对/连错升降档、阶段重置、MCP 工具调用 |
| 7 | Skill 技能系统 | `internal/skill/*`、`internal/handler/chat.go` | 意图匹配、技能会话状态、超时/退出 |
| 8 | 用户认证系统 | `internal/auth/*`、`internal/handler/server.go` | bcrypt、JWT 签发/校验、WS token |
| 9 | 题库上传去重与隔离 | `internal/handler/upload.go`、`internal/rag/retriever_vector.go` | SHA-256 去重、覆盖更新、`user_id` 过滤 |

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

同一账号同时只能有一个页面提交请求。后打开的页面会收到 `session_notice` 并进入只读状态。服务端会在处理每条消息前校验页面归属，拦截其他页面的自由提问、技能调用、题库上传和面试操作。原页面关闭后，等待中的页面每 2 秒尝试接管，只有一个能恢复提交。

面试另有独立的 Redis 锁，从开始面试一直持有到报告和记忆写入结束，防止页面切换时两场面试重叠。页面和面试锁每 20 秒续期，服务异常退出后最多 60 秒过期。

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
| `chat_start` / `chat_delta` | 流式回复开始和增量 |
| `chat_reply` | 完整聊天回复 |
| `stage_change` | 阶段变化 |
| `question_start` / `question_delta` | 流式提问开始和增量 |
| `question` | 完整面试题，收到后可提交回答 |
| `score` | 单题评分/反馈 |
| `report` | 评估报告 |
| `review_plan` | 复习计划 |
| `upload_result` | 题库上传结果 |
| `session_notice` | 多开页面提示，`message` 为空或缺省时清除提示 |
| `interview_complete` | 面试结束 |
| `error` | 错误 |

JD/简历附件在 `chat` / `start_interview` 中用 `[FILE:filename]base64` 形式传递，后端 `resolveInput` / `ParseBase64File` 负责解码和解析；题库上传则使用 `upload_questions` 的 `filename` + `data` 字段。

## 配置项

| 变量 | 必填 | 默认值 | 说明 |
|---|---|---|---|
| `WEB_PORT` | 否 | `9090` | HTTP 和 WebSocket 监听端口 |
| `LOG_LEVEL` | 否 | `info` | 最低日志级别，可选 `debug`、`info`、`warn`、`error` |
| `LOG_FORMAT` | 否 | `text` | 日志格式，可选 `text`、`json` |
| `DASHSCOPE_API_KEY` | 是 | — | DashScope API Key |
| `LLM_MODEL` | 否 | `qwen-plus` | 对话模型 |
| `EMBEDDING_MODEL` | 否 | `text-embedding-v3` | 向量模型 |
| `RERANKER_TYPE` | 否 | `cross-encoder` | `cross-encoder` / `llm` / `none` |
| `RERANK_MODEL` | 否 | `gte-rerank-v2` | cross-encoder 重排模型 |
| `MILVUS_ADDR` | 否 | `localhost:19530` | Milvus 地址 |
| `REDIS_ADDR` | 否 | `localhost:6379` | Redis 地址 |
| `REDIS_PASSWORD` | 否 | 空 | Redis 密码 |
| `REDIS_DB` | 否 | `0` | Redis DB |
| `MYSQL_DSN` | 否 | 见 `internal/config/config.go` | MySQL DSN |
| `GITHUB_TOKEN` | 否 | 空 | GitHub 搜索，未配置时该工具降级/不可用 |
| `JWT_SECRET` | 否 | 默认值 | 生产环境必须替换为随机字符串 |

### 运行日志

运行日志由 Go 标准库 `log/slog` 的默认记录器写入标准错误。命令帮助、导入结果和评估摘要直接写入标准输出，不受日志级别和格式影响。

本地排查问题时可以用 `LOG_LEVEL=debug go run . web` 查看分段解析、检索和难度调整记录。部署时可以设置 `LOG_FORMAT=json`，每条日志占一行，按 `level`、`component` 等字段筛选。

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

通过前端“上传题库”导入时，系统会解析、去重，并为当前用户更新 Milvus 和 BM25。BM25 索引仅保存在内存中，服务重启后不会自动恢复。如果 Redis 仍保留文件哈希，重复上传同一文件也会被跳过。

`load-data` 仅写入 `default_user` 的 Milvus 数据。导入单个文件可运行以下命令。

```bash
go run . load-data data/questions/go_interview/go_interview.md
```

> 当前 `load-data` 不带文件参数时只扫描 `data/questions/*.json`，而仓库里的题库是嵌套的 Markdown 文件；因此请显式传入文件路径，或使用前端上传。

## 常用命令

```bash
make run            # 启动 Web 后端（go run .）
make web            # 启动 Web 后端（go run . web）
make build          # 编译到 bin/interview-agent
make test           # 运行全部测试
make infra-up       # 启动 Milvus + etcd + MinIO + Redis + MySQL
make db-init        # 首次部署或缺表时初始化 MySQL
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

**Q: 启动时卡在 `已连接 Milvus`，或报加载集合超时？**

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

**Q: 迁移后如何验证命令和并发逻辑？**

```bash
go test -race ./...
go vet ./...
go build ./...
go run . eval -h
```

**Q: 大模型返回 JSON 解析失败？**

偶发的格式异常重试即可；频繁出现可换更强的模型：

```dotenv
LLM_MODEL=qwen-max
```

**Q: 端口被占用（3306 / 6379 / 19530 / 9090）？**

修改 `docker-compose.yml` 的端口映射，并同步修改 `.env` 中对应地址；后端默认监听 `:9090`，可在 `.env` 中调整 `WEB_PORT`，并同步修改前端代理的目标端口。

**Q: 面试历史在哪里看？**

每次面试的评估报告和复习计划会写入 MySQL 的 `interview_records`，用户画像/薄弱点写入长期记忆表。当前 Web 端只提供面试过程中的报告推送，没有独立的历史列表接口；需要历史数据时可直接查询 MySQL，或后续在 `internal/handler` 增加查询路由。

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
| 缓存 | Redis 7 | 用户画像缓存、页面和面试锁、文件 hash |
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
