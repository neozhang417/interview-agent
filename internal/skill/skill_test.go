package skill

import (
	"context"
	"errors"
	"interview-agent/common"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// ============================================================
// 测试替身
// ============================================================

// fakeChatModel 是 model.ChatModel 的测试替身，避免单测依赖真实大模型
type fakeChatModel struct {
	generate func(ctx context.Context, input []*schema.Message) (*schema.Message, error)
	calls    int
}

func (f *fakeChatModel) Generate(ctx context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	f.calls++
	if f.generate != nil {
		return f.generate(ctx, input)
	}
	return schema.AssistantMessage("测试回复", nil), nil
}

func (f *fakeChatModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, errors.New("fakeChatModel: Stream 未实现")
}

func (f *fakeChatModel) BindTools([]*schema.ToolInfo) error { return nil }

// route 描述一条 prompt 匹配规则
type route struct {
	contains string
	reply    string
}

// routeModel 根据 prompt 中的特征串返回预设内容，未命中时返回 fallback
func routeModel(routes []route, fallback string) *fakeChatModel {
	return &fakeChatModel{
		generate: func(_ context.Context, input []*schema.Message) (*schema.Message, error) {
			prompt := lastUserPrompt(input)
			for _, r := range routes {
				if strings.Contains(prompt, r.contains) {
					return schema.AssistantMessage(r.reply, nil), nil
				}
			}
			return schema.AssistantMessage(fallback, nil), nil
		},
	}
}

// lastUserPrompt 取出最后一条用户消息内容
func lastUserPrompt(input []*schema.Message) string {
	for i := len(input) - 1; i >= 0; i-- {
		if input[i].Role == schema.User {
			return input[i].Content
		}
	}
	return ""
}

// stubSkill 用于注册中心测试的最小 Skill 实现
type stubSkill struct {
	name    string
	matches bool
	handled int
}

func (s *stubSkill) Name() string        { return s.name }
func (s *stubSkill) Description() string { return "stub skill" }
func (s *stubSkill) Match(string) bool   { return s.matches }
func (s *stubSkill) Handle(context.Context, string, *SkillState) (*SkillResponse, error) {
	s.handled++
	return &SkillResponse{Content: s.name, Done: true}, nil
}

// ============================================================
// skill.go：类型定义与辅助函数
// ============================================================

func TestSkillState(t *testing.T) {
	s := NewSkillState("quick_quiz")
	if s.SkillName != "quick_quiz" {
		t.Fatalf("SkillName = %q，期望 quick_quiz", s.SkillName)
	}
	if s.Round != 1 {
		t.Fatalf("初始 Round = %d，期望 1", s.Round)
	}
	if s.Data == nil {
		t.Fatal("Data 不应为 nil")
	}
	if s.StartedAt.IsZero() {
		t.Fatal("StartedAt 不应为零值")
	}
	if s.IsExpired() {
		t.Fatal("刚创建的状态不应过期")
	}

	s.NextRound()
	if s.Round != 2 {
		t.Fatalf("NextRound 后 Round = %d，期望 2", s.Round)
	}

	s.StartedAt = time.Now().Add(-31 * time.Minute)
	if !s.IsExpired() {
		t.Fatal("31 分钟前的状态应视为过期")
	}
}

func TestSkillHelpers(t *testing.T) {
	quitCases := []struct {
		input string
		want  bool
	}{
		{"/quit", true},
		{" /EXIT ", true},
		{"退出", true},
		{"结束", true},
		{"quit", false},
		{"结束了吗", false},
	}
	for _, c := range quitCases {
		if got := IsQuitCommand(c.input); got != c.want {
			t.Errorf("IsQuitCommand(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}

	containsCases := []struct {
		text     string
		keywords []string
		want     bool
	}{
		{"Go 语言", []string{"go"}, true},
		{"hello", []string{"HELLO"}, true},
		{"abc", []string{"x", "y"}, false},
		{"abc", nil, false},
	}
	for _, c := range containsCases {
		if got := common.ContainsAny(c.text, c.keywords); got != c.want {
			t.Errorf("common.ContainsAny(%q, %v) = %v，期望 %v", c.text, c.keywords, got, c.want)
		}
	}
}

// ============================================================
// registry.go：注册中心
// ============================================================

func TestSkillRegistry(t *testing.T) {
	r := NewSkillRegistry()
	if got := r.Match("任意输入"); got != nil {
		t.Fatalf("空注册中心 Match 返回 %v，期望 nil", got)
	}
	if n := len(r.List()); n != 0 {
		t.Fatalf("空注册中心 List 长度 = %d，期望 0", n)
	}

	noMatch := &stubSkill{name: "no_match"}
	first := &stubSkill{name: "first", matches: true}
	second := &stubSkill{name: "second", matches: true}
	r.Register(noMatch)
	r.Register(first)
	r.Register(second)

	if n := len(r.List()); n != 3 {
		t.Fatalf("List 长度 = %d，期望 3", n)
	}
	if got := r.Match("任意输入"); got != first {
		t.Fatalf("Match 返回 %v，期望先注册的 first（优先级高）", got.Name())
	}
	if noMatch.handled != 0 {
		t.Fatalf("Match 不应调用 Handle，实际调用 %d 次", noMatch.handled)
	}
}

// ============================================================
// quick_quiz.go：快速测验
// ============================================================

func TestQuickQuizSkillMatch(t *testing.T) {
	q := NewQuickQuizSkill(nil, nil, nil)
	cases := []struct {
		input string
		want  bool
	}{
		{"帮我出 3 道 Redis 面试题", true},
		{"来几道题", true},
		{"帮我讲讲 Redis 持久化", false},
	}
	for _, c := range cases {
		if got := q.Match(c.input); got != c.want {
			t.Errorf("Match(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}
}

func TestQuickQuizHelpers(t *testing.T) {
	topic, count := parseQuizInput("5道Redis面试题")
	if count != 5 {
		t.Errorf("parseQuizInput count = %d，期望 5", count)
	}
	if topic != "Redis" {
		t.Errorf("parseQuizInput topic = %q，期望 Redis", topic)
	}

	if _, count := parseQuizInput("来几道Redis题"); count != 5 {
		t.Errorf("未指定数量时 count = %d，期望默认 5", count)
	}

	if got := difficultyLabel("easy"); got != "基础" {
		t.Errorf("difficultyLabel(easy) = %q", got)
	}
	if got := difficultyLabel("hard"); got != "困难" {
		t.Errorf("difficultyLabel(hard) = %q", got)
	}
	if got := difficultyLabel("unknown"); got != "中等" {
		t.Errorf("difficultyLabel(unknown) = %q，期望默认 中等", got)
	}

	content, reference := splitContentAndReference("题目内容\n参考答案：参考答案内容")
	if content != "题目内容" || reference != "参考答案内容" {
		t.Errorf("splitContentAndReference = (%q, %q)", content, reference)
	}

	jsonStr := common.ExtractJSON("```json\n{\"score\": 80}\n```")
	if jsonStr != `{"score": 80}` {
		t.Errorf("extractJSON = %q", jsonStr)
	}

	if n, ok := common.ToInt(float64(3)); !ok || n != 3 {
		t.Errorf("common.ToInt(float64(3)) = (%d, %v)", n, ok)
	}
	if _, ok := common.ToInt("3"); ok {
		t.Error("common.ToInt(string) 应返回 ok=false")
	}
	if v, ok := common.ToFloat64(1.5); !ok || v != 1.5 {
		t.Errorf("common.ToFloat64(1.5) = (%v, %v)", v, ok)
	}
}

func TestQuickQuizSkillFlow(t *testing.T) {
	m := routeModel([]route{
		{"请生成", `[{"content":"Q1","reference":"R1","difficulty":"easy"},{"content":"Q2","reference":"R2","difficulty":"hard"}]`},
		{"客观评分", `{"score":80,"feedback":"回答不错","key_points_hit":["a"],"key_points_missed":["b"]}`},
	}, "fallback")
	q := NewQuickQuizSkill(m, nil, nil)
	ctx := context.Background()

	resp, err := q.Handle(ctx, "2道Redis面试题", nil)
	if err != nil {
		t.Fatalf("Handle 出错: %v", err)
	}
	if resp.Done {
		t.Fatal("第一题出题后 Done 应为 false")
	}
	if phase, _ := resp.State.Data["phase"].(string); phase != "answering" {
		t.Fatalf("phase = %q，期望 answering", phase)
	}
	questions, ok := resp.State.Data["questions"].([]any)
	if !ok || len(questions) != 2 {
		t.Fatalf("questions = %#v，期望 2 道题", resp.State.Data["questions"])
	}
	if !strings.Contains(resp.Content, "第 1/2 题") {
		t.Fatalf("首题内容缺少题号: %s", resp.Content)
	}

	resp2, err := q.Handle(ctx, "我的答案", resp.State)
	if err != nil {
		t.Fatalf("第 1 题评分出错: %v", err)
	}
	if resp2.Done {
		t.Fatal("还有第二题时 Done 应为 false")
	}
	if !strings.Contains(resp2.Content, "第 2/2 题") {
		t.Fatalf("第二题内容缺少题号: %s", resp2.Content)
	}

	resp3, err := q.Handle(ctx, "我的答案", resp2.State)
	if err != nil {
		t.Fatalf("第 2 题评分出错: %v", err)
	}
	if !resp3.Done {
		t.Fatal("答完全部题目后 Done 应为 true")
	}
	if !strings.Contains(resp3.Content, "快速测验完成") {
		t.Fatalf("总结内容缺失: %s", resp3.Content)
	}
	if !strings.Contains(resp3.Content, "80/100") {
		t.Fatalf("总结应包含平均分 80/100: %s", resp3.Content)
	}
}

// 红灯用例：LLM 返回空题目列表时，Handle 不能 panic，应返回错误。
func TestQuickQuizSkillEmptyQuestionList(t *testing.T) {
	m := routeModel([]route{{"请生成", "[]"}}, "")
	q := NewQuickQuizSkill(m, nil, nil)

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("没有可用题目时 Handle 不应 panic: %v", r)
		}
	}()

	resp, err := q.Handle(context.Background(), "1道Redis面试题", nil)
	if err == nil {
		t.Fatalf("没有可用题目时应返回错误，实际返回 resp=%+v", resp)
	}
}

// ============================================================
// concept_tutor.go：知识点讲解
// ============================================================

func TestConceptTutorSkillMatch(t *testing.T) {
	tutor := NewConceptTutorSkill(nil, nil, nil)
	cases := []struct {
		input string
		want  bool
	}{
		{"讲讲 Redis 持久化", true},
		{"什么是写屏障", true},
		{"讲讲 Redis，来几道题", false}, // 测验意图应让位给 QuickQuiz
		{"今天天气不错", false},
	}
	for _, c := range cases {
		if got := tutor.Match(c.input); got != c.want {
			t.Errorf("Match(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}
}

func TestConceptTutorHelpers(t *testing.T) {
	if got := parseTutorTopic("讲讲 Redis 的持久化"); got != "Redis 持久化" {
		t.Errorf("parseTutorTopic = %q，期望 Redis 持久化", got)
	}

	understandCases := []struct {
		input string
		want  bool
	}{
		{"继续", true},
		{"我明白了", true},
		{"再讲讲", false},
		{"听不懂", false},
	}
	for _, c := range understandCases {
		if got := isUnderstandResponse(c.input); got != c.want {
			t.Errorf("isUnderstandResponse(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}

	raw := common.ToInterfaceSlice([]string{"a", "b"})
	raw = append(raw, 123) // 混入非 string，验证过滤
	if got := common.ToStringSlice(raw); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("toStringSlice = %#v，期望 [a b]", got)
	}
}

func TestConceptTutorSkillFlow(t *testing.T) {
	m := routeModel([]route{
		{"拆解为 3-5 个核心要点", `["三色标记法","写屏障机制","GC触发条件"]`},
		{"这个要点", "这是要点讲解内容。"},
	}, "")
	c := NewConceptTutorSkill(m, nil, nil)
	ctx := context.Background()

	resp, err := c.Handle(ctx, "讲讲 Go GC", nil)
	if err != nil {
		t.Fatalf("Handle 出错: %v", err)
	}
	if resp.Done {
		t.Fatal("讲解开始后 Done 应为 false")
	}
	if phase, _ := resp.State.Data["phase"].(string); phase != "teaching" {
		t.Fatalf("phase = %q，期望 teaching", phase)
	}
	if !strings.Contains(resp.Content, "要点 1/3") {
		t.Fatalf("首个要点内容异常: %s", resp.Content)
	}

	resp2, err := c.Handle(ctx, "继续", resp.State)
	if err != nil {
		t.Fatalf("第二个要点出错: %v", err)
	}
	if !strings.Contains(resp2.Content, "要点 2/3") {
		t.Fatalf("未进入第二个要点: %s", resp2.Content)
	}

	resp3, err := c.Handle(ctx, "再讲讲", resp2.State)
	if err != nil {
		t.Fatalf("重讲出错: %v", err)
	}
	if !strings.Contains(resp3.Content, "换个方式") {
		t.Fatalf("未触发换方式重讲: %s", resp3.Content)
	}

	resp4, err := c.Handle(ctx, "继续", resp3.State)
	if err != nil {
		t.Fatalf("第三个要点出错: %v", err)
	}
	if !strings.Contains(resp4.Content, "要点 3/3") {
		t.Fatalf("未进入第三个要点: %s", resp4.Content)
	}

	resp5, err := c.Handle(ctx, "继续", resp4.State)
	if err != nil {
		t.Fatalf("收尾出错: %v", err)
	}
	if !resp5.Done {
		t.Fatal("全部要点讲完后 Done 应为 true")
	}
	if !strings.Contains(resp5.Content, "讲解完成") {
		t.Fatalf("缺少收尾内容: %s", resp5.Content)
	}
}

// ============================================================
// project_highlight.go：项目亮点提炼
// ============================================================

func TestProjectHighlightSkillMatch(t *testing.T) {
	p := NewProjectHighlightSkill(nil)
	cases := []struct {
		input string
		want  bool
	}{
		{"帮我提炼项目亮点", true},
		{"用 STAR 法则讲讲我的项目", true},
		{"今天吃什么", false},
	}
	for _, c := range cases {
		if got := p.Match(c.input); got != c.want {
			t.Errorf("Match(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}
}

func TestProjectHighlightSkillFlow(t *testing.T) {
	m := routeModel([]route{
		{"STAR 结构重组", "分析结果：项目亮点是……"},
		{"深入的追问问题", "你这个设计有什么取舍？"},
		{"给出简短反馈", "反馈：回答清晰。"},
	}, "")
	p := NewProjectHighlightSkill(m)
	ctx := context.Background()

	// 只说触发词、未附项目描述 → 进入收集阶段
	resp, err := p.Handle(ctx, "帮我提炼项目亮点", nil)
	if err != nil {
		t.Fatalf("Handle 出错: %v", err)
	}
	if phase, _ := resp.State.Data["phase"].(string); phase != "collecting" {
		t.Fatalf("phase = %q，期望 collecting", phase)
	}
	if resp.Done {
		t.Fatal("收集阶段 Done 应为 false")
	}

	// 项目描述过短 → 继续要求补充
	short, err := p.Handle(ctx, "太短了", resp.State)
	if err != nil {
		t.Fatalf("短描述处理出错: %v", err)
	}
	if short.Done || !strings.Contains(short.Content, "太短") {
		t.Fatalf("短描述应被拒绝: done=%v content=%s", short.Done, short.Content)
	}

	// 足够长的项目描述 → 分析并进入模拟追问
	desc := strings.Repeat("我负责了高并发订单系统的核心链路改造，", 5)
	analyzed, err := p.Handle(ctx, desc, resp.State)
	if err != nil {
		t.Fatalf("分析项目出错: %v", err)
	}
	if phase, _ := analyzed.State.Data["phase"].(string); phase != "mock_interview" {
		t.Fatalf("phase = %q，期望 mock_interview", phase)
	}
	if !strings.Contains(analyzed.Content, "分析结果") {
		t.Fatalf("缺少分析内容: %s", analyzed.Content)
	}

	// 开始模拟追问
	current, err := p.Handle(ctx, "好的", analyzed.State)
	if err != nil {
		t.Fatalf("开始模拟追问出错: %v", err)
	}
	if !strings.Contains(current.Content, "模拟追问 1/3") {
		t.Fatalf("未进入第 1 个追问: %s", current.Content)
	}

	// 连续作答，直到模拟追问结束
	for i := 0; i < 5 && !current.Done; i++ {
		current, err = p.Handle(ctx, "我的回答", current.State)
		if err != nil {
			t.Fatalf("第 %d 轮作答出错: %v", i+1, err)
		}
	}
	if !current.Done {
		t.Fatalf("模拟追问未结束: %s", current.Content)
	}
	if !strings.Contains(current.Content, "模拟追问完成") {
		t.Fatalf("缺少收尾内容: %s", current.Content)
	}
}

// ============================================================
// tech_compare.go：技术对比
// ============================================================

func TestTechCompareSkillMatch(t *testing.T) {
	tc := NewTechCompareSkill(nil, nil, nil)
	cases := []struct {
		input string
		want  bool
	}{
		{"Redis 和 MySQL 对比", true},
		{"这两个怎么选", true},
		{"今天天气不错", false},
	}
	for _, c := range cases {
		if got := tc.Match(c.input); got != c.want {
			t.Errorf("Match(%q) = %v，期望 %v", c.input, got, c.want)
		}
	}
}

func TestTechCompareSkillFlow(t *testing.T) {
	m := routeModel([]route{
		{"多维度对比表", "对比分析结果：Redis 胜在缓存……"},
		{"针对这个具体场景的选型建议", "建议选择 Redis，因为……"},
	}, "")
	tc := NewTechCompareSkill(m, nil, nil)
	ctx := context.Background()

	resp, err := tc.Handle(ctx, "对比 Redis 和 MySQL", nil)
	if err != nil {
		t.Fatalf("Handle 出错: %v", err)
	}
	if resp.Done {
		t.Fatal("生成对比后 Done 应为 false")
	}
	if phase, _ := resp.State.Data["phase"].(string); phase != "advising" {
		t.Fatalf("phase = %q，期望 advising", phase)
	}
	if !strings.Contains(resp.Content, "对比分析结果") {
		t.Fatalf("缺少对比内容: %s", resp.Content)
	}

	advice, err := tc.Handle(ctx, "高并发缓存场景", resp.State)
	if err != nil {
		t.Fatalf("场景建议出错: %v", err)
	}
	if !advice.Done {
		t.Fatal("给出场景建议后 Done 应为 true")
	}
	if !strings.Contains(advice.Content, "建议选择 Redis") {
		t.Fatalf("缺少建议内容: %s", advice.Content)
	}

	// 用户主动结束 → 直接收尾
	finished, err := tc.Handle(ctx, "结束", resp.State)
	if err != nil {
		t.Fatalf("结束出错: %v", err)
	}
	if !finished.Done || !strings.Contains(finished.Content, "技术对比完成") {
		t.Fatalf("结束响应异常: done=%v content=%s", finished.Done, finished.Content)
	}
}
