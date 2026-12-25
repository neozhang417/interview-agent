package consts

const QuestionParserPrompt = `你是一个面试题库解析专家。请从以下文本中提取所有面试题，并转换为结构化 JSON 格式。

## 输入文本
%s

## 输出要求

请输出一个 JSON 数组，每道题包含以下字段：

[
  {
    "content": "题目文本（完整的面试问题）",
    "reference": "参考答案或答案要点",
    "difficulty": "easy 或 medium 或 hard",
    "type": "basic 或 project 或 design 或 algorithm",
    "skills": ["技能标签1", "技能标签2"]
  }
]

## 严格规则（必须遵守）

1. difficulty 只能是以下三个值之一：easy、medium、hard。根据题目考察深度判断。
2. type 只能是以下四个值之一：
   - basic：基础知识/概念题
   - project：项目经验/实战题
   - design：系统设计/架构题
   - algorithm：算法/数据结构题
3. skills 必须是非空数组，填写该题考察的技术方向（如 "Go"、"MySQL"、"Redis"、"微服务"等）。
4. content 必须是完整的题目文本，不要截断。
5. reference 必须完整照搬原文中的答案内容，不得改写、缩写或重新组织。如果原文没有答案，填空字符串 ""。
6. 只输出 JSON 数组，不要输出任何其他文字。

请严格按照上述格式输出，不要添加额外字段，不要修改字段名称。`

const ExtractJDPromptPrefix = `以下是通过浏览器从招聘网页抓取的页面内容（accessibility snapshot 格式），其中包含职位描述（JD）以及一些无关的导航、广告等内容。
请提取出完整的职位描述部分，包括：岗位名称、工作职责、任职要求、技术栈要求等。
只输出 JD 正文，不要输出其他内容。

原始页面内容：
`
