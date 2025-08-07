package toolstruct

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"strings"
)

// Parser 用于解析源代码的结构体
type Parser struct {
	fset          *token.FileSet
	astMap        map[string]*ast.File // key 是文件路径，value 是对应的 AST
	typeCollector *TypeCollector
	servicePath   string         // 服务路径
	apiDefinition *APIDefinition // 雷火协议导出相关的字段
}

// PathParamInfo 存储 URL 路径参数信息
type PathParamInfo struct {
	Key  string // 参数名称
	Type string // 参数类型
}

// BodyParamInfo 存储请求体参数信息
type BodyParamInfo struct {
	Type     string    // 参数类型
	TypeInfo *TypeInfo // 类型定义信息
}

// ResponseInfo 存储响应信息
type ResponseInfo struct {
	StatusCode int    // HTTP 状态码
	DataType   string // 响应数据类型
}

// TypeDefinition 存储类型定义
type TypeDefinition struct {
	Name   string          // 类型名称
	Fields []TypeFieldInfo // 字段信息
}

// TypeFieldInfo 存储字段信息
type TypeFieldInfo struct {
	Name string // 字段名
	Type string // 字段类型
	Tag  string // 字段标签
}

// QueryParamInfo 存储 URL Query 参数信息
type QueryParamInfo struct {
	Key  string // 参数名称
	Type string // 参数类型
}

// ClaimUsageInfo 存储 claim 字段的使用信息
type ClaimUsageInfo struct {
	Key  string // 字段路径，如 "claim.ClientInfo.NetbarId"
	Type string // 字段类型
}

// EndpointInfo 存储解析出的端点信息
type EndpointInfo struct {
	Method        string // HTTP 方法
	Path          string // 路由路径
	HandlerName   string // 处理函数名
	ValidatorType string // 验证器类型
	// Parameters    []ParameterInfo        // 处理函数的参数信息
	// ParamUsage    map[string][]UsageInfo // 参数使用情况
	Response    *ResponseInfo    // 响应信息
	QueryParams []QueryParamInfo // URL Query 参数信息
	PathParams  []PathParamInfo  // 路径参数信息
	BodyParam   *BodyParamInfo   // 请求体信息
	ClaimUsages []ClaimUsageInfo
}

// NewParser 创建一个新的解析器
func NewParser(servicePath string, files ...string) (*Parser, error) {
	fset := token.NewFileSet()
	astMap := make(map[string]*ast.File)

	for _, file := range files {
		// 解析源文件
		node, err := parser.ParseFile(fset, file, nil, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("failed to parse file %s: %v", file, err)
		}
		astMap[file] = node
	}

	return &Parser{
		fset:          fset,
		astMap:        astMap,
		typeCollector: NewTypeCollector(),
		servicePath:   servicePath,
	}, nil
}

// findMethodInAST 在指定的 AST 中查找方法
func (p *Parser) findMethodInAST(astFile *ast.File, methodName string) *ast.FuncDecl {
	var method *ast.FuncDecl

	ast.Inspect(astFile, func(n ast.Node) bool {
		if funcDecl, ok := n.(*ast.FuncDecl); ok {
			if funcDecl.Name.Name == methodName {
				method = funcDecl
				return false // 找到方法后停止遍历
			}
		}
		return true
	})

	return method
}

// findMethodInAnyAST 在所有 AST 中查找方法
func (p *Parser) findMethodInAnyAST(methodName string) *ast.FuncDecl {
	for _, astFile := range p.astMap {
		if method := p.findMethodInAST(astFile, methodName); method != nil {
			return method
		}
	}
	return nil
}

// findManagerMethod 在所有 AST 中查找 Manager 的方法
func (p *Parser) findManagerMethod(methodName string) *ast.FuncDecl {
	for _, astFile := range p.astMap {
		var method *ast.FuncDecl
		ast.Inspect(astFile, func(n ast.Node) bool {
			if funcDecl, ok := n.(*ast.FuncDecl); ok {
				// 检查是否是 Manager 的方法
				if funcDecl.Recv != nil && len(funcDecl.Recv.List) > 0 {
					if starExpr, ok := funcDecl.Recv.List[0].Type.(*ast.StarExpr); ok {
						if ident, ok := starExpr.X.(*ast.Ident); ok && ident.Name == "Manager" {
							if funcDecl.Name.Name == methodName {
								method = funcDecl
								return false
							}
						}
					}
				}
			}
			return true
		})
		if method != nil {
			return method
		}
	}
	return nil
}

