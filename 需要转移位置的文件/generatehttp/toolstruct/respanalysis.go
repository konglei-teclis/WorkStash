package toolstruct

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"regexp"
	"strings"
)

// TypeInfo 存储类型信息
type TypeInfo struct {
	Name       string          // 类型名称
	PkgPath    string          // 包路径
	IsExternal bool            // 是否是外部包的类型
	IsAlias    bool            // 是否是别名
	AliasType  string          // 对于别名，记录基础类型
	Fields     []TypeFieldInfo // 字段信息
}

// TypeCollector 用于收集和管理类型定义
type TypeCollector struct {
	Types map[string]*TypeInfo // key 是类型名称
}

// NewTypeCollector 创建新的类型收集器
func NewTypeCollector() *TypeCollector {
	return &TypeCollector{
		Types: make(map[string]*TypeInfo),
	}
}

// AddType 添加类型到收集器，如果类型已存在则返回 false
func (tc *TypeCollector) AddType(info *TypeInfo) bool {
	if info == nil || info.Name == "" {
		return false
	}
	if _, exists := tc.Types[info.Name]; exists {
		return false
	}
	tc.Types[info.Name] = info
	return true
}

// extractTypeInfo 提取类型信息，包括包路径和类型定义
func (p *Parser) extractTypeInfo(expr ast.Expr, collector *TypeCollector) (string, *TypeInfo) {
	switch t := expr.(type) {
	case *ast.Ident:
		// 本地类型
		if t.Name == "string" || t.Name == "int" || t.Name == "bool" || t.Name == "error" {
			// 基本类型不需要收集
			return t.Name, nil
		}

		// 查找本地类型定义
		typeInfo := p.findLocalTypeDefinition(t.Name)
		if typeInfo != nil {
			// 添加到收集器
			collector.AddType(typeInfo)
			// 处理别名里的数据
			if typeInfo.IsAlias {
				for _, pkgType := range ExtractPackageTypes(typeInfo.AliasType) {
					if collector.Types[pkgType] == nil {
						p.extractTypeFromFieldType("", pkgType, collector)
					}
				}
			}
			// 递归处理该类型的字段类型
			for _, field := range typeInfo.Fields {
				// 提取该字段类型涉及到的包引用字段类型
				for _, pkgType := range ExtractPackageTypes(field.Type) {
					if collector.Types[pkgType] == nil {
						p.extractTypeFromFieldType("", pkgType, collector)
					}
				}
				// p.extractTypeFromFieldType("", field.Type, collector)
			}
			for i := range typeInfo.Fields {
				// 移除包名引用
				typeInfo.Fields[i].Type = CleanGoType(typeInfo.Fields[i].Type)
			}
		}
		return t.Name, typeInfo

	case *ast.MapType:
		// 处理 map 类型
		keyName, _ := p.extractTypeInfo(t.Key, collector)
		valueName, valueInfo := p.extractTypeInfo(t.Value, collector)
		if valueInfo != nil {
			collector.AddType(valueInfo)
		}
		return fmt.Sprintf("map[%s]%s", keyName, valueName), valueInfo

	case *ast.ArrayType:
		// 处理数组/切片类型
		elemName, elemInfo := p.extractTypeInfo(t.Elt, collector)
		if elemInfo != nil {
			collector.AddType(elemInfo)
		}
		return "[]" + elemName, elemInfo

	case *ast.StarExpr:
		// 指针类型
		name, info := p.extractTypeInfo(t.X, collector)
		if info != nil {
			collector.AddType(info)
		}
		return "*" + name, info

	case *ast.CompositeLit:
		// 处理复合字面量，例如 &model.GrantActivityRewardReq{}
		return p.extractTypeInfo(t.Type, collector)

	case *ast.SelectorExpr:
		// 包限定的类型，如 pkg.Type
		if ident, ok := t.X.(*ast.Ident); ok {
			pkgPath := p.findImportPath(ident.Name)
			if pkgPath != "" {
				typeInfo := p.extractExternalTypeInfo(pkgPath, t.Sel.Name)
				if typeInfo != nil {
					collector.AddType(typeInfo)
					// 处理别名里的数据
					if typeInfo.IsAlias {
						for _, pkgType := range ExtractPackageTypes(typeInfo.AliasType) {
							if collector.Types[pkgType] == nil {
								p.extractTypeFromFieldType(pkgPath, pkgType, collector)
							}
						}
					}
					// 递归处理外部类型的字段
					for _, field := range typeInfo.Fields {
						// 提取该字段类型涉及到的包引用字段类型
						for _, pkgType := range ExtractPackageTypes(field.Type) {
							if collector.Types[pkgType] == nil {
								p.extractTypeFromFieldType(pkgPath, pkgType, collector)
							}
						}
						// p.extractTypeFromFieldType(pkgPath, field.Type, collector)
					}
					for i := range typeInfo.Fields {
						// 移除包名引用
						typeInfo.Fields[i].Type = CleanGoType(typeInfo.Fields[i].Type)
					}
				}
				return t.Sel.Name, typeInfo
			}
		}
		return t.Sel.Name, nil
	}
	return "", nil
}

