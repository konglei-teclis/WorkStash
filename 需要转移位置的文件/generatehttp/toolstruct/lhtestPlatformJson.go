package toolstruct

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

/*
* 雷火测试平台协议库生成相关
 */

// APIDefinition 定义最终的 JSON 结构
type APIDefinition struct {
	Project  string                        `json:"project"`  //权限平台项目id
	Revision string                        `json:"revision"` //权限平台项目版本,先用git版本号
	Public   map[string]ProtocolDefinition `json:"Public,omitempty"`
	Gac2Gas  map[string]ProtocolDefinition `json:"Gac2Gas,omitempty"`
	Gas2Gac  map[string]ProtocolDefinition `json:"Gas2Gac,omitempty"`
}

// ProtocolDefinition 定义协议格式
type ProtocolDefinition struct {
	Committer string    `json:"Committer"` // 开发者信息
	Desc      string    `json:"Desc"`      // 协议描述
	Args      []ArgInfo `json:"Args"`      // 参数列表
}

// ArgInfo 定义参数信息
type ArgInfo struct {
	Name    string `json:"Name"`    // 参数名
	Type    string `json:"Type"`    // 参数类型
	Comment string `json:"Comment"` // 参数注释
	List    bool   `json:"List"`    // 是否是数组
}

// ExportToAPIDefinition 将解析结果导出为 API 定义
func (p *Parser) ExportToAPIDefinition(serviceName string, endpoints []EndpointInfo) *APIDefinition {
	if p.apiDefinition == nil {
		p.apiDefinition = &APIDefinition{
			Public:  make(map[string]ProtocolDefinition),
			Gac2Gas: make(map[string]ProtocolDefinition),
			Gas2Gac: make(map[string]ProtocolDefinition),
		}
	}

	// 服务名前缀
	svcPrefix := SanitizePackageName(serviceName)

	for _, endpoint := range endpoints {
		if endpoint.ValidatorType == "AuthAccelbyteValidator" {
			// 处理 Gac2Gas
			p.collectRequestDefinition(svcPrefix, endpoint)
			// 处理 Gas2Gac
			p.collectResponseDefinition(svcPrefix, endpoint)
			// 处理 Public
			p.collectTypesToPublic(svcPrefix, endpoint)
		}
	}

	return p.apiDefinition
}

// collectTypesToPublic 收集类型定义到 Public
func (p *Parser) collectTypesToPublic(svcPrefix string, endpoint EndpointInfo) {
	var collectType func(typeName string)
	collectType = func(typeName string) {
		if typeInfo := p.typeCollector.Types[typeName]; typeInfo != nil {
			args := make([]ArgInfo, 0, len(typeInfo.Fields))
			for _, field := range typeInfo.Fields {
				isArray := strings.HasPrefix(field.Type, "[]")
				fieldType := strings.TrimPrefix(field.Type, "[]")

				args = append(args, ArgInfo{
					Name:    field.Name,
					Type:    fieldType,
					Comment: p.extractCommentFromTag(field.Tag),
					List:    isArray,
				})
			}

			p.apiDefinition.Public[svcPrefix+typeInfo.Name] = ProtocolDefinition{
				Committer: "System Generated",
				Desc:      fmt.Sprintf("Type definition for %s", typeInfo.Name),
				Args:      args,
			}

			// 递归处理字段中的类型
			for _, field := range typeInfo.Fields {
				fieldType := p.getBaseType(field.Type)
				collectType(fieldType)
			}
		}
	}

	// 收集请求体类型
	if endpoint.BodyParam != nil {
		collectType(endpoint.BodyParam.Type)
	}

	// 收集响应类型
	if endpoint.Response != nil {
		collectType(p.getTypeName(endpoint.Response.DataType))
	}
}

// collectRequestDefinition 收集请求定义到 Gac2Gas
func (p *Parser) collectRequestDefinition(svcPrefix string, endpoint EndpointInfo) {
	// 形如 POST-SVC-PATH
	reqName := strings.TrimPrefix(endpoint.Method, "Method") + "-" + svcPrefix + "-" + endpoint.Path
	reqArgs := []ArgInfo{}

	// 添加路径参数
	for _, param := range endpoint.PathParams {
		reqArgs = append(reqArgs, ArgInfo{
			Name:    param.Key,
			Type:    param.Type,
			Comment: fmt.Sprintf("Path parameter: %s", param.Key),
			List:    false,
		})
	}

	// 添加查询参数
	for _, param := range endpoint.QueryParams {
		reqArgs = append(reqArgs, ArgInfo{
			Name:    param.Key,
			Type:    param.Type,
			Comment: fmt.Sprintf("Query parameter: %s", param.Key),
			List:    false,
		})
	}

	// 添加请求体
	if endpoint.BodyParam != nil {
		reqArgs = append(reqArgs, ArgInfo{
			Name:    "body",
			Type:    endpoint.BodyParam.Type,
			Comment: "Request body",
			List:    false,
		})
	}

	p.apiDefinition.Gac2Gas[reqName] = ProtocolDefinition{
		Committer: "System Generated",
		Desc:      fmt.Sprintf("%s %s handler", endpoint.Method, endpoint.Path),
		Args:      reqArgs,
	}
}

