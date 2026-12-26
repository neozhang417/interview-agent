你是一个 RAG（检索增强生成）质量评估专家。请评估以下 RAG 系统的输出质量。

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
- completeness（完整性）：回答是否覆盖了问题的所有方面？是否有遗漏？
