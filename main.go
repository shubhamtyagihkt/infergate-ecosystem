// Command infergate downloads the released infergate services and runs them
// together. Nothing has to be built and no language has to be installed.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/shubhamtyagihkt/infergate-ecosystem/internal/ollama"
	"github.com/shubhamtyagihkt/infergate-ecosystem/internal/stack"
)

type options struct {
	dir, model, ollamaURL, sdURL            string
	chatPort, gatewayPort, orchestratorPort int
	noModel, check                          bool
}

func parse(args []string, out io.Writer) (options, error) {
	var o options
	cache, err := os.UserCacheDir()
	if err != nil {
		return o, err
	}
	fs := flag.NewFlagSet("infergate", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&o.dir, "dir", filepath.Join(cache, "infergate"), "where downloads and logs are kept")
	fs.StringVar(&o.model, "model", "qwen3:4b", "chat model to pull if missing (needs tool support)")
	fs.StringVar(&o.ollamaURL, "ollama", "http://127.0.0.1:11434", "Ollama URL; it is started if nothing answers")
	fs.StringVar(&o.sdURL, "sd-url", "", "URL of a running stable-diffusion.cpp sd-server, to enable images")
	fs.IntVar(&o.chatPort, "port", 3000, "port of the chat page")
	fs.IntVar(&o.gatewayPort, "gateway-port", 8080, "port of the gateway")
	fs.IntVar(&o.orchestratorPort, "orchestrator-port", 8090, "port of the orchestrator")
	fs.BoolVar(&o.noModel, "no-model", false, "do not install Ollama or pull a model")
	fs.BoolVar(&o.check, "check", false, "exit once everything is up")
	if err := fs.Parse(args); err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		return o, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	return o, nil
}

func say(format string, args ...any) { fmt.Printf(format+"\n", args...) }

func main() {
	o, err := parse(os.Args[1:], os.Stderr)
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err == nil {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		err = run(ctx, o)
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "infergate:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, o options) error {
	addr := func(port int) string { return fmt.Sprintf("127.0.0.1:%d", port) }
	gateway, orchestrator, chat := addr(o.gatewayPort), addr(o.orchestratorPort), addr(o.chatPort)
	for _, a := range []string{gateway, orchestrator, chat} {
		if err := stack.CheckFree(a); err != nil {
			return err
		}
	}
	logs := filepath.Join(o.dir, "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		return err
	}

	say("Fetching infergate releases into %s", o.dir)
	var paths []string
	for _, c := range []stack.Component{stack.Gateway, stack.Orchestrator, stack.Chat, stack.UI} {
		path, err := c.Install(ctx, o.dir)
		if err != nil {
			return err
		}
		paths = append(paths, path)
	}

	var running []*stack.Process
	defer func() {
		for i := len(running) - 1; i >= 0; i-- {
			running[i].Stop()
		}
	}()
	exited := make(chan *stack.Process, 4)
	start := func(name, ready string, env []string, bin string, args ...string) error {
		p, err := stack.Start(name, logs, env, bin, args...)
		if err != nil {
			return err
		}
		running = append(running, p)
		go func() { <-p.Done(); exited <- p }()
		return p.Wait(ctx, ready)
	}

	var models []string
	if o.noModel {
		models = []string{o.model}
	} else {
		var err error
		if models, err = ollama.Models(ctx, o.ollamaURL); err != nil {
			bin, err := ollama.Binary(ctx, o.dir, say)
			if err != nil {
				return err
			}
			env := []string{"OLLAMA_HOST=" + o.ollamaURL}
			if err := start("ollama", o.ollamaURL+"/api/tags", env, bin, "serve"); err != nil {
				return err
			}
			if models, err = ollama.Models(ctx, o.ollamaURL); err != nil {
				return err
			}
		}
		if !ollama.Has(models, o.model) {
			if err := ollama.Pull(ctx, o.ollamaURL, o.model, say); err != nil {
				return err
			}
			models = append(models, o.model)
		}
	}

	config, err := stack.GatewayConfig(gateway, filepath.Join(o.dir, "requests.db"), o.ollamaURL, o.sdURL, stack.Sorted(models))
	if err != nil {
		return err
	}
	configPath := filepath.Join(o.dir, "gateway.yaml")
	if err := os.WriteFile(configPath, config, 0o600); err != nil {
		return err
	}
	if err := start("gateway", "http://"+gateway+"/v1/models", nil, paths[0], "-config", configPath); err != nil {
		return err
	}
	if err := start("orchestrator", "http://"+orchestrator+"/healthz", nil, paths[1],
		"-listen", orchestrator, "-gateway", "http://"+gateway); err != nil {
		return err
	}
	if err := start("chat", "http://"+chat+"/", nil, paths[2], "-listen", chat,
		"-gateway", "http://"+gateway, "-orchestrator", "http://"+orchestrator, "-ui-dir", paths[3]); err != nil {
		return err
	}

	say("\ninfergate is running: http://%s", chat)
	if os.Getenv("OPENWEATHER_API_KEY") == "" {
		say("Weather is off: set OPENWEATHER_API_KEY to enable it.")
	}
	if o.sdURL == "" {
		say("Images are off: pass -sd-url to enable them.")
	}
	if o.check {
		return nil
	}
	say("Press Ctrl+C to stop.")
	select {
	case <-ctx.Done():
		return nil
	case p := <-exited:
		return p.Failure()
	}
}