// collectResponseDefinition 收集响应定义到 Gas2Gac
func (p *Parser) collectResponseDefinition(svcPrefix string, endpoint EndpointInfo) {
	if endpoint.Response != nil && endpoint.Response.DataType != "" {
		respName := svcPrefix + endpoint.HandlerName + "Response"
		reqName := svcPrefix + endpoint.HandlerName + "Request"

		// 获取响应类型名称并添加前缀
		responseType := p.getTypeName(endpoint.Response.DataType)
		// 如果是自定义类型（不是基本类型），添加前缀
		if !isBuiltinType(responseType) {
			responseType = svcPrefix + responseType
		}

		p.apiDefinition.Gas2Gac[respName] = ProtocolDefinition{
			Committer: "System Generated",
			Desc:      fmt.Sprintf("Response for %s", reqName),
			Args: []ArgInfo{
				{
					Name:    "Data",
					Type:    responseType, // 使用添加了前缀的类型名
					Comment: fmt.Sprintf("Response data with HTTP code %d", endpoint.Response.StatusCode),
					List:    false,
				},
			},
		}
	}
}

// extractCommentFromTag 从字段标签中提取注释
func (p *Parser) extractCommentFromTag(tag string) string {
	if tag == "" {
		return ""
	}

	// 去掉首尾的反引号
	tag = strings.Trim(tag, "`")

	// 解析 json tag
	for _, tagPart := range strings.Split(tag, " ") {
		if strings.HasPrefix(tagPart, "json:") {
			// 提取 json tag 的值
			jsonTag := strings.Trim(strings.TrimPrefix(tagPart, "json:"), "\"")

			// 处理 json tag 中的选项
			parts := strings.Split(jsonTag, ",")
			if len(parts) > 0 {
				fieldName := parts[0]
				var options []string
				for _, opt := range parts[1:] {
					switch opt {
					case "omitempty":
						options = append(options, "optional")
					}
				}

				// 构建注释
				comment := fmt.Sprintf("JSON field: %s", fieldName)
				if len(options) > 0 {
					comment += fmt.Sprintf(" (%s)", strings.Join(options, ", "))
				}
				return comment
			}
		}
	}

	return "No JSON mapping"
}

// getTypeName 从类型表达式中获取类型名称
func (p *Parser) getTypeName(typeExpr interface{}) string {
	if typeExpr == nil {
		return ""
	}

	// 如果是指针类型，如 new(*Type)
	if ptr, ok := typeExpr.(*ast.StarExpr); ok {
		return p.getTypeName(ptr.X)
	}

	// 如果是选择器表达式，如 pkg.Type
	if sel, ok := typeExpr.(*ast.SelectorExpr); ok {
		if x, ok := sel.X.(*ast.Ident); ok {
			return x.Name + "." + sel.Sel.Name
		}
	}

	// 如果是标识符，如 Type
	if ident, ok := typeExpr.(*ast.Ident); ok {
		return ident.Name
	}

	// 如果是数组类型，如 []Type
	if arr, ok := typeExpr.(*ast.ArrayType); ok {
		return "[]" + p.getTypeName(arr.Elt)
	}

	// 如果是映射类型，如 map[string]Type
	if mapType, ok := typeExpr.(*ast.MapType); ok {
		return fmt.Sprintf("map[%s]%s",
			p.getTypeName(mapType.Key),
			p.getTypeName(mapType.Value))
	}

	// 如果是接口类型
	if _, ok := typeExpr.(*ast.InterfaceType); ok {
		return "interface{}"
	}

	// 如果是字符串形式的类型名
	if typeName, ok := typeExpr.(string); ok {
		return typeName
	}

	// 其他情况，尝试使用 types.ExprString
	if expr, ok := typeExpr.(ast.Expr); ok {
		return types.ExprString(expr)
	}

	return fmt.Sprintf("%T", typeExpr)
}

// getBaseType 获取类型的基本名称，去掉数组、指针等修饰符
func (p *Parser) getBaseType(typeName string) string {
	// 去掉数组前缀
	typeName = strings.TrimPrefix(typeName, "[]")

	// 去掉指针前缀
	typeName = strings.TrimPrefix(typeName, "*")

	// 如果是 map 类型，提取值类型
	if strings.HasPrefix(typeName, "map[") {
		// 找到第一个 "]" 的位置
		if idx := strings.Index(typeName, "]"); idx != -1 {
			// 提取值类型
			typeName = typeName[idx+1:]
		}
	}

	// 如果是包限定类型（如 pkg.Type），提取类型名
	if idx := strings.LastIndex(typeName, "."); idx != -1 {
		typeName = typeName[idx+1:]
	}

	// 如果是接口类型，返回空字符串（因为不需要进一步处理）
	if typeName == "interface{}" {
		return ""
	}

	// 如果是基本类型，返回空字符串
	switch typeName {
	case "string", "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64",
		"float32", "float64", "bool", "byte", "rune":
		return ""
	}

	return typeName
}