// extractTypeFromFieldType 从字段类型字符串中提取和收集类型
func (p *Parser) extractTypeFromFieldType(pkgPath string, typeStr string, collector *TypeCollector) {
	// // 这里做个轮询,把类型脱干净
	// for {
	// 	// 处理指针类型
	// 	if strings.HasPrefix(typeStr, "*") {
	// 		typeStr = typeStr[strings.Index(typeStr, "*")+1:]
	// 		continue
	// 	}
	// 	// 处理数组/切片类型
	// 	if strings.HasPrefix(typeStr, "[]") {
	// 		typeStr = typeStr[strings.Index(typeStr, "]")+1:]
	// 		continue
	// 	}
	// 	// 处理 map 类型
	// 	if strings.HasPrefix(typeStr, "map[") {
	// 		typeStr = typeStr[strings.Index(typeStr, "]")+1:]
	// 		continue
	// 	}
	// 	break
	// }

	// 如果是基本类型，直接返回
	if isBuiltinType(typeStr) {
		return
	}

	// 处理 相对 本地包
	if pkgPath != "" && !strings.Contains(typeStr, ".") {
		pkgList := strings.Split(pkgPath, "/")
		typeStr = fmt.Sprintf("%s.%s", pkgList[len(pkgList)-1], typeStr)
	}

	// 处理包限定类型
	if strings.Contains(typeStr, ".") {
		parts := strings.Split(typeStr, ".")
		if len(parts) == 2 {
			pkgPath := p.findImportPath(parts[0])
			if pkgPath != "" {
				typeInfo := p.extractExternalTypeInfo(pkgPath, parts[1])
				if typeInfo != nil {
					collector.AddType(typeInfo)
					// 处理别名里的数据
					if typeInfo.IsAlias {
						for _, pkgType := range ExtractPackageTypes(typeInfo.AliasType) {
							if collector.Types[pkgType] == nil {
								p.extractTypeFromFieldType(pkgPath, pkgType, collector)
							}
						}
					}
					// 递归处理字段
					for _, field := range typeInfo.Fields {
						// 提取该字段类型涉及到的包引用字段类型
						for _, pkgType := range ExtractPackageTypes(field.Type) {
							if collector.Types[pkgType] == nil {
								p.extractTypeFromFieldType(pkgPath, pkgType, collector)
							}
						}
						// p.extractTypeFromFieldType(pkgPath, field.Type, collector)
					}
					for i := range typeInfo.Fields {
						// 移除包名引用
						typeInfo.Fields[i].Type = CleanGoType(typeInfo.Fields[i].Type)
					}
				}
			}
		}
		return
	}

	// 处理本地类型
	typeInfo := p.findLocalTypeDefinition(typeStr)
	if typeInfo != nil {
		collector.AddType(typeInfo)
		// 处理别名里的数据
		if typeInfo.IsAlias {
			for _, pkgType := range ExtractPackageTypes(typeInfo.AliasType) {
				if collector.Types[pkgType] == nil {
					p.extractTypeFromFieldType("", pkgType, collector)
				}
			}
		}
		// 递归处理字段
		for _, field := range typeInfo.Fields {
			// 提取该字段类型涉及到的包引用字段类型
			for _, pkgType := range ExtractPackageTypes(field.Type) {
				if collector.Types[pkgType] == nil {
					p.extractTypeFromFieldType("", pkgType, collector)
				}
			}
			// p.extractTypeFromFieldType("", field.Type, collector)
		}
		for i := range typeInfo.Fields {
			// 移除包名引用
			typeInfo.Fields[i].Type = CleanGoType(typeInfo.Fields[i].Type)
		}
	} else {
		fmt.Printf("Warning: Type %s not found\n", typeStr)
	}
}

