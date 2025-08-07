package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"generatehttp/toolstruct"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	// 解析命令行参数
	isOutputGo := flag.Bool("isoutputgo", false, "是否输出go文件")
	servicesDir := flag.String("source", "", "服务根目录路径")
	outputDir := flag.String("output", "", "输出目录路径")
	flag.Parse()

	if *servicesDir == "" || *outputDir == "" {
		// 使用默认值
		servicesDir = &toolstruct.TEST_SERVER_SOURCE
		outputDir = &toolstruct.TEST_OUTPUT
	}

	// 扫描所有服务目录
	services, err := scanServices(*servicesDir, *outputDir)
	if err != nil {
		log.Fatalf("Failed to scan services: %v", err)
	}

	revision, err := getDevVersion()
	if err != nil {
		log.Fatalf("Failed to get dev git revision: %v", err)
	}

	// 用于存储所有服务的 API 定义
	apiDef := &toolstruct.APIDefinition{
		Project:  "LH10",
		Revision: revision,
		Public:   make(map[string]toolstruct.ProtocolDefinition),
		Gac2Gas:  make(map[string]toolstruct.ProtocolDefinition),
		Gas2Gac:  make(map[string]toolstruct.ProtocolDefinition),
	}

	// 处理每个服务
	for _, service := range services {
		// 收集需要解析的文件
		var files []string
		entries, err := os.ReadDir(service.SvcPath)
		if err != nil {
			log.Printf("Failed to read directory for service %s: %v", service.Name, err)
			continue
		}

		// 收集所有 .go 文件
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
				files = append(files, filepath.Join(service.SvcPath, entry.Name()))
			}
		}

		if len(files) == 0 {
			log.Printf("No .go files found in service %s", service.Name)
			continue
		}

		// 创建解析器
		parser, err := toolstruct.NewParser(service.SvcPath, files...)
		if err != nil {
			log.Printf("Failed to create parser for service %s: %v", service.Name, err)
			continue
		}

		// 解析端点
		endpoints, err := parser.ParseEndpoints()
		if err != nil {
			log.Printf("Failed to parse endpoints for service %s: %v", service.Name, err)
			continue
		}

		// 生成代码
		generator := toolstruct.NewGenerator(parser, endpoints)
		// 设置包名为服务名
		generator.SetPackageName(toolstruct.SanitizePackageName(service.Name))

		code, err := generator.Generate()
		if err != nil {
			log.Printf("Failed to generate code for service %s: %v", service.Name, err)
			continue
		}

		if *isOutputGo {
			// 构建输出文件路径
			outputFile := service.OutPath

			// 确保输出目录存在
			outputFileDir := filepath.Dir(outputFile)
			if err := os.MkdirAll(outputFileDir, 0755); err != nil {
				log.Printf("Failed to create output directory for service %s: %v", service.Name, err)
				continue
			}

			// 写入文件
			if err := os.WriteFile(outputFile, []byte(code), 0644); err != nil {
				log.Printf("Failed to write output file for service %s: %v", service.Name, err)
				continue
			}

			fmt.Printf("Successfully generated code for service %s to %s\n", service.Name, outputFile)
		}

		// 导出 API 定义
		serviceApiDef := parser.ExportToAPIDefinition(service.Name, generator.GetEndpoints())

		// 合并到总的 API 定义中
		for k, v := range serviceApiDef.Public {
			apiDef.Public[k] = v
		}
		for k, v := range serviceApiDef.Gac2Gas {
			apiDef.Gac2Gas[k] = v
		}
		for k, v := range serviceApiDef.Gas2Gac {
			apiDef.Gas2Gac[k] = v
		}

	}

	// 写入 JSON 文件
	jsonData, err := json.MarshalIndent(apiDef, "", "    ")
	if err != nil {
		log.Fatalf("Failed to marshal JSON: %v", err)
	}

	// 确保输出目录存在
	if err := os.MkdirAll(*outputDir+"/lhmessage", 0755); err != nil {
		log.Fatalf("Failed to create output directory: %v", err)
	}

	jsonFile := filepath.Join(*outputDir+"/lhmessage", "api_definition.json")
	if err := os.WriteFile(jsonFile, jsonData, 0644); err != nil {
		log.Fatalf("Failed to write JSON file: %v", err)
	}

	fmt.Printf("Successfully generated API definition to %s\n", jsonFile)
}

// ServiceInfo 存储服务信息
type ServiceInfo struct {
	Name    string // 服务名称，如 "tb-activity"
	SvcPath string // 服务的 svc 目录完整路径
	OutPath string // 输出文件路径
}

// scanServices 扫描服务目录，返回所有服务信息
func scanServices(servicesDir string, outputDir string) ([]ServiceInfo, error) {
	var services []ServiceInfo

	// 读取服务目录
	entries, err := os.ReadDir(servicesDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read services directory: %v", err)
	}

	// 遍历每个服务目录
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		serviceName := entry.Name()

		//TEST CODE
		if serviceName != "armory" {
			continue
		}

		// 构建 internal/svc 路径
		svcPath := filepath.Join(servicesDir, serviceName, "internal", "svc")

		// 检查目录是否存在
		if _, err := os.Stat(svcPath); err == nil {
			// 构建输出路径
			outPath := filepath.Join(outputDir, serviceName, "generated.go")

			services = append(services, ServiceInfo{
				Name:    serviceName,
				SvcPath: svcPath,
				OutPath: outPath,
			})
		}
	}

	return services, nil
}

// 获取当前 dev 分支的版本号
func getDevVersion() (string, error) {
	// 执行 git describe 命令获取版本号
	cmd := exec.Command("git", "describe", "--tags", "--abbrev=0", "origin/dev")
	cmd.Dir = "../../loki-platform" // 设置工作目录为 loki 项目目录

	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get dev version: %v", err)
	}

	// 清理输出（去除换行符）
	version := strings.TrimSpace(string(output))
	return version, nil
}
