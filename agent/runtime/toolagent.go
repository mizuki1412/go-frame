package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/mizuki1412/go-frame/pkg/class/exception"
	"github.com/mizuki1412/go-frame/pkg/service/configkit"
	"github.com/mizuki1412/go-frame/pkg/service/logkit"
)

// ToolParam 业务工具参数描述（用于自动生成给模型看的参数定义）。
// Type 支持 string/integer/number/boolean/array/object，空值按 string 处理。
type ToolParam struct {
	Name        string
	Type        string
	Description string
	Required    bool
}

// ToolDef 业务侧工具定义：业务代码只关心参数与执行函数，不接触 eino 类型。
type ToolDef struct {
	Name        string
	Description string
	Params      []ToolParam
	// Run 执行工具：args 为模型生成的参数（已按 JSON 反序列化）；返回给模型看的文本结果。
	// 返回 error 时框架会把错误信息作为工具结果文本回传给模型（便于模型自行纠错或告知用户），
	// 不会中断整次 agent 运行。
	Run func(ctx context.Context, args map[string]any) (string, error)
}

// ToolAgentMessage 多轮对话历史消息（Role: user / assistant）
type ToolAgentMessage struct {
	Role    string
	Content string
}

// ToolAgentRequest 轻量工具型 Agent 请求
type ToolAgentRequest struct {
	// Name/Description agent 标识，可留空使用默认值
	Name        string
	Description string
	// Instruction 系统指令（角色设定、回答要求、上下文资料）
	Instruction string
	// Messages 多轮对话消息（最后一条须为用户消息）
	Messages []ToolAgentMessage
	// Tools 本次允许使用的业务工具（只挂这里显式列出的工具）
	Tools []ToolDef
	// MaxIterations model→tool 循环最大轮数，<=0 时取配置 agent.maxIterations（默认 20）
	MaxIterations int
}

// toolDefTool 把 ToolDef 适配为 eino InvokableTool
type toolDefTool struct {
	def ToolDef
}

// Info 生成工具元信息（名称/说明/参数定义）
func (t *toolDefTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	params := make(map[string]*schema.ParameterInfo, len(t.def.Params))
	for _, p := range t.def.Params {
		if p.Name == "" {
			continue
		}
		dt := schema.String
		switch strings.ToLower(strings.TrimSpace(p.Type)) {
		case "integer":
			dt = schema.Integer
		case "number":
			dt = schema.Number
		case "boolean":
			dt = schema.Boolean
		case "array":
			dt = schema.Array
		case "object":
			dt = schema.Object
		}
		params[p.Name] = &schema.ParameterInfo{
			Type:     dt,
			Desc:     p.Description,
			Required: p.Required,
		}
	}
	info := &schema.ToolInfo{
		Name: t.def.Name,
		Desc: t.def.Description,
	}
	if len(params) > 0 {
		info.ParamsOneOf = schema.NewParamsOneOfByParams(params)
	}
	return info, nil
}

// InvokableRun 解析模型生成的 JSON 参数并执行工具；参数错误与执行错误均以文本回传模型
func (t *toolDefTool) InvokableRun(ctx context.Context, argumentsInJSON string, _ ...tool.Option) (string, error) {
	args := map[string]any{}
	if s := strings.TrimSpace(argumentsInJSON); s != "" {
		if err := json.Unmarshal([]byte(s), &args); err != nil {
			return "参数格式错误（需要 JSON 对象）: " + err.Error(), nil
		}
	}
	if t.def.Run == nil {
		return "", nil
	}
	res, err := t.def.Run(ctx, args)
	if err != nil {
		return "工具执行失败: " + err.Error(), nil
	}
	return res, nil
}

// lastToolAgentUserInput 取本轮用户输入：Messages 中最后一条用户消息的正文；
// 全是 assistant/system 时返回空串。
func lastToolAgentUserInput(msgs []ToolAgentMessage) string {
	for i := len(msgs) - 1; i >= 0; i-- {
		switch strings.ToLower(strings.TrimSpace(msgs[i].Role)) {
		case "assistant", "ai", "system":
			continue
		}
		return msgs[i].Content
	}
	return ""
}