// findLocalTypeDefinition 查找本地类型定义
func (p *Parser) findLocalTypeDefinition(typeName string) *TypeInfo {
	for _, file := range p.astMap {
		var typeInfo *TypeInfo
		ast.Inspect(file, func(n ast.Node) bool {
			if typeSpec, ok := n.(*ast.TypeSpec); ok {
				if typeSpec.Name.Name == typeName {
					typeInfo = &TypeInfo{
						Name:       typeName,
						IsExternal: false,
						Fields:     make([]TypeFieldInfo, 0),
					}

					switch t := typeSpec.Type.(type) {
					case *ast.StructType:
						// 处理结构体类型
						for _, field := range t.Fields.List {
							fieldType := types.ExprString(field.Type)
							var fieldTag string
							if field.Tag != nil {
								fieldTag = field.Tag.Value
							}

							if len(field.Names) == 0 {
								// 嵌入字段
								typeInfo.Fields = append(typeInfo.Fields, TypeFieldInfo{
									Name: "", // 嵌入字段名称为空
									Type: fieldType,
									Tag:  fieldTag,
								})
							} else {
								for _, name := range field.Names {
									typeInfo.Fields = append(typeInfo.Fields, TypeFieldInfo{
										Name: name.Name,
										Type: fieldType,
										Tag:  fieldTag,
									})
								}
							}
						}
					default:
						// 处理类型别名或其他简单类型
						typeInfo.IsAlias = true
						typeInfo.AliasType = types.ExprString(typeSpec.Type)
					}
					return false
				}
			}
			return true
		})
		if typeInfo != nil {
			return typeInfo
		}
	}
	return nil
}

// findImportPath 查找包名对应的导入路径
func (p *Parser) findImportPath(pkgName string) string {
	for _, file := range p.astMap {
		for _, imp := range file.Imports {
			// 检查导入路径
			if imp.Name != nil && imp.Name.Name == pkgName {
				// 返回去掉引号的导入路径
				return strings.Trim(imp.Path.Value, "\"")
			}
			// 如果没有别名，使用最后一个路径段作为包名
			path := strings.Trim(imp.Path.Value, "\"")
			if strings.Split(path, "/")[len(strings.Split(path, "/"))-1] == pkgName {
				return path
			}
		}
	}
	return ""
}

// extractExternalTypeInfo 从外部包中提取类型信息
func (p *Parser) extractExternalTypeInfo(pkgPath, typeName string) *TypeInfo {

	// 处理指针型
	typeName = strings.TrimPrefix(typeName, "*")

	// 创建新的类型信息
	typeInfo := &TypeInfo{
		Name:       typeName,
		PkgPath:    pkgPath,
		IsExternal: true,
		Fields:     make([]TypeFieldInfo, 0),
	}

	// 尝试从源码中读取类型定义
	// 这里可以使用 go/build 包来定位源码位置
	relativePath := strings.TrimPrefix(pkgPath, "github.com/TheorycraftGamesInc/")
	pkg, err := build.Import(".", "../../"+relativePath, build.FindOnly)
	if err != nil {
		return typeInfo
	}

	// 解析外部包的源码
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, pkg.Dir, nil, parser.ParseComments)
	if err != nil {
		return typeInfo
	}

	// 查找类型定义
	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if typeSpec, ok := n.(*ast.TypeSpec); ok {
					if typeSpec.Name.Name == typeName {
						switch t := typeSpec.Type.(type) {
						case *ast.StructType:
							// 处理结构体类型
							for _, field := range t.Fields.List {
								fieldType := types.ExprString(field.Type)
								var fieldTag string
								if field.Tag != nil {
									fieldTag = field.Tag.Value
								}

								if len(field.Names) == 0 {
									// 嵌入字段
									typeInfo.Fields = append(typeInfo.Fields, TypeFieldInfo{
										Name: "", // 嵌入字段名称为空
										Type: fieldType,
										Tag:  fieldTag,
									})
								} else {
									for _, name := range field.Names {
										typeInfo.Fields = append(typeInfo.Fields, TypeFieldInfo{
											Name: name.Name,
											Type: fieldType,
											Tag:  fieldTag,
										})
									}
								}
							}
						default:
							// 处理类型别名或其他简单类型
							typeInfo.IsAlias = true
							typeInfo.AliasType = types.ExprString(typeSpec.Type)
						}
						return false
					}
				}
				return true
			})
		}
	}

	return typeInfo
}

