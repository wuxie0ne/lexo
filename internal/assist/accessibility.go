package assist

import "unicode/utf16"

// AXText exposes only bounded UTF-16 ranges. Never request AXValue for a
// whole document when an editor omits its character count or range support.
type AXText interface {
	Attribute(key string) (string, bool)
	Selection() (start, length int64, ok bool)
	Length() (int64, bool)
	Range(start, length int64) (string, bool)
	StillFocused() bool
}

func AXContext(field AXText) (string, string, string) {
	role, ok := field.Attribute("AXRole")
	if !ok {
		return "", "", "无法确认编辑控件类型"
	}
	sub, ok := field.Attribute("AXSubrole")
	if !ok || sub == "AXSecureTextField" || role == "AXSecureTextField" {
		return "", "", "受保护的输入框或无法确认安全状态，已跳过"
	}
	switch role {
	case "AXTextArea", "AXTextField", "AXComboBox":
	default:
		return "", "", "当前控件未提供文本编辑接口"
	}
	switch sub {
	case "", "AXUnknown", "AXSearchField", "AXTextEntryArea":
	default:
		return "", "", "不支持的输入框类型"
	}
	at, n, ok := field.Selection()
	if !ok || at < 0 {
		return "", "", "编辑器未提供可用的文本光标"
	}
	if n != 0 {
		return "", "", "请取消选区后输入"
	}
	end, known := field.Length()
	if known && end < at {
		return "", "", "光标位置已变化"
	}
	var left, right string
	if at > 0 {
		start := max(0, at-96)
		left, ok = field.Range(start, at-start)
		if !ok || left == "" {
			// A short plain field may support AXValue only. Its entire contents
			// must fit the same context window. Never fall back for documents.
			if role != "AXTextField" || !known || at > 96 || end-at > 64 {
				return "", "", "编辑器不支持读取光标前的文字"
			}
			value, valid := field.Attribute("AXValue")
			if !valid || len(value) > 4*160 {
				return "", "", "无法读取短文本框"
			}
			units := utf16.Encode([]rune(value))
			if int64(len(units)) != end {
				return "", "", "文字长度已变化"
			}
			left, right = string(utf16.Decode(units[:at])), string(utf16.Decode(units[at:]))
		}
	}
	if known && end > at && right == "" {
		right, _ = field.Range(at, min(64, end-at))
	}
	if !field.StillFocused() {
		return "", "", "焦点已变化"
	}
	return left, right, "AX"
}
