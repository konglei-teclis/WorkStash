package toolstruct

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// analyzePathParams 分析函数中的路径参数使用
func (p *Parser) analyzePathParams(funcDecl *ast.FuncDecl) []PathParamInfo {
	var pathParams []PathParamInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		// 查找赋值语句
		if assign, ok := n.(*ast.AssignStmt); ok {
			for _, rhs := range assign.Rhs {
				// 查找 ByName 方法调用
				if callExpr, ok := rhs.(*ast.CallExpr); ok {
					if sel, ok := callExpr.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "ByName" {
						// 检查是否是 param.ByName 调用
						if xident, ok := sel.X.(*ast.Ident); ok {
							// 检查变量是否来自 framework.GetParamsFromRequest
							if p.isParamFromFramework(xident.Name, funcDecl) {
								// 获取参数名
								if len(callExpr.Args) > 0 {
									if key, ok := callExpr.Args[0].(*ast.BasicLit); ok {
										// 尝试推断参数类型
										paramType := p.inferPathParamType(funcDecl, assign)
										pathParams = append(pathParams, PathParamInfo{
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
		return true
	})

	return pathParams
}

// isParamFromFramework 检查变量是否来自 framework.GetParamsFromRequest
func (p *Parser) isParamFromFramework(varName string, funcDecl *ast.FuncDecl) bool {
	var isFromFramework bool
	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		if assign, ok := n.(*ast.AssignStmt); ok {
			for i, lhs := range assign.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok && ident.Name == varName {
					if i < len(assign.Rhs) {
						if call, ok := assign.Rhs[i].(*ast.CallExpr); ok {
							if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
								if xident, ok := sel.X.(*ast.Ident); ok {
									isFromFramework = xident.Name == "framework" && sel.Sel.Name == "GetParamsFromRequest"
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
	return isFromFramework
}

// inferPathParamType 推断路径参数的类型
func (p *Parser) inferPathParamType(funcDecl *ast.FuncDecl, assign *ast.AssignStmt) string {
	// 默认类型为 string
	paramType := "string"

	// 获取赋值语句左侧的变量名
	if len(assign.Lhs) > 0 {
		if _, ok := assign.Lhs[0].(*ast.Ident); ok {
			// 查找该变量的后续使用
			ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.CallExpr:
					// 检查类型转换函数调用
					if sel, ok := node.Fun.(*ast.SelectorExpr); ok {
						if xident, ok := sel.X.(*ast.Ident); ok && xident.Name == "strconv" {
							switch sel.Sel.Name {
							case "Atoi", "ParseInt":
								paramType = "int"
								return false
							case "ParseFloat":
								paramType = "float64"
								return false
							case "ParseBool":
								paramType = "bool"
								return false
							}
						}
					}
				case *ast.BinaryExpr:
					// 根据比较操作推断类型
					if ident, ok := node.X.(*ast.Ident); ok && ident.Name == ident.Name {
						paramType = p.inferTypeFromComparison(node)
						return false
					}
				}
				return true
			})
		}
	}

	return paramType
}

// analyzeRequestBody 分析函数中的请求体使用
func (p *Parser) analyzeRequestBody(funcDecl *ast.FuncDecl) *BodyParamInfo {
	var bodyInfo *BodyParamInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		// 查找 Decode 方法调用
		if callExpr, ok := n.(*ast.CallExpr); ok {
			if sel, ok := callExpr.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Decode" {
				// 检查是否是 sonic.ConfigDefault.NewDecoder(r.Body).Decode(request) 模式
				if len(callExpr.Args) > 0 {
					// 获取 Decode 的参数
					arg := callExpr.Args[0]
					if ident, ok := arg.(*ast.Ident); ok {
						// 查找变量声明来获取类型信息
						bodyType, typeInfo := p.findRequestBodyType(funcDecl, ident.Name)
						if bodyType != "" {
							bodyInfo = &BodyParamInfo{
								Type:     bodyType,
								TypeInfo: typeInfo,
							}
							return false
						}
					}
				}
			}
		}
		return true
	})

	return bodyInfo
}

// findRequestBodyType 查找请求体变量的类型，返回类型名称和类型信息
func (p *Parser) findRequestBodyType(funcDecl *ast.FuncDecl, varName string) (string, *TypeInfo) {
	var bodyType string
	var typeInfo *TypeInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		// 查找 Decode 方法调用
		if callExpr, ok := n.(*ast.CallExpr); ok {
			if sel, ok := callExpr.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Decode" {
				// 检查是否是类 sonic.ConfigDefault.NewDecoder(r.Body).Decode(request) 模式
				if len(callExpr.Args) > 0 {
					// 获取 Decode 的参数
					if arg, ok := callExpr.Args[0].(*ast.Ident); ok && arg.Name == varName {
						// 向上查找变量的定义和赋值
						bodyType, typeInfo = p.findVariableActualType(funcDecl, varName)
						return false
					}
				}
			}
		}
		return true
	})

	return bodyType, typeInfo
}

// analyzeClaimUsage 分析函数中的 claim 使用
func (p *Parser) analyzeClaimUsage(funcDecl *ast.FuncDecl) []ClaimUsageInfo {
	var usages []ClaimUsageInfo

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		// 查找 claim 变量的声明
		if assign, ok := n.(*ast.AssignStmt); ok {
			for _, lhs := range assign.Lhs {
				if ident, ok := lhs.(*ast.Ident); ok && ident.Name == "claim" {
					// 找到 claim 变量，开始追踪它的使用
					ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
						if sel, ok := n.(*ast.SelectorExpr); ok {
							// 构建字段访问路径
							path := []string{}
							current := sel
							for {
								path = append([]string{current.Sel.Name}, path...)
								if ident, ok := current.X.(*ast.Ident); ok {
									if ident.Name == "claim" {
										// 找到完整路径
										key := "claim." + strings.Join(path, ".")
										// 推断类型
										fieldType := p.inferClaimFieldType(funcDecl, sel)
										usages = append(usages, ClaimUsageInfo{
											Key:  key,
											Type: fieldType,
										})
										break
									}
									break
								} else if nextSel, ok := current.X.(*ast.SelectorExpr); ok {
									current = nextSel
									continue
								}
								break
							}
						}
						return true
					})
				}
			}
		}
		return true
	})

	return usages
}

// inferClaimFieldType 推断 claim 字段的类型
func (p *Parser) inferClaimFieldType(funcDecl *ast.FuncDecl, sel *ast.SelectorExpr) string {
	// 默认类型为 string
	fieldType := "string"

	ast.Inspect(funcDecl.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.BinaryExpr:
			// 通过比较操作推断类型
			if exprStr := types.ExprString(node.X); strings.Contains(exprStr, types.ExprString(sel)) {
				switch node.Op {
				case token.EQL, token.NEQ:
					// 检查比较的另一个操作数
					switch node.Y.(type) {
					case *ast.BasicLit:
						switch node.Y.(*ast.BasicLit).Kind {
						case token.INT:
							fieldType = "int"
						case token.FLOAT:
							fieldType = "float64"
						}
					}
				}
			}
		case *ast.CallExpr:
			// 通过函数调用推断类型
			if exprStr := types.ExprString(node.Fun); strings.Contains(exprStr, "strconv.") {
				switch exprStr {
				case "strconv.Atoi", "strconv.ParseInt":
					fieldType = "int"
				case "strconv.ParseFloat":
					fieldType = "float64"
				case "strconv.ParseBool":
					fieldType = "bool"
				}
			}
		}
		return true
	})

	return fieldType
}
