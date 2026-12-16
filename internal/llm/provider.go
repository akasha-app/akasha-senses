package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/akasha-app/akasha-senses/internal/config"
	"github.com/akasha-app/akasha-senses/internal/model"
)

type Response struct {
	Data  []byte
	Usage json.RawMessage
}
type Provider interface {
	Infer(context.Context, model.Request) (Response, error)
}
type Codex struct{ Config config.Config }

// InputBytes reserves the known schema/instructions plus transport headroom.
// It is a byte budget, not a token count or a price estimate.
func InputBytes(request model.Request) int {
	data, _ := json.Marshal(request)
	return len(data) + len(responseSchema) + len(request.Instructions) + 4096
}

func New(c config.Config) (Provider, error) {
	if c.LLM.Provider == "" {
		return nil, nil
	}
	if c.LLM.Provider != "codex" || c.LLM.Mode != "remote" {
		return nil, errors.New("unsupported inference provider or mode")
	}
	return &Codex{c}, nil
}
func (p *Codex) Infer(ctx context.Context, request model.Request) (Response, error) {
	work, err := os.MkdirTemp("", "senses-inference-")
	if err != nil {
		return Response{}, err
	}
	defer os.RemoveAll(work)
	output := filepath.Join(work, "output.json")
	instructions := filepath.Join(work, "instructions.txt")
	schema := filepath.Join(work, "schema.json")
	if err := os.WriteFile(instructions, []byte(request.Instructions), 0600); err != nil {
		return Response{}, err
	}
	if err := os.WriteFile(schema, []byte(responseSchema), 0600); err != nil {
		return Response{}, err
	}
	args := []string{"exec", "--ignore-user-config", "--ignore-rules", "--strict-config", "--ephemeral", "--skip-git-repo-check", "--sandbox", "read-only", "--model", p.Config.LLM.Model, "--config", "model_reasoning_effort=" + strconvQuote(p.Config.LLM.Effort), "--config", "model_instructions_file=" + strconvQuote(instructions), "--config", "project_doc_max_bytes=0", "--config", "web_search=\"disabled\"", "--config", "approval_policy=\"never\"", "--config", "agents.enabled=false", "--config", "skills.bundled.enabled=false", "--config", "skills.include_instructions=false", "--config", "suppress_unstable_features_warning=true", "--output-schema", schema, "--output-last-message", output, "--json"}
	for _, feature := range []string{"shell_tool", "apps", "plugins", "hooks", "memories", "view_image", "browser_use", "browser_use_external", "computer_use", "in_app_browser", "image_generation", "goals", "sleep_tool", "multi_agent", "multi_agent_v2"} {
		args = append(args, "--disable", feature)
	}
	args = append(args, "--enable", "skip_host_skill_discovery")
	data, _ := json.Marshal(request)
	cmd := exec.CommandContext(ctx, p.Config.LLM.Executable, args...)
	cmd.Dir = work
	cmd.Stdin = strings.NewReader(string(data))
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	for _, value := range os.Environ() {
		if !strings.HasPrefix(value, "CODEX_THREAD_ID=") && !strings.HasPrefix(value, "CODEX_INTERNAL_ORIGINATOR_OVERRIDE=") && !strings.HasPrefix(value, "CLAUDECODE=") {
			cmd.Env = append(cmd.Env, value)
		}
	}
	var stdout, stderr limited
	stdout.limit = 8 << 20
	stderr.limit = 64 << 10
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return Response{}, errors.New("inference provider failed")
	}
	completed := false
	var usage json.RawMessage
	for _, line := range strings.Split(stdout.String(), "\n") {
		if line == "" {
			continue
		}
		var event struct {
			Type  string          `json:"type"`
			Usage json.RawMessage `json:"usage"`
			Item  *struct {
				Type string `json:"type"`
			} `json:"item"`
		}
		if json.Unmarshal([]byte(line), &event) != nil {
			return Response{}, errors.New("invalid provider stream")
		}
		if event.Type == "error" || event.Type == "turn.failed" {
			return Response{}, errors.New("provider turn failed")
		}
		if event.Item != nil && event.Item.Type != "agent_message" && event.Item.Type != "reasoning" {
			return Response{}, errors.New("inference attempted tool use")
		}
		if event.Type == "turn.completed" {
			completed = true
			usage = event.Usage
		}
	}
	if !completed {
		return Response{}, errors.New("incomplete provider turn")
	}
	fd, err := os.Open(output)
	if err != nil {
		return Response{}, errors.New("missing provider result")
	}
	defer fd.Close()
	result, err := io.ReadAll(io.LimitReader(fd, int64(p.Config.Screening.OutputBytes)+1))
	if err != nil || len(result) == 0 || len(result) > p.Config.Screening.OutputBytes {
		return Response{}, errors.New("invalid provider result size")
	}
	return Response{Data: result, Usage: usage}, nil
}

type limited struct {
	strings.Builder
	limit int
}

func (b *limited) Write(data []byte) (int, error) {
	if b.Len()+len(data) > b.limit {
		return 0, errors.New("process output limit")
	}
	return b.Builder.Write(data)
}
func strconvQuote(value string) string { data, _ := json.Marshal(value); return string(data) }

const responseSchema = `{"type":"object","properties":{"version":{"type":"integer","enum":[2]},"documents":{"type":"array","items":{"type":"object","properties":{"id":{"type":"string"},"decisions":{"type":"array","items":{"type":"object","properties":{"target":{"type":"string"},"decision":{"type":"string","enum":["keep","drop","defer"]},"support":{"type":"array","items":{"type":"string"}},"reason":{"type":"string","enum":["material_change","useful_context","routine","duplicate_mirror","insufficient_context","criterion_match"]}},"required":["target","decision","support","reason"],"additionalProperties":false}}},"required":["id","decisions"],"additionalProperties":false}}},"required":["version","documents"],"additionalProperties":false}`
