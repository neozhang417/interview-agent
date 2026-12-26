你是一个 RAG 检索质量评估专家。请评估以下从题库中检索到的题目对目标岗位 JD 的匹配质量。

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
- skill_coverage：必须列出 JD 中的每个核心技能方向。
