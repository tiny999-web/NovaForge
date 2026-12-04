package sensenova

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"novaforge/internal/models"
)

const (
	apiURL      = "https://token.sensenova.cn/v1/images/generations"
	apiTimeout  = 120 * time.Second // 生图较慢，给足超时
	dlTimeout   = 60 * time.Second
	maxErrBody  = 2048 // 错误响应体最多截取这么多字符，方便 UI 排查
)

// genRequest 请求体。
// 注意：bool 字段不加 omitempty —— false 是有意义的取值（如 watermark:false 表示去水印），不能省略。
type genRequest struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	N              int    `json:"n"`
	Size           string `json:"size,omitempty"`
	OutputFormat   string `json:"output_format,omitempty"`
	ResponseFormat string `json:"response_format,omitempty"`
	Watermark      bool   `json:"watermark"`
	SelfCorrection bool   `json:"self_correction"`
	PromptExtend   bool   `json:"prompt_extend"`
}

type genImageResult struct {
	URL    string `json:"url"`
	B64    string `json:"b64_json"`
}

type genResponse struct {
	Data    []genImageResult `json:"data"`
	Code    int              `json:"code"`
	Message string           `json:"message"`
}

// GenerateAndSave 生成一张图并落盘到 destPath。
// 双落盘路径：response_format=b64_json 时直接解码；url 时再走 HTTP GET 下载。
// 返回远程 URL（url 模式下）供记录排查，b64 模式返回空。
func GenerateAndSave(ctx context.Context, apiKey, prompt string, p models.GenParams, destPath string) (string, error) {
	reqBody, err := json.Marshal(genRequest{
		Model:          "sensenova-u1.6-lite",
		Prompt:         prompt,
		N:              1, // API 当前仅支持 1
		Size:           p.Size,
		OutputFormat:   p.OutputFormat,
		ResponseFormat: p.ResponseFormat,
		Watermark:      p.Watermark,
		SelfCorrection: p.SelfCorrection,
		PromptExtend:   p.PromptExtend,
	})
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, apiTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, bytes.NewReader(reqBody))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20)) // b64 大图响应体可能数 MB
	if err != nil {
		return "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(string(body), maxErrBody))
	}

	var gr genResponse
	if err := json.Unmarshal(body, &gr); err != nil {
		return "", fmt.Errorf("解析响应失败: %w; body=%s", err, truncate(string(body), maxErrBody))
	}
	if len(gr.Data) == 0 {
		return "", fmt.Errorf("API 返回空数据: code=%d message=%s", gr.Code, gr.Message)
	}

	first := gr.Data[0]
	switch p.ResponseFormat {
	case "b64_json":
		if first.B64 == "" {
			return "", fmt.Errorf("b64_json 模式但响应无 b64_json 字段")
		}
		raw, err := base64.StdEncoding.DecodeString(first.B64)
		if err != nil {
			return "", fmt.Errorf("base64 解码失败: %w", err)
		}
		if err := os.WriteFile(destPath, raw, 0o644); err != nil {
			return "", fmt.Errorf("写文件失败: %w", err)
		}
		return "", nil
	case "url":
		if first.URL == "" {
			return "", fmt.Errorf("url 模式但响应无 url 字段")
		}
		if err := download(ctx, first.URL, destPath); err != nil {
			return first.URL, err
		}
		return first.URL, nil
	default:
		return "", fmt.Errorf("未知返回格式: %s", p.ResponseFormat)
	}
}

// download 下载临时 URL 到本地。URL 有效期 24h，失败时上层把 URL 一并记录进错误信息。
func download(ctx context.Context, url, destPath string) error {
	ctx, cancel := context.WithTimeout(ctx, dlTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("下载 HTTP %d: %s", resp.StatusCode, truncate(string(b), 512))
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("下载读取失败: %w", err)
	}
	return os.WriteFile(destPath, raw, 0o644)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…(截断)"
}
