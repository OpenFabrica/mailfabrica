package engine

import (
	"context"
	"fmt"
	assist "github.com/openfabrica/mailfabrica/internal/ai"
	"strings"
)

// aiSettings 合并服务默认值，每次查询或发起请求只读取一次凭据。
func (s *Session) aiSettings() (assist.Config, string, error) {
	provider := str(s.prefs, "aiProvider")
	base := strings.TrimRight(str(s.prefs, "aiBaseUrl"), "/")
	model := str(s.prefs, "aiModel")
	if provider == "anthropic" {
		if base == "" {
			base = "https://api.anthropic.com"
		}
		if model == "" {
			model = "claude-opus-5-5"
		}
	}
	key, err := s.secrets.Get("ai:api-key")
	return assist.Config{Provider: provider, BaseURL: base, Model: model}, key, err
}

// aiReady 允许使用无需密钥的本地 OpenAI 兼容服务。
func aiReady(c assist.Config, key string) bool {
	return assist.ValidateURL(c.BaseURL) == nil && c.Model != "" && (key != "" || c.Provider == "openai")
}

// aiConfig 只公开配置与密钥是否存在，不将凭据写入响应。
func (s *Session) aiConfig() (Params, error) {
	c, key, err := s.aiSettings()
	if err != nil {
		return nil, err
	}
	return Params{"provider": c.Provider, "baseUrl": str(s.prefs, "aiBaseUrl"), "model": str(s.prefs, "aiModel"), "effectiveUrl": c.BaseURL, "effectiveModel": c.Model, "hasKey": key != "", "ready": aiReady(c, key)}, nil
}

// aiRequest 未配置时拒绝启动任务。
func (s *Session) aiRequest() (assist.Config, string, error) {
	c, key, err := s.aiSettings()
	if err == nil && !aiReady(c, key) {
		err = fmt.Errorf("请先配置 AI 服务")
	}
	return c, key, err
}

// quickReply 固定一次请求的目标和序号，清除时解除与会话的关联。
type quickReply struct {
	Key string `json:"key"`
	Seq uint64 `json:"seq"`
	aiText
}

// aiText 是翻译、主题汇总和快速回复共用的对外结果。
type aiText struct {
	Busy  bool    `json:"busy"`
	Text  *string `json:"text"`
	Error *string `json:"error"`
}

// launchText 让任务结果与忙碌状态在同一把会话锁内发布，包括服务失败。
func (s *Session) launchText(id string, result *aiText, work func(context.Context) (string, error)) error {
	result.Busy = true
	var text string
	var failure error
	return s.launch(id, func(ctx context.Context) (any, error) {
		text, failure = work(ctx)
		return nil, nil
	}, func(any) error {
		result.Busy = false
		if failure != nil {
			message := failure.Error()
			result.Error = &message
			return failure
		}
		result.Text = &text
		return nil
	})
}

// ownBodyEnd 将签名和原文引用排除在 AI 改写范围之外。
func ownBodyEnd(body string) int {
	pos := 0
	for _, line := range strings.SplitAfter(body, "\n") {
		l := strings.TrimRight(line, "\r\n")
		if strings.TrimSpace(l) == "--" || strings.HasPrefix(l, "---------- 转发的邮件") || strings.HasPrefix(l, "---------- Forwarded message") || strings.HasSuffix(l, "写道：") || strings.HasSuffix(l, " wrote:") {
			return pos
		}
		pos += len(line)
	}
	return len(body)
}

