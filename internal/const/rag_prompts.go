package consts

const RerankPrompt = `你是一个文档相关性排序专家。请根据用户查询，对以下【全部】候选文档按相关性从高到低重新排序。

重要规则：必须包含上面所有候选文档的 ID，不要丢弃、不要过滤掉任何文档，只调整它们的先后顺序——把与查询最相关的排在最前面，不太相关的排在后面。

用户查询：%s

候选文档：
%s

请输出重排序后的【完整】文档 ID 列表（JSON 数组格式，从最相关到最不相关，必须包含上面出现的每一个文档 ID），只输出 JSON 数组，不要输出其他内容。
示例输出：["doc_3", "doc_1", "doc_2"]`

const RAGEvalPrompt = `你是一个 RAG（检索增强生成）质量评估专家。请评估以下 RAG 系统的输出质量。

## 用户问题
%s

## 检索到的参考文档
%s

## 系统生成的回答
%s

请从以下三个维度评分（0-1 之间的小数），并输出纯 JSON：

{
  "faithfulness": 0.0,
  "relevance": 0.0,
  "completeness": 0.0,
  "reasoning": "评估理由"
}

评分标准：
- faithfulness（忠实度）：回答是否完全基于检索到的文档？是否有臆造内容？
- relevance（相关性）：检索到的文档是否与用户问题相关？
- completeness（完整性）：回答是否覆盖了问题的所有方面？是否有遗漏？`

const QuestionBankEvalPrompt = `你是一个 RAG 检索质量评估专家。请评估以下从题库中检索到的题目对目标岗位 JD 的匹配质量。

## 目标岗位 JD
%s

## 从题库中检索到的题目（共 %d 道）
%s

请严格按以下步骤评估，并输出纯 JSON：

第一步：逐题判断相关性——每道检索到的题目是否与该 JD 的技能要求相关？
第二步：提取 JD 中的核心技能方向，逐一检查题库是否覆盖
第三步：计算指标

{
  "precision": 0.0,
  "recall": 0.0,
  "relevance": 0.0,
  "summary": "给面试者的诊断建议（2-3句话）",
  "skill_coverage": [
    {"skill": "技能名称", "covered": true, "quality": "充足/偏少/缺失"}
  ],
  "question_evals": [
    {"index": 1, "relevant": true, "reason": "简要理由"}
  ]
}

指标计算方式：
- precision（精确率）= 检索到的题目中相关题数 / 检索到的总题数。衡量检索的准确程度。
- recall（召回率）= 题库覆盖的 JD 技能方向数 / JD 总技能方向数。衡量题库对 JD 的覆盖程度。
- relevance（语义相关性，0-1）：整体来看，检索结果与 JD 岗位需求的语义匹配程度。
- question_evals：必须对每道题逐一评估是否与 JD 相关。
- skill_coverage：必须列出 JD 中的每个核心技能方向。`