// StreamToolAgent 运行一次只挂载指定业务工具的轻量 ReAct Agent，并把模型回答的正文增量
// 通过 onDelta 回调实时吐出（onDelta 为 nil 时只收集完整回答）。
//
// 与 NewRunner 不同：不挂载文件系统/命令执行/技能/MCP 等全能工具及中间件，
// 只暴露调用方显式传入的 Tools，适合面向终端用户的受控问答（如按书检索问答）。
// 始终以流式方式运行（EnableStreaming=true）。返回拼接后的完整回答文本。
func StreamToolAgent(ctx context.Context, req ToolAgentRequest, onDelta func(delta string) error) (string, error) {
	if strings.TrimSpace(req.Instruction) == "" {
		return "", exception.New("instruction 不能为空")
	}
	if len(req.Messages) == 0 {
		return "", exception.New("messages 不能为空")
	}
	cm, err := NewChatModel()
	if err != nil {
		return "", err
	}
	toolList := make([]tool.BaseTool, 0, len(req.Tools))
	for _, d := range req.Tools {
		if strings.TrimSpace(d.Name) == "" {
			continue
		}
		toolList = append(toolList, &toolDefTool{def: d})
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "tool_agent"
	}
	desc := strings.TrimSpace(req.Description)
	if desc == "" {
		desc = "A helpful assistant that can use the provided tools to answer questions."
	}
	maxIter := req.MaxIterations
	if maxIter <= 0 {
		maxIter = configkit.GetInt(AgentMaxIterations, 20)
	}
	// ctx 未绑定 AI 交互轮次时自动建立一轮：用户输入取最后一条用户消息，场景取 agent 名，
	// 本次运行内所有模型调用（含工具循环）共用同一 turnId
	ctx = logkit.EnsureAITurn(ctx, lastToolAgentUserInput(req.Messages), logkit.AIMeta{Scene: name})

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	agent, err := adk.NewChatModelAgent(runCtx, &adk.ChatModelAgentConfig{
		Name:          name,
		Description:   desc,
		Instruction:   req.Instruction,
		Model:         cm,
		ToolsConfig:   adk.ToolsConfig{Tools: toolList},
		MaxIterations: maxIter,
	})
	if err != nil {
		return "", exception.New("创建 agent 失败: " + err.Error())
	}
	runner := adk.NewRunner(runCtx, adk.RunnerConfig{
		Agent:           agent,
		EnableStreaming: true,
	})

	msgs := make([]*schema.Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch strings.ToLower(strings.TrimSpace(m.Role)) {
		case "assistant", "ai":
			msgs = append(msgs, schema.AssistantMessage(m.Content, nil))
		case "system":
			// 历史中的 system 消息忽略：系统指令只认 Instruction，避免历史注入改写角色
			continue
		default:
			msgs = append(msgs, schema.UserMessage(m.Content))
		}
	}
	if len(msgs) == 0 {
		return "", exception.New("messages 不能为空")
	}

	iter := runner.Run(runCtx, msgs)
	var full strings.Builder
	emit := func(delta string) error {
		if delta == "" {
			return nil
		}
		full.WriteString(delta)
		if onDelta != nil {
			if err := onDelta(delta); err != nil {
				cancel()
				return err
			}
		}
		return nil
	}

	for {
		ev, ok := iter.Next()
		if !ok {
			break
		}
		if ev == nil {
			continue
		}
		if ev.Err != nil {
			if ctx.Err() != nil {
				return full.String(), ctx.Err()
			}
			return full.String(), exception.New("模型调用失败: " + ev.Err.Error())
		}
		if ev.Output == nil || ev.Output.MessageOutput == nil {
			continue
		}
		mv := ev.Output.MessageOutput
		// 只转发模型（assistant）输出；工具结果（schema.Tool）是内部推理过程，不下发给前端
		if mv.Role != schema.Assistant {
			continue
		}
		if mv.IsStreaming {
			if mv.MessageStream == nil {
				continue
			}
			for {
				frame, rerr := mv.MessageStream.Recv()
				if errors.Is(rerr, io.EOF) {
					break
				}
				if rerr != nil {
					if ctx.Err() != nil {
						return full.String(), ctx.Err()
					}
					return full.String(), exception.New("读取模型流式响应失败: " + rerr.Error())
				}
				if frame == nil {
					continue
				}
				// 仅取正文增量；reasoning/思考过程与工具调用参数不下发
				if err := emit(frame.Content); err != nil {
					return full.String(), err
				}
			}
			continue
		}
		if mv.Message != nil {
			if err := emit(mv.Message.Content); err != nil {
				return full.String(), err
			}
		}
	}
	return full.String(), nil
}