// isBuiltinType 检查是否是内置类型
func isBuiltinType(typeName string) bool {
	builtins := map[string]bool{
		"string": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
		"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
		"float32": true, "float64": true, "complex64": true, "complex128": true,
		"bool": true, "byte": true, "rune": true, "error": true, "interface{}": true,
	}
	return builtins[typeName]
}

// findActualResponseType 查找实际的RespData
func (p *Parser) findActualResponseType(filename string, handlerName string) string {
	var responseType string
	var astFile *ast.File
	var ok bool
	if astFile, ok = p.astMap[filename]; !ok {
		fmt.Println("找不到filename:", filename)
	}

	ast.Inspect(astFile, func(n ast.Node) bool {
		funcDecl, ok := n.(*ast.FuncDecl)
		if !ok || funcDecl.Name.Name != handlerName {
			return true
		}

		// 找到对应函数
		// 分析函数体
		ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
			// 查找 EncodeJSONResponse 调用
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if sel.Sel.Name == "EncodeJSONResponse" && len(call.Args) >= 4 {
						// 查找最后一个参数，通常是实际的响应数据
						lastArg := call.Args[len(call.Args)-1]

						// 如果是变量引用
						if ident, ok := lastArg.(*ast.Ident); ok {
							// 向上查找变量的定义和赋值
							responseType, _ = p.findVariableActualType(funcDecl, ident.Name)
						}
					}
				}
			}

			// 查找 Manager 方法调用
			if assign, ok := n.(*ast.AssignStmt); ok {
				for _, rhs := range assign.Rhs {
					if call, ok := rhs.(*ast.CallExpr); ok {
						if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
							// 检查是否是 Manager 的方法调用
							if xsel, ok := sel.X.(*ast.SelectorExpr); ok {
								if ident, ok := xsel.X.(*ast.Ident); ok && ident.Name == "s" {
									if xsel.Sel.Name == "Manager" {
										// 找到 Manager 方法，获取其返回类型
										responseType = p.findActualResponseType(p.servicePath+"/manager.go", sel.Sel.Name)
									}
								}
							}
						}
					}
				}
			}
			return true
		})
		return false
	})

	// 如果是 map 类型，确保有完整的类型声明
	if strings.HasPrefix(responseType, "map[") && strings.HasSuffix(responseType, "]") {
		// 添加默认的值类型
		responseType += "interface{}"
	}

	return responseType
}

