package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mizuki1412/go-frame/pkg/service/logkit"
	"github.com/mizuki1412/go-frame/pkg/service/sqlkit"
)

func nowUnix() int64 { return time.Now().Unix() }

func sqlkitPage(page, size int) sqlkit.Page {
	return sqlkit.Page{PageSize: uint64(size), PageNum: uint64(page)}
}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// truncateRunes 按字符（rune）截断，避免切坏中文
func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return string(r[:1])
	}
	return string(r[:max-1]) + "…"
}

// parseKeywords 解析 keywords_json；兼容直接是字符串数组的 JSON
func parseKeywords(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return normalizeKeywords(out)
}

func normalizeKeywords(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, k := range in {
		k = strings.TrimSpace(strings.ReplaceAll(k, "#", ""))
		if k == "" {
			continue
		}
		k = truncateRunes(k, 24)
		key := strings.ToLower(k)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, k)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func marshalKeywords(in []string) string {
	list := normalizeKeywords(in)
	if len(list) == 0 {
		return "[]"
	}
	b, err := json.Marshal(list)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func toJSONString(v any) string {
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// formatAge 把「多久之前」格式化为中文短标签
func formatAge(seconds int64) string {
	if seconds < 60 {
		return "刚刚"
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d分钟前", seconds/60)
	}
	if seconds < 86400 {
		return fmt.Sprintf("%d小时前", seconds/3600)
	}
	days := seconds / 86400
	if days < 30 {
		return fmt.Sprintf("%d天前", days)
	}
	if days < 365 {
		return fmt.Sprintf("%d个月前", days/30)
	}
	return fmt.Sprintf("%d年前", days/365)
}

// safeRun 执行可能 panic 的代码（sqlkit 的 DAO 在 DB 错误时 panic），只记日志不向上抛。
// 用于召回、入队等「失败也不能影响主回答链路」的位置。
func safeRun(name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			logkit.Error("ai memory skipped", "step", name, "err", fmt.Sprint(r))
		}
	}()
	fn()
}