// aiCommand 保留建议采用/放弃流程，生成结果不直接覆盖用户正文。
func (s *Session) aiCommand(id string, p Params) (any, error) {
	switch id {
	case "ai.translate":
		return s.translateMessage(p)
	case "ai.summarizeGroup":
		return s.summarizeGroup(p)
	case "ai.scanJunk":
		return s.scanJunk(p)
	case "ai.cleanJunk":
		return s.cleanJunk(p)
	case "ai.clearJunk":
		if s.aiJunk != nil && s.aiJunk.Busy {
			return nil, fmt.Errorf("AI 正在识别垃圾邮件，请稍后再试")
		}
		s.aiJunk = nil
		return nil, nil
	case "ai.config":
		if provider, ok := p["provider"]; ok {
			if provider != "anthropic" && provider != "openai" {
				return nil, fmt.Errorf("AI 协议无效")
			}
			s.prefs["aiProvider"] = provider
		}
		if base, ok := p["baseUrl"]; ok {
			v, ok := base.(string)
			if !ok {
				return nil, fmt.Errorf("baseUrl 必须是字符串")
			}
			if v != "" {
				if e := assist.ValidateURL(v); e != nil {
					return nil, e
				}
			}
			s.prefs["aiBaseUrl"] = strings.TrimSpace(v)
		}
		if model, ok := p["model"]; ok {
			v, ok := model.(string)
			if !ok {
				return nil, fmt.Errorf("model 必须是字符串")
			}
			s.prefs["aiModel"] = strings.TrimSpace(v)
		}
		if value, ok := p["apiKey"]; ok {
			key, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("apiKey 必须是字符串")
			}
			if e := s.secrets.Set("ai:api-key", strings.TrimSpace(key)); e != nil {
				return nil, e
			}
		}
		if len(p) > 0 {
			if e := s.savePrefs(); e != nil {
				return nil, e
			}
		}
		return s.aiConfig()
	case "ai.status":
		composes := []Params{}
		for _, c := range s.composes {
			composes = append(composes, Params{"id": c.ID, "busy": s.busy[c.aiTask()], "suggestion": c.AISuggestion, "error": c.AIError})
		}
		config, e := s.aiConfig()
		if e != nil {
			return nil, e
		}
		return Params{"config": config, "reply": s.aiReply, "group": s.aiGroupSummary, "junk": s.aiJunk, "translation": s.aiTranslation, "composes": composes}, nil
	case "ai.clearReply":
		s.aiReply = nil
		return nil, nil
	case "ai.accept", "ai.dismiss":
		c, e := s.composeByID(p)
		if e != nil {
			return nil, e
		}
		if id == "ai.dismiss" {
			c.AISuggestion = nil
			return nil, nil
		}
		if c.AISuggestion == nil {
			return nil, fmt.Errorf("没有可采用的建议")
		}
		mode := str(p, "mode")
		if mode != "" && mode != "replace" && mode != "append" {
			return nil, fmt.Errorf("采用方式无效")
		}
		end := ownBodyEnd(c.Body)
		body := *c.AISuggestion + c.Body[end:]
		if mode == "append" {
			body = c.Body[:end] + "\n\n" + *c.AISuggestion + c.Body[end:]
		}
		c.Doc.replace(body, plainStyle())
		c.Body = body
		c.HTML = c.Doc.HTML()
		c.AISuggestion = nil
		c.Dirty = true
		return nil, nil
	}
	config, key, e := s.aiRequest()
	if e != nil {
		return nil, e
	}
	if id == "ai.quickReply" {
		if s.busy["ai:reply"] {
			return nil, fmt.Errorf("AI 正在生成")
		}
		k, err := s.focusedKey(p)
		if err != nil {
			return nil, err
		}
		b, err := s.loadBody(k)
		if err != nil {
			return nil, err
		}
		prompt := "为以下邮件写一条简短回复。\n要求: " + str(p, "instruction") + "\n原邮件:\n" + b.Text
		reply := &quickReply{Key: k.String(), Seq: s.status.Revision + 1}
		s.aiReply = reply
		return nil, s.launchText("ai:reply", &reply.aiText, func(ctx context.Context) (string, error) {
			return assist.Complete(ctx, config, key, prompt)
		})
	}
	c, e := s.composeByID(p)
	if e != nil {
		return nil, e
	}
	if s.busy[c.aiTask()] {
		return nil, fmt.Errorf("AI 正在生成")
	}
	action := str(p, "action")
	if action == "" {
		action = "write"
	}
	switch action {
	case "write", "polish", "formal", "friendly", "shorter", "longer", "translate":
	default:
		return nil, fmt.Errorf("未知 AI 操作")
	}
	composeID := c.ID
	originalBody := c.Body
	prompt := fmt.Sprintf("操作: %s\n要求: %s\n收件人: %s\n主题: %s\n用户正文:\n%s", action, str(p, "instruction"), c.To, c.Subject, c.Body[:ownBodyEnd(c.Body)])
	if c.Source != nil {
		if b, e := s.loadBody(*c.Source); e == nil {
			prompt += "\n原邮件上下文:\n" + b.Text
		}
	}
	c.AIError = nil
	var text string
	var failure error
	return nil, s.launch(c.aiTask(), func(ctx context.Context) (any, error) {
		text, failure = assist.Complete(ctx, config, key, prompt)
		return nil, nil
	}, func(any) error {
		current := s.composes[composeID]
		if current == nil {
			return failure
		}
		if failure != nil {
			msg := failure.Error()
			current.AIError = &msg
		} else if current.Body != originalBody {
			msg := "正文在生成期间已修改，请重新生成"
			current.AIError = &msg
		} else {
			current.AISuggestion = &text
		}
		return failure
	})
}

// aiTask 用写信窗口的标识隔离生成任务。
func (c *Compose) aiTask() string { return fmt.Sprintf("ai:compose:%d", c.ID) }