// findVariableActualType 查找变量的实际类型，包括从函数参数和 Manager 方法调用中推导
func (p *Parser) findVariableActualType(funcDecl *ast.FuncDecl, varName string) (string, *TypeInfo) {
	// 首先检查是否是函数参数
	if funcDecl.Type.Params != nil {
		for _, field := range funcDecl.Type.Params.List {
			for _, name := range field.Names {
				if name.Name == varName {
					// 提取并分析类型信息
					return p.extractTypeInfo(field.Type, p.typeCollector)
				}
			}
		}
	}

	// 检查函数体内的赋值语句和变量声明
	var typeName string
	var typeInfo *TypeInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			// 检查赋值语句
			for i, lhs := range node.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok && ident.Name == varName {
					if i < len(node.Rhs) {
						rhs := node.Rhs[i]
						switch expr := rhs.(type) {
						case *ast.CallExpr:
							// 处理函数/方法调用
							if sel, ok := expr.Fun.(*ast.SelectorExpr); ok {
								// 检查是否是 Manager 的方法调用
								if xsel, ok := sel.X.(*ast.SelectorExpr); ok {
									if ident, ok := xsel.X.(*ast.Ident); ok && ident.Name == "s" {
										if xsel.Sel.Name == "Manager" {
											// 查找 Manager 方法
											if managerMethod := p.findManagerMethod(sel.Sel.Name); managerMethod != nil {
												typeName, typeInfo = p.extractTypeInfo(p.extractMethodReturnType(managerMethod), p.typeCollector)
												return false
											}
										}
									}
								}
								// 处理其他方法调用
								if method := p.findMethodInAnyAST(sel.Sel.Name); method != nil {
									typeName, typeInfo = p.extractTypeInfo(p.extractMethodReturnType(method), p.typeCollector)
									return false
								}
							}
						case *ast.UnaryExpr:
							// 处理取地址操作符
							if expr.Op == token.AND {
								tn, ti := p.extractTypeInfo(expr.X, p.typeCollector)
								typeName = "*" + tn
								typeInfo = ti
								return false
							}
						default:
							// 直接从表达式提取类型
							typeName, typeInfo = p.extractTypeInfo(rhs, p.typeCollector)
							return false
						}
					}
				}
			}
		case *ast.DeclStmt:
			// 检查变量声明
			if genDecl, ok := node.Decl.(*ast.GenDecl); ok {
				for _, spec := range genDecl.Specs {
					if valueSpec, ok := spec.(*ast.ValueSpec); ok {
						for i, name := range valueSpec.Names {
							if name.Name == varName {
								if valueSpec.Type != nil {
									// 如果声明中指定了类型
									typeName, typeInfo = p.extractTypeInfo(valueSpec.Type, p.typeCollector)
									return false
								} else if i < len(valueSpec.Values) {
									// 如果有初始值
									typeName, typeInfo = p.extractTypeInfo(valueSpec.Values[i], p.typeCollector)
									return false
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	return typeName, typeInfo
}

// extractMethodReturnType 提取方法的返回类型
func (p *Parser) extractMethodReturnType(funcDecl *ast.FuncDecl) ast.Expr {
	if funcDecl.Type.Results == nil || len(funcDecl.Type.Results.List) == 0 {
		return nil
	}

	for _, field := range funcDecl.Type.Results.List {
		// 跳过 error 类型的返回值
		if ident, ok := field.Type.(*ast.Ident); ok && ident.Name == "error" {
			continue
		}
		return field.Type
	}

	return nil
}

// analyzeURLQueryParams 分析函数中的 URL Query 参数使用
func (p *Parser) analyzeURLQueryParams(funcDecl *ast.FuncDecl) []QueryParamInfo {
	var queryParams []QueryParamInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		// 查找方法调用
		if callExpr, ok := n.(*ast.CallExpr); ok {
			// 检查是否是 Get 方法调用
			if sel, ok := callExpr.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Get" {
				// 检查是否是 Query().Get() 调用链
				if queryCall, ok := sel.X.(*ast.CallExpr); ok {
					if querySel, ok := queryCall.Fun.(*ast.SelectorExpr); ok {
						if urlSel, ok := querySel.X.(*ast.SelectorExpr); ok {
							// 检查是否是 r.URL.Query() 调用链
							if urlSel.Sel.Name == "URL" {
								if r, ok := urlSel.X.(*ast.Ident); ok && r.Name == "r" {
									// 找到 r.URL.Query().Get("key") 调用
									if len(callExpr.Args) > 0 {
										if key, ok := callExpr.Args[0].(*ast.BasicLit); ok {
											// 尝试确定参数类型
											paramType := p.inferQueryParamType(funcDecl, callExpr)
											queryParams = append(queryParams, QueryParamInfo{
												Key:  strings.Trim(key.Value, "\""),
												Type: paramType,
											})
										}
									}
								}
							}
						}
					}
				}
			}
		}
		return true
	})

	return queryParams
}

// inferQueryParamType 推断 Query 参数的类型
func (p *Parser) inferQueryParamType(funcDecl *ast.FuncDecl, getCall *ast.CallExpr) string {
	// 默认类型为 string
	paramType := "string"

	// 向上查找父节点，检查参数的使用情况
	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			// 检查赋值语句
			for _, rhs := range node.Rhs {
				if call, ok := rhs.(*ast.CallExpr); ok {
					if call == getCall {
						// 找到 Get 调用的赋值语句
						// 检查是否有类型转换
						for _, lhs := range node.Lhs {
							if ident, ok := lhs.(*ast.Ident); ok {
								// 查找该变量的后续使用
								paramType = p.findVariableUsageType(funcDecl, ident.Name)
								return false
							}
						}
					}
				}
			}
		case *ast.IfStmt:
			// 检查条件语句中的类型转换
			if call, ok := node.Cond.(*ast.BinaryExpr); ok {
				if expr, ok := call.X.(*ast.CallExpr); ok {
					if expr == getCall {
						// 根据比较操作推断类型
						paramType = p.inferTypeFromComparison(call)
						return false
					}
				}
			}
		}
		return true
	})

	return paramType
}

// findVariableUsageType 根据变量的使用情况推断类型
func (p *Parser) findVariableUsageType(funcDecl *ast.FuncDecl, varName string) string {
	var varType string

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			// 检查类型转换函数调用
			if ident, ok := node.Fun.(*ast.Ident); ok {
				switch ident.Name {
				case "strconv.Atoi", "strconv.ParseInt":
					varType = "int"
					return false
				case "strconv.ParseFloat":
					varType = "float64"
					return false
				case "strconv.ParseBool":
					varType = "bool"
					return false
				}
			}
		case *ast.BinaryExpr:
			// 检查比较操作
			if ident, ok := node.X.(*ast.Ident); ok && ident.Name == varName {
				varType = p.inferTypeFromComparison(node)
				return false
			}
		}
		return true
	})

	if varType == "" {
		varType = "string" // 默认类型
	}
	return varType
}