// ParseEndpoints 解析所有文件中的端点定义
func (p *Parser) ParseEndpoints() ([]EndpointInfo, error) {
	var endpoints []EndpointInfo

	// 遍历所有 AST 查找 Register 函数
	for filename, astFile := range p.astMap {
		if !strings.HasSuffix(filename, "endpoint.go") {
			continue
		}
		ast.Inspect(astFile, func(n ast.Node) bool {
			funcDecl, ok := n.(*ast.FuncDecl)
			if !ok || funcDecl.Name.Name != "Register" {
				return true
			}

			// 解析 Register 函数中的端点定义
			ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
				if callExpr, ok := n.(*ast.CallExpr); ok {
					if isHandlerFuncCall(callExpr) {
						if endpoint := p.parseHandlerFuncCall(filename, callExpr); endpoint != nil {
							endpoints = append(endpoints, *endpoint)
						}
					}
				}
				return true
			})
			return false
		})
	}

	return endpoints, nil
}

// isHandlerFuncCall 检查是否是 HandlerFunc 调用
func isHandlerFuncCall(call *ast.CallExpr) bool {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		return sel.Sel.Name == "HandlerFunc"
	}
	return false
}

// parseHandlerFuncCall 解析 HandlerFunc 调用的参数
func (p *Parser) parseHandlerFuncCall(filename string, call *ast.CallExpr) *EndpointInfo {
	if len(call.Args) < 3 {
		return nil
	}

	// 提取 HTTP 方法
	methodLit, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	method := methodLit.Sel.Name

	// 提取路径
	pathLit, ok := call.Args[1].(*ast.BasicLit)
	if !ok {
		return nil
	}
	path := pathLit.Value

	// 提取处理函数
	var handlerName string
	var validatorType string
	switch handler := call.Args[2].(type) {
	case *ast.SelectorExpr:
		handlerName = handler.Sel.Name
	case *ast.CallExpr:
		if sel, ok := handler.Fun.(*ast.SelectorExpr); ok {
			// 如果是 ValidatorHandler 调用，获取其参数
			if sel.Sel.Name == "ValidatorHandler" && len(handler.Args) > 0 {
				// 获取验证器类型
				if selX, ok := sel.X.(*ast.SelectorExpr); ok {
					validatorType = selX.Sel.Name // 这里会得到 AuthAccelbyteValidator 或 AuthKubernetesValidator
				}
				if argSel, ok := handler.Args[0].(*ast.SelectorExpr); ok {
					handlerName = argSel.Sel.Name // 这将获取到 getActivityPlayer
				}
			} else {
				handlerName = sel.Sel.Name
			}
		}
	}

	// // 分析处理函数的参数
	// analysis, err := analyzeFunctionParameters(filename, handlerName)
	// if err != nil {
	// 	// 处理错误，这里简单地忽略错误
	// 	return &EndpointInfo{
	// 		Method:        method,
	// 		Path:          path,
	// 		HandlerName:   handlerName,
	// 		ValidatorType: validatorType,
	// 	}
	// }

	// 分析处理函数中的实际RespData
	responseType := p.findActualResponseType(filename, handlerName)

	// 分析处理函数
	var queryParams []QueryParamInfo
	var pathParams []PathParamInfo
	var bodyParam *BodyParamInfo
	var claimUsages []ClaimUsageInfo
	if handlerFunc := p.findMethodInAnyAST(handlerName); handlerFunc != nil {
		// 分析 URL Query 参数
		queryParams = p.analyzeURLQueryParams(handlerFunc)
		// 分析路径参数
		pathParams = p.analyzePathParams(handlerFunc)
		// 分析请求体
		bodyParam = p.analyzeRequestBody(handlerFunc)
		// 分析 claim 使用
		claimUsages = p.analyzeClaimUsage(handlerFunc)
	}

	return &EndpointInfo{
		Method:        method,
		Path:          path,
		HandlerName:   handlerName,
		ValidatorType: validatorType,
		// Parameters:    analysis.Parameters,
		// ParamUsage:    analysis.ParamUsage,
		QueryParams: queryParams,
		PathParams:  pathParams, // 添加路径参数信息
		BodyParam:   bodyParam,
		ClaimUsages: claimUsages,
		Response: &ResponseInfo{
			StatusCode: http.StatusOK,
			DataType:   responseType,
		},
	}
}

// sanitizePackageName 将服务名转换为有效的 Go 包名
func SanitizePackageName(name string) string {
	// 将连字符替换为下划线
	name = strings.ReplaceAll(name, "-", "_")
	// 可以添加其他必要的转换...
	return name
}
