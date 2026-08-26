package main

import (
	"bytes"
	"chronogate/internal/application"
	"chronogate/internal/httpapi"
	"chronogate/internal/journalrepo"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:19081", "监听地址")
	self := flag.Bool("self-check", false, "运行自检")
	flag.Parse()
	config, configErr := buildRuntimeConfig(*addr, *self)
	if configErr != nil {
		fmt.Fprintln(os.Stderr, "配置错误:", configErr)
		os.Exit(2)
	}
	if *self {
		if err := selfCheck(config.Address); err != nil {
			fmt.Fprintln(os.Stderr, "自检失败:", err)
			os.Exit(1)
		}
		fmt.Println("ChronoEvidence Gate 自检通过")
		return
	}
	repo, err := journalrepo.New(config.DataDirectory)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	stats := repo.Statistics()
	if stats.QuarantinedCases > 0 {
		fmt.Printf("启动恢复完成：%d 个可用个案，%d 个隔离个案\n", stats.ActiveCases, stats.QuarantinedCases)
	}
	srv := &http.Server{Addr: config.Address, Handler: httpapi.New(application.New(repo)).Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	listener, err := net.Listen("tcp", config.Address)
	if err != nil {
		fmt.Fprintln(os.Stderr, "监听失败:", err)
		os.Exit(1)
	}
	stop, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go func() {
		<-stop.Done()
		ctx, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		_ = srv.Shutdown(ctx)
	}()
	fmt.Println("ChronoEvidence Gate 监听", config.Address)
	if err := srv.Serve(listener); err != nil && err != http.ErrServerClosed {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func selfCheck(addr string) error {
	dir, err := os.MkdirTemp("", "chronogate-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	repo, err := journalrepo.New(dir)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("无法使用监听地址 %s: %w", addr, err)
	}
	server := &http.Server{Handler: httpapi.New(application.New(repo)).Handler(), ReadHeaderTimeout: 2 * time.Second}
	serveDone := make(chan error, 1)
	go func() { serveDone <- server.Serve(listener) }()
	defer func() { _ = server.Close(); <-serveDone }()
	baseURL := "http://" + listener.Addr().String() + "/v1/cases/smoke-case"
	client := &http.Client{Timeout: 5 * time.Second}
	now := time.Now().UTC()
	create := map[string]any{"case_id": "smoke-case", "expected_revision": 0, "request_id": "req-create", "actor_id": "op", "site_context": "遗址A", "dating_objective": "木炭年代", "sample_ids": []string{"S1"}, "operators": []string{"op"}}
	if err := postSelfCheck(client, "http://"+listener.Addr().String()+"/v1/cases", create, 201); err != nil {
		return err
	}
	custody := map[string]any{"sample_id": "S1", "material_type": "wood", "collection_context": "方位1", "package_seal": "sealed", "handoff_events": []map[string]any{{"at": now, "actor": "collector", "action": "采集", "condition": "完整"}, {"at": now.Add(time.Hour), "actor": "lab", "action": "接收", "condition": "完整"}}, "received_condition": "完整"}
	if err := postSelfCheck(client, baseURL+"/custody", selfCommand(1, "req-custody", "op", custody), 200); err != nil {
		return err
	}
	pretreatment := map[string]any{"steps": []string{"酸洗"}, "blank_control": "ok", "reagent_lots": []string{"R1"}, "mass_before": 10, "mass_after": 8}
	if err := postSelfCheck(client, baseURL+"/pretreatment", selfCommand(2, "req-pretreatment", "op", pretreatment), 200); err != nil {
		return err
	}
	measurement := map[string]any{"batch_id": "B1", "instrument_run_id": "I1", "sample_results": map[string]float64{"S1": 50}, "reference_results": []float64{50}, "blank_result": 0.1, "repeatability": 0.2, "uncertainty": 1, "tolerance": 2}
	if err := postSelfCheck(client, baseURL+"/measurement", selfCommand(3, "req-measurement", "op", measurement), 200); err != nil {
		return err
	}
	review := map[string]any{"decision": "approve", "published_conclusion": "样本年代结论可发布", "measurement_uncertainty": 1, "rationale": "完整证据链复核通过"}
	if err := postSelfCheck(client, baseURL+"/approve", selfCommand(4, "req-approve", "reviewer", review), 200); err != nil {
		return err
	}
	if err := postSelfCheck(client, baseURL+"/archive", selfCommand(5, "req-archive", "reviewer", nil), 200); err != nil {
		return err
	}
	response, err := client.Get(baseURL + "/integrity")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		body, _ := io.ReadAll(response.Body)
		return fmt.Errorf("完整性查询返回 %d: %s", response.StatusCode, string(body))
	}
	var evidence map[string]any
	if err := json.NewDecoder(response.Body).Decode(&evidence); err != nil {
		return err
	}
	if evidence["chain_valid"] != true || evidence["manifest_valid"] != true {
		return fmt.Errorf("摘要链或证据清单校验失败")
	}
	recoveredRepo, err := journalrepo.New(dir)
	if err != nil {
		return fmt.Errorf("重启恢复失败: %w", err)
	}
	recoveredReport, err := recoveredRepo.Verify("smoke-case")
	if err != nil {
		return fmt.Errorf("恢复后完整性查询失败: %w", err)
	}
	if err := recoveredReport.RequireValid(); err != nil {
		return fmt.Errorf("恢复后完整性无效: %w", err)
	}
	if recoveredRepo.RequestCount("smoke-case") != 6 {
		return fmt.Errorf("恢复后幂等记录数量异常: %d", recoveredRepo.RequestCount("smoke-case"))
	}
	return nil
}

func selfCommand(revision int, requestID, actorID string, data any) map[string]any {
	return map[string]any{"expected_revision": revision, "request_id": requestID, "actor_id": actorID, "data": data}
}

func postSelfCheck(client *http.Client, url string, value any, expected int) error {
	body, err := json.Marshal(value)
	if err != nil {
		return err
	}
	response, err := client.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	responseBody, _ := io.ReadAll(response.Body)
	if response.StatusCode != expected {
		return fmt.Errorf("POST %s 返回 %d，期望 %d: %s", url, response.StatusCode, expected, string(responseBody))
	}
	return nil
}
