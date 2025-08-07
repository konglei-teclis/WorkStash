package toolstruct

import (
	"bytes"
	"fmt"
	"strings"
	"text/template"

	"golang.org/x/tools/imports"
)

// Generator 代码生成器
type Generator struct {
	parser    *Parser
	endpoints []EndpointInfo
	pkgName   string // 添加包名
}

// NewGenerator 创建新的生成器
func NewGenerator(parser *Parser, endpoints []EndpointInfo) *Generator {
	return &Generator{
		parser:    parser,
		endpoints: endpoints,
		pkgName:   "lh10", // 添加包名
	}
}

func (g *Generator) GetEndpoints() []EndpointInfo {
	return g.endpoints
}

// SetPackageName 设置包名
func (g *Generator) SetPackageName(name string) {
	g.pkgName = name
}

// Generate 生成代码
func (g *Generator) Generate() (string, error) {
	// 准备模板数据
	data := struct {
		Endpoints   []EndpointInfo
		Types       map[string]*TypeInfo
		PackageName string
	}{
		Endpoints:   g.endpoints,
		Types:       g.parser.typeCollector.Types,
		PackageName: g.pkgName,
	}

	// 执行模板
	var buf bytes.Buffer
	tmpl, err := template.New("endpoint").Funcs(template.FuncMap{
		"escapeGoString": g.escapeGoString,
	}).Parse(templateStr)
	if err != nil {
		return "", fmt.Errorf("failed to parse template: %v", err)
	}

	if err := tmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %v", err)
	}

	// 使用 goimports 自动处理导入和格式化
	formatted, err := imports.Process(
		"", // filename
		buf.Bytes(),
		&imports.Options{
			TabWidth:  8,
			TabIndent: true,
			Comments:  true,
			Fragment:  false,
		},
	)
	if err != nil {
		fmt.Println(buf.String())
		return buf.String(), fmt.Errorf("goimports process failed: %v", err)
	}

	return string(formatted), nil
}

// escapeString 处理字符串中的特殊字符
func (g *Generator) escapeGoString(s string) string {
	// 替换双引号和反斜杠
	s = strings.Replace(s, `\`, `\\`, -1)
	s = strings.Replace(s, `"`, `\"`, -1)
	return s
}