// inferTypeFromComparison 从比较操作推断类型
func (p *Parser) inferTypeFromComparison(expr *ast.BinaryExpr) string {
	// 检查右侧操作数的类型
	switch v := expr.Y.(type) {
	case *ast.BasicLit:
		switch v.Kind {
		case token.INT:
			return "int"
		case token.FLOAT:
			return "float64"
		}
	}
	return "string"
}

// removePackagePrefix 移除包前缀，但保留内置包的类型前缀
func removePackagePrefix(typeStr string) string {
	// 匹配包名.类型名的模式
	re := regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z0-9_]*)\.([a-zA-Z_][a-zA-Z0-9_]*)\b`)

	return re.ReplaceAllStringFunc(typeStr, func(match string) string {
		parts := strings.Split(match, ".")
		if len(parts) == 2 {
			pkg, typeName := parts[0], parts[1]
			// 如果是内置包，保留完整的类型名
			if isBuiltinPackageCall(pkg) {
				return match
			}
			// 否则只返回类型名
			return typeName
		}
		return match
	})
}

func CleanGoType(input string) string {
	// 先处理空格
	cleaned := strings.ReplaceAll(input, " ", "")

	// 去除包名前缀
	return removePackagePrefix(cleaned)
}

// 分离包名和类型名
func splitPackageType(packageType string) (string, string) {
	parts := strings.Split(packageType, ".")
	if len(parts) >= 2 {
		return parts[0], parts[1]
	}
	return "", packageType
}

// 获取唯一包名
func getUniquePackages(packageTypes []string) []string {
	packages := make(map[string]bool)
	for _, pt := range packageTypes {
		pkg, _ := splitPackageType(pt)
		if pkg != "" {
			packages[pkg] = true
		}
	}

	var result []string
	for pkg := range packages {
		result = append(result, pkg)
	}
	return result
}

func ExtractPackageTypes(typeStr string) []string {
	var result []string
	seen := make(map[string]bool)

	// 1. 提取包名.类型名
	packageTypeRe := regexp.MustCompile(`\b([a-zA-Z_][a-zA-Z0-9_]*\.[a-zA-Z_][a-zA-Z0-9_]*)\b`)
	matches := packageTypeRe.FindAllStringSubmatch(typeStr, -1)

	for _, match := range matches {
		if len(match) > 1 {
			packageType := match[1]
			if idx := strings.Index(packageType, "."); idx != -1 {
				pkgName := packageType[:idx] // 包含点号
				if !seen[packageType] && !isBuiltinPackageCall(pkgName) {
					result = append(result, packageType)
					seen[packageType] = true
				}
			}
		}
	}

	// 2. 移除已匹配的包名类型，避免重复匹配
	cleanedStr := packageTypeRe.ReplaceAllString(typeStr, "")

	// 3. 提取剩余的自定义类型（大写开头）
	customTypeRe := regexp.MustCompile(`\b([A-Z][a-zA-Z0-9_]*)\b`)
	customMatches := customTypeRe.FindAllStringSubmatch(cleanedStr, -1)

	for _, match := range customMatches {
		if len(match) > 1 {
			typeName := match[1]
			if !seen[typeName] && isCustomType(typeName) {
				result = append(result, typeName)
				seen[typeName] = true
			}
		}
	}

	return result
}

func isCustomType(typeName string) bool {
	// 排除 Go 关键字和明显的内置类型
	excludes := map[string]bool{
		"String": true, "Int": true, "Float": true, "Bool": true,
		"Byte": true, "Rune": true, "Error": true, "Type": true,
		"Kind": true, "Value": true, "Method": true, "Field": true,
	}

	// 长度大于1且不在排除列表中的大写开头类型认为是自定义类型
	return len(typeName) > 1 && !excludes[typeName]
}

// isBuiltinPackageCall 检查是否是内置包的调用
func isBuiltinPackageCall(pkg string) bool {
	builtinPkgs := map[string]bool{
		"json":     true,
		"time":     true,
		"http":     true,
		"template": true,
		"sql":      true,
		"bytes":    true,
		// 可以根据需要添加更多内置包
	}
	return builtinPkgs[pkg]
}
